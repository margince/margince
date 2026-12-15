// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// requestedNegotiation reports whether one of these deals is a negotiation the
// recipient asked for. The deal is open and the recipient a current
// stakeholder. The record shows them asking about that same deal. A deal we created is no permission,
// and a request about one deal does not carry another.
//
// Asking about the deal is one of three things, none bounded by age while the
// deal is open, and none dated in the future:
//   - mail they wrote that a connector captured and whose sender was
//     authenticated, or a captured meeting they took part in
//     (capturedMeetingSQL), filed on the deal. A hand-typed activity is not;
//   - a request recorded by hand that names the deal (about_deal_id), which is
//     also where a rep's confirmation from the review form lands, so it is
//     asked once and reused;
//   - a public booking (bookingInquirySQL) whose meeting is filed on the deal,
//     held or not. It predates the deal, so it names none;
//   - the acquisition request the contact came in with, when it cites the deal.
//
// The two request arms count a request a merge carried over only for its own
// addresses (requestCoversSQL).
func requestedNegotiation(ctx context.Context, tx pgx.Tx, deals []ids.UUID, subject subjectRef) (bool, error) {
	if len(deals) == 0 || subject.Kind != entityContact {
		return false, nil
	}
	entity, err := evidenceEntity(ctx, tx, subject.SendingEntity)
	if err != nil {
		return false, err
	}
	args := []any{
		subject.Kind, subject.ID, subject.Address, subject.ChannelProvider, subject.ChannelUserID,
		deals, handRecordedRequestKinds, followupRequests.acquisitionKinds,
		time.Now().Add(clockSkewAllowance), time.Now(), entity,
	}
	entityArg := storekit.SQLf("$%d", len(args))
	args = append(args, deals)
	dealFilter := storekit.SQLf("$%d", len(args))
	args = append(args, subject.ID)
	contactFilter := storekit.SQLf("$%d", len(args))
	readable, err := readableEvidenceSQL(ctx, `SELECT activity_id FROM activity_link WHERE deal_id=ANY(`+dealFilter+`)
 UNION SELECT source_entity_id FROM consent_qualifying_event
 WHERE contact_id=`+contactFilter+`::uuid AND source_entity_type='activity'`, &args)
	if err != nil {
		return false, err
	}
	visible := activityEntitySQL("a", entityArg) + " AND a.id IN (SELECT id FROM readable_evidence)"
	qualification := qualifyingRecordsSQL("q", "a.id IN (SELECT id FROM readable_evidence)", &args)
	var found bool
	err = tx.QueryRow(ctx, readable+`
		SELECT EXISTS (
			SELECT 1
			  FROM deal d
			  JOIN relationship r ON r.deal_id = d.id
			 WHERE d.id = ANY($6)
			   AND `+liveStakeholderSQL+`
			   AND (
			     EXISTS (
			       SELECT 1
			         FROM activity_link l
			         JOIN activity a ON a.id = l.activity_id
			         JOIN activity_participant p ON p.activity_id = a.id
			        WHERE l.entity_type = 'deal' AND l.deal_id = d.id
			          AND a.archived_at IS NULL
			          AND `+visible+`
			          AND ((`+correspondence.AuthenticatedInboundSQL("a")+` AND `+authorIsTheSubject+`)
			               OR (`+capturedMeetingSQL("$10")+` AND `+participantIsTheSubject+` AND p.relinked_at IS NULL)))
			  OR EXISTS (
			       SELECT 1 FROM consent_qualifying_event q
			        WHERE q.contact_id = $2::uuid
			          AND ((q.about_deal_id = d.id AND q.kind = ANY($7::text[]))
			               OR (`+bookingInquirySQL("q")+` AND EXISTS (
			                     SELECT 1 FROM activity_link bl
			                      WHERE bl.activity_id = q.source_entity_id
			                        AND bl.entity_type = 'deal' AND bl.deal_id = d.id)))
			          AND q.occurred_at <= $9
			          AND q.retracted_at IS NULL
			          AND `+requestCoversSQL("q.recorded_for_addresses", "$3")+`
			          AND `+recordedEntitiesSQL("q.recorded_for_entities", entityArg)+` AND `+qualification+`)
			  OR EXISTS (
			       SELECT 1 FROM contact_acquisition_evidence e
			        WHERE e.contact_id = $2::uuid
			          AND e.source_entity_type = 'deal' AND e.source_entity_id = d.id
			          AND e.kind = ANY($8::text[])
			          AND coalesce(e.occurred_at, e.captured_at) <= $9
			          AND e.request_retracted_at IS NULL
			          AND `+requestCoversSQL("e.recorded_for_addresses", "$3")+`
			          AND `+recordedEntitySQL("e.legal_entity_id", entityArg)+`))
		)`, args...).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("consent: read whether the contact asked about this deal: %w", err)
	}
	return found, nil
}

// handRecordedRequestKinds are the hand-recorded exchanges a deal follow-up
// reads: the contact asking, or the rep meeting them about it.
var handRecordedRequestKinds = []string{KindRequestedBySubject, kindInPerson}

// requestScope names which records count as a request for one kind of message.
type requestScope struct {
	acquisitionKinds []string
	eventKinds       []string
	// quoteOnly keeps only events whose request was for a quote.
	quoteOnly bool
	// perDeal keeps only requests about the deal asked about, or naming no
	// deal. A request about another deal is not this message's request.
	perDeal bool
}

// acquisitionRequestedQuote is the acquisition kind of a contact who asked for
// a quote or a meeting. It owes no notice and supports a follow-up and a quote.
const acquisitionRequestedQuote = "requested_quote_or_meeting"

// followupRequests and quoteRequests are the two scopes the validators read.
// Permission given in person, a callback asked for and a form enquiry support a
// follow-up. Only a request for a quote or meeting supports a quote.
var (
	followupRequests = requestScope{
		acquisitionKinds: []string{acquisitionRequestedQuote, faceToFaceSource},
		eventKinds:       []string{KindRequestedBySubject, KindInquiry},
	}
	quoteRequests = requestScope{
		acquisitionKinds: []string{acquisitionRequestedQuote},
		eventKinds:       []string{KindRequestedBySubject},
		quoteOnly:        true,
		perDeal:          true,
	}
	// subscriptionRequests are what a consent-confirmation mail may answer. They
	// are a request a user logged, a form the contact posted, and the form or
	// event registration the contact came in through.
	subscriptionRequests = requestScope{
		acquisitionKinds: []string{acquisitionEventOrForm},
		eventKinds:       []string{KindRequestedBySubject, KindInquiry},
	}
)

// acquisitionEventOrForm mirrors contacts.AcquiredEventOrForm: a form, booking
// or event registration the contact filled in.
//
// Held by: TestTheFormAcquisitionIsSpelledTheSameOnBothSides
// (backend/gates/acquisitionvocabulary_test.go)
const acquisitionEventOrForm = "event_or_form"

// requestOnRecord reports whether the record holds this contact asking to hear
// from us, within scope. That is a request a rep recorded, a form enquiry, or
// acquisition evidence of a request, never a kind set from a stated source.
//
// A request carried over by a merge covers only the addresses of the record it
// was made on (requestCoversSQL).
//
// No age limit: a request covers the follow-up at the agreed timing. A stop or
// a retraction ends it (RetractQualifyingEvent, and the acquisition request's
// own retraction). occurred_at is caller-stated, so a future date does not count.
func requestOnRecord(ctx context.Context, tx pgx.Tx, subject subjectRef, scope requestScope) (bool, error) {
	_, found, err := latestRequest(ctx, tx, subject, scope, ids.UUID{})
	return found, err
}

// latestRequest is requestOnRecord with the date of the newest request in
// scope, which a quote puts against a marketing objection. A perDeal scope
// reads only requests about deal, or naming no deal; a zero deal reads only
// the ones naming none. So a newer request for one quote does not lift an
// objection for another quote's deal.
func latestRequest(ctx context.Context, tx pgx.Tx, subject subjectRef, scope requestScope, deal ids.UUID) (time.Time, bool, error) {
	newest, found, err := newestRequest(ctx, tx, subject, scope, deal)
	return newest.at, found, err
}

// subjectRequest is the newest request on record. event names its
// consent_qualifying_event row, and is zero for acquisition evidence.
type subjectRequest struct {
	at    time.Time
	event ids.UUID
}

func newestRequest(ctx context.Context, tx pgx.Tx, subject subjectRef, scope requestScope, deal ids.UUID) (subjectRequest, bool, error) {
	sub, known, err := qualifyingSubjectRef(subject)
	if err != nil || !known {
		return subjectRequest{}, false, err
	}
	column := pgx.Identifier{sub.column}.Sanitize()
	entity, err := evidenceEntity(ctx, tx, subject.SendingEntity)
	if err != nil {
		return subjectRequest{}, false, err
	}
	args := []any{
		subject.ID, time.Now().Add(clockSkewAllowance),
		scope.eventKinds, scope.acquisitionKinds, scope.quoteOnly, scope.perDeal, zeroUUIDAsNull(deal),
		subject.Address, entity,
	}
	entityArg := storekit.SQLf("$%d", len(args))
	qualification, err := recordedQualificationSQL(ctx, "q", &args)
	if err != nil {
		return subjectRequest{}, false, err
	}
	args = append(args, subject.Kind == entityContact)
	acquisition := storekit.SQLf("$%d", len(args))
	var out subjectRequest
	var event *ids.UUID
	err = tx.QueryRow(ctx, `
		SELECT asked_at, event_id FROM (
			SELECT coalesce(e.occurred_at, e.captured_at) AS asked_at, NULL::uuid AS event_id
			  FROM contact_acquisition_evidence e
			 WHERE `+acquisition+` AND e.contact_id = $1::uuid
			   AND e.kind = ANY($4::text[])
			   AND coalesce(e.occurred_at, e.captured_at) <= $2
			   AND e.request_retracted_at IS NULL
			   AND e.stated_source IS NULL
			   AND (NOT $6 OR e.source_entity_type IS DISTINCT FROM 'deal'
			        OR e.source_entity_id = $7::uuid)
			   AND `+requestCoversSQL("e.recorded_for_addresses", "$8")+`
			   AND `+recordedEntitySQL("e.legal_entity_id", entityArg)+`
			UNION ALL
			SELECT q.occurred_at, q.id
			  FROM consent_qualifying_event q
			 WHERE q.`+column+` = $1::uuid
			   AND q.kind = ANY($3::text[])
			   AND q.occurred_at <= $2
			   AND q.retracted_at IS NULL
			   AND (q.asks_for_quote OR NOT $5)
			   AND (NOT $6 OR q.about_deal_id IS NULL OR q.about_deal_id = $7::uuid)
			   AND `+requestCoversSQL("q.recorded_for_addresses", "$8")+`
			   AND `+recordedEntitiesSQL("q.recorded_for_entities", entityArg)+` AND `+qualification+`
		) requests ORDER BY asked_at DESC LIMIT 1`, args...).Scan(&out.at, &event)
	if errors.Is(err, pgx.ErrNoRows) {
		return subjectRequest{}, false, nil
	}
	if err != nil {
		return subjectRequest{}, false, fmt.Errorf("consent: read what this recipient asked for: %w", err)
	}
	if event != nil {
		out.event = *event
	}
	return out, true, nil
}

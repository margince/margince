// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// A remembered exchange has no captured source record. Its author, note,
// date and recipient scope let later send checks judge the assertion.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// kindInPerson is an exchange that happened in a room: a card handed over at a
// trade fair, a conversation at a stand. What it allows is in facetoface.go.
//
// Held by: TestRecordingAnExchangeRefusesWhatItCannotStandBehind
// (backend/internal/modules/consent/qualifyingevent_integration_test.go), whose
// first case sends a derived kind and requires the refusal.
const kindInPerson = "in_person"

// KindRequestedBySubject is the contact asking us to write to them, away from
// every system: a phone call, a conversation at a counter, a message on a
// channel this product does not capture.
//
// A SECOND HAND-RECORDED KIND RATHER THAN A WIDER in_person. The rep who took
// the call has to say what happened, and "in person" says they were in a room
// together when they were not. A reader asking later what evidence stands
// behind a send gets the answer in the word.
//
// Exported because the review's context form names it: a rep answering "they
// asked me for this" is recording exactly this kind, and one spelling of the
// word is what stops the form and the store disagreeing about what was written.
const KindRequestedBySubject = "requested_by_subject"

// kindInboundMessage is the event derived from mail the contact wrote to us.
const kindInboundMessage = "inbound_message"

// handRecordedKinds are the kinds a user or their agent may assert. Every other kind is
// derived from records, and a hand-written one would be a second, unbacked
// answer to a question the data already settles.
//
// Both of these need a NOTE and carry no source row, which is the shape the
// table's evidence CHECK requires of them — there is nothing to cite, so the
// note is the evidence.
var handRecordedKinds = map[string]bool{
	kindInPerson:           true,
	KindRequestedBySubject: true,
}

// KindMeeting is the event derived from a meeting the subject was in
// (qualifyingground.go). Exported because the capture ladder reads the same
// fact — a contact we are meeting is a counterparty — and one spelling of the
// word is what stops the two answers drifting apart.
const KindMeeting = "meeting"

// KindInquiry is the event a subject writes by ASKING — a public booking form,
// and the other doors ADR-0098 D2 names beside it. Exported because the door
// that takes the inquiry is not this module, and the word has to be the same on
// both sides of that edge.
const KindInquiry = "inquiry"

// noteMaxRunes bounds what the evidence may be. A sentence saying where a card
// changed hands is the whole need; a page of prose in this column is somebody
// using it as a notes field, and the record has one of those.
const noteMaxRunes = 500

// fieldNote is the field name a refusal about the note carries, which is what
// the surface highlights.
const fieldNote = "note"

const (
	exchangeOccurredArg = "occurred"
	exchangeActorArg    = "actor"
	exchangeDealArg     = "deal"
	exchangeEntityField = "legal_entity_id"
)

// fieldOccurredAt is the same, for the date.
const fieldOccurredAt = "occurred_at"

// clockSkewAllowance is how far ahead of this server a client's clock may be
// before a date reads as a claim about the future rather than a fast watch.
const clockSkewAllowance = 5 * time.Minute

// RecordQualifyingEventInput is one exchange, stated by the colleague who was there.
type RecordQualifyingEventInput struct {
	sendingEntity *ids.UUID
	Kind          string
	Note          string
	OccurredAt    time.Time
	// AsksForQuote says the contact asked for a quote or an offer. Only a
	// request the subject made may say so. Only such a request bears out a
	// quote; a request to be called back does not.
	AsksForQuote bool
	// AboutDeal names the deal the request was about; zero names none. A deal
	// follow-up and a quote on a deal rest only on a request about that deal.
	AboutDeal ids.UUID
}

// RecordInquiry records that this contact asked for a meeting themselves, from
// address.
//
// No principal gate, and that is the point of it: the caller is the PUBLIC
// booking door, which has no session at all. What bounds it is the fact it
// records — the door has just committed a meeting this contact booked, and the
// row cites that meeting. It asserts nothing a seat could not see for itself on
// the record.
//
// It is `captured` rather than `human`: nobody typed this claim, the door that
// took the booking wrote it. The hand-recorded verbs beside it stay a named
// user's assertion with no other evidence, made by them or the agent on their
// passport. They keep their RequireHumanOrItsAgent.
func (s *Store) RecordInquiry(
	ctx context.Context, contactID ids.ContactID, activityID ids.UUID, address string,
) error {
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		holder, err := holdSurvivingContact(ctx, tx, contactID)
		if err != nil {
			return err
		}
		if err := RecordSubjectInquiry(ctx, tx, holder.String(), QualifyingEvent{
			Kind: KindInquiry,
			// WHEN THEY ASKED, which is now — not when the meeting they booked
			// is scheduled for. A booking is routinely made for a date weeks
			// out, and the verdict reads the most recent event against a reply
			// window: an inquiry dated forward would hold the contact qualified
			// from a moment that has not happened yet. The hand-recorded verb
			// below refuses a future date for the same reason and says so.
			//
			// Taken here rather than from the caller because the caller is
			// observing a fact rather than asserting one: the door knows a
			// booking just arrived, and the moment it arrived is this store's
			// to stamp.
			OccurredAt:       s.now(),
			SourceEntityType: entityActivity,
			SourceEntityID:   activityID.String(),
		}, address, by); err != nil {
			return err
		}
		// A merged record's acquisitions of another address are not settled by this booking.
		rows, err := tx.Query(ctx, `SELECT id FROM contact_acquisition_evidence WHERE contact_id = $1 AND `+requestCoversSQL("recorded_for_addresses", "$2")+` ORDER BY id FOR UPDATE`, holder, address)
		if err != nil {
			return err
		}
		acquisitions, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		if err != nil {
			return err
		}
		_, err = SettleWhenSubjectReachedOutTx(ctx, tx, acquisitions, activityID, s.now())
		return err
	})
}

// holdSurvivingContact locks the contact a door named, or the survivor a merge
// has since retired them into, and answers which one it holds. Held to commit,
// so a merge still to come waits for the write and carries it.
//
// One hop, as survivingSubject: a survivor later merged away has its rows
// carried by that merge.
func holdSurvivingContact(ctx context.Context, tx pgx.Tx, contactID ids.ContactID) (ids.ContactID, error) {
	err := auth.LockSubjectLive(ctx, tx, entityContact, contactID.UUID)
	if !errors.Is(err, apperrors.ErrNotFound) {
		return contactID, err
	}
	surviving, err := survivingSubject(ctx, tx, contactID.UUID)
	if err != nil {
		return ids.ContactID{}, err
	}
	if surviving == contactID.UUID {
		return ids.ContactID{}, apperrors.ErrNotFound
	}
	survivor := ids.From[ids.ContactKind](surviving)
	return survivor, auth.LockSubjectLive(ctx, tx, entityContact, survivor.UUID)
}

// validated checks a hand-recorded exchange before any database work and
// returns its trimmed note.
func (in RecordQualifyingEventInput) validated(now time.Time) (string, error) {
	if !handRecordedKinds[in.Kind] {
		return "", &InvalidQualifyingEventError{
			Field: fieldKind,
			Reason: "only an exchange in person or a request the subject made themselves is " +
				"recorded by hand; the rest are derived",
		}
	}
	if in.AsksForQuote && in.Kind != KindRequestedBySubject {
		return "", &InvalidQualifyingEventError{
			Field: "asks_for_quote", Reason: "only a request the recipient made can ask for a quote",
		}
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		return "", &InvalidQualifyingEventError{
			Field:  fieldNote,
			Reason: "a hand-recorded exchange has no other evidence, so it needs one",
		}
	}
	if len([]rune(note)) > noteMaxRunes {
		return "", &InvalidQualifyingEventError{
			Field: fieldNote, Reason: fmt.Sprintf("keep it under %d characters", noteMaxRunes),
		}
	}
	if in.OccurredAt.IsZero() {
		return "", &InvalidQualifyingEventError{
			Field: fieldOccurredAt, Reason: "say when it happened, not when it was typed in",
		}
	}
	// An exchange somebody remembers happened in the PAST. A future date is not
	// a memory, and the verdict reads the most recent row — so a fabricated one
	// would authorize sending now and shadow the genuine evidence under it. The
	// small skew allowance is for a client clock that runs fast, not for a
	// claim about tomorrow.
	if in.OccurredAt.After(now.Add(clockSkewAllowance)) {
		return "", &InvalidQualifyingEventError{
			Field: fieldOccurredAt, Reason: "an exchange you remember happened before now",
		}
	}
	return note, nil
}

// RecordQualifyingEvent records a fact under the contact's update authority.
func (s *Store) RecordQualifyingEvent(ctx context.Context, contactID ids.ContactID, in RecordQualifyingEventInput) (QualifyingEvent, error) {
	return s.recordQualifyingSubject(ctx, RecordInput{ContactID: contactID}, in)
}

// RecordLeadQualifyingEvent keeps the exchange on its lead until a merge or promotion carries it.
func (s *Store) RecordLeadQualifyingEvent(ctx context.Context, leadID ids.LeadID, in RecordQualifyingEventInput) (QualifyingEvent, error) {
	return s.recordQualifyingSubject(ctx, RecordInput{LeadID: leadID}, in)
}

func (s *Store) recordQualifyingSubject(ctx context.Context, target RecordInput, in RecordQualifyingEventInput) (QualifyingEvent, error) {
	var out QualifyingEvent
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = s.recordQualifyingSubjectTx(ctx, tx, target, in)
		return err
	})
	return out, err
}

// recordQualifyingEventTx is RecordQualifyingEvent on the caller's transaction.
func (s *Store) recordQualifyingEventTx(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, in RecordQualifyingEventInput) (QualifyingEvent, error) {
	return s.recordQualifyingSubjectTx(ctx, tx, RecordInput{ContactID: contactID}, in)
}

func (s *Store) recordQualifyingSubjectTx(
	ctx context.Context, tx pgx.Tx, target RecordInput, in RecordQualifyingEventInput,
) (QualifyingEvent, error) {
	note, err := in.validated(s.now())
	if err != nil {
		return QualifyingEvent{}, err
	}
	sub, err := consentSubject(target)
	if err != nil {
		return QualifyingEvent{}, err
	}
	// Here as well as on the route: automatic work never asserts that a contact
	// met somebody, and an in-process caller would otherwise reach the row.
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return QualifyingEvent{}, err
	}
	if err := requireUpdateOnSubject(ctx, sub.entityType); err != nil {
		return QualifyingEvent{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return QualifyingEvent{}, err
	}

	out := QualifyingEvent{Kind: in.Kind, Note: note, OccurredAt: in.OccurredAt, AsksForQuote: in.AsksForQuote}
	if err := writeExchangeTx(ctx, tx, sub, in, note, by, &out); err != nil {
		return QualifyingEvent{}, err
	}
	return out, nil
}

// writeExchangeTx writes one validated exchange and its audit row, or fills out
// with the row a retry matched.
func writeExchangeTx(
	ctx context.Context, tx pgx.Tx, sub subject, in RecordQualifyingEventInput,
	note, by string, out *QualifyingEvent,
) error {
	// The row-scope probe first: this changes what may be sent to a contact,
	// which changes their record. Held to commit, so a merge of this contact
	// carries the row instead of committing before it lands on the retired one.
	if err := auth.HoldWritableLive(ctx, tx, sub.entityType, sub.id); err != nil {
		return err
	}
	if !in.AboutDeal.IsZero() {
		if err := auth.EnsureLinkTarget(ctx, tx, "deal", in.AboutDeal); err != nil {
			return err
		}
	}
	// The same exchange, sent again, is one exchange. A retry (a double click,
	// a client that resends on a timeout) must not stack a second row. The rows
	// are the legal evidence, and a duplicate is a claim nobody made.
	//
	// Matched on the contact, the moment and the words, which two different
	// exchanges with one contact never all share. A retracted row matches too,
	// so a replay answers the row as it stands and does not bring it back.
	entity, err := qualifyingWriterEntity(ctx, tx, in.sendingEntity)
	if err != nil {
		return err
	}
	column := pgx.Identifier{sub.column}.Sanitize()
	if err := tx.QueryRow(ctx, `
 INSERT INTO consent_qualifying_event
 (`+column+`,kind,note,occurred_at,source,captured_by,asks_for_quote,about_deal_id,recorded_for_entities)
 SELECT @subject,@kind,@note,@occurred,@source,@actor,@quote,@deal,ARRAY[@entity]::uuid[]
 WHERE NOT EXISTS (SELECT 1 FROM consent_qualifying_event
 WHERE `+column+`=@subject AND kind=@kind AND note=@note AND occurred_at=@occurred
 AND about_deal_id IS NOT DISTINCT FROM @deal AND @entity=ANY(recorded_for_entities))
 RETURNING id::text`, pgx.StrictNamedArgs{
		fieldSubject: sub.id, fieldKind: in.Kind, fieldNote: note, exchangeOccurredArg: in.OccurredAt,
		carrySourceArg: handRecordedSource(ctx), exchangeActorArg: by, "quote": in.AsksForQuote,
		exchangeDealArg: zeroUUIDAsNull(in.AboutDeal), "entity": entity,
	}).Scan(&out.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return standingExchange(ctx, tx, sub, in.AboutDeal, entity, out)
		}
		return fmt.Errorf("consent: recording the exchange: %w", err)
	}
	if sub.entityType == entityLead {
		if err := bindQualifyingAddresses(ctx, tx, sub); err != nil {
			return err
		}
	}
	// Audit-only, like every other consent-basis write beside it. The closed
	// public-event catalog carries no type for a lawful basis. An auditor asks
	// who said this happened and what they said, which the row answers.
	//
	// The audit names the subject whose update right admitted this assertion.
	_, err = storekit.AuditEvent(ctx, tx, "update", sub.entityType, sub.id, map[string]any{
		"qualifying_event":  in.Kind,
		exchangeEntityField: entity,
		fieldNote:           note,
		fieldOccurredAt:     in.OccurredAt.UTC().Format(time.RFC3339),
		"about_deal":        zeroUUIDAsNull(in.AboutDeal),
	})
	return err
}

// standingExchange fills out with the row a retried record matched, retracted
// or not.
func standingExchange(ctx context.Context, tx pgx.Tx, sub subject, deal, entity ids.UUID, out *QualifyingEvent) error {
	column := pgx.Identifier{sub.column}.Sanitize()
	if err := tx.QueryRow(ctx, `
 SELECT id::text,asks_for_quote,retracted_at IS NOT NULL FROM consent_qualifying_event
 WHERE `+column+`=@subject AND kind=@kind AND note=@note AND occurred_at=@occurred
 AND about_deal_id IS NOT DISTINCT FROM @deal AND @entity=ANY(recorded_for_entities)
 ORDER BY created_at LIMIT 1`, pgx.StrictNamedArgs{
		fieldSubject: sub.id, fieldKind: out.Kind, fieldNote: out.Note, exchangeOccurredArg: out.OccurredAt,
		exchangeDealArg: zeroUUIDAsNull(deal), "entity": entity,
	}).Scan(&out.ID, &out.AsksForQuote, &out.Retracted); err != nil {
		return fmt.Errorf("consent: reading the exchange already on file: %w", err)
	}
	return nil
}

// RetractQualifyingEvent withdraws an exchange recorded by hand. The row stays
// as the record of what was said and when it was taken back; no send and no
// verdict reads it any more.
//
// A derived exchange stands on a captured record; archiving that record
// ends it. A hand-recorded statement uses the same gate for write and retraction.
func (s *Store) RetractQualifyingEvent(ctx context.Context, contactID ids.ContactID, eventID ids.UUID) error {
	return s.retractQualifyingSubject(ctx, RecordInput{ContactID: contactID}, eventID)
}

// RetractLeadQualifyingEvent withdraws the lead's statement without converting its record.
func (s *Store) RetractLeadQualifyingEvent(ctx context.Context, leadID ids.LeadID, eventID ids.UUID) error {
	return s.retractQualifyingSubject(ctx, RecordInput{LeadID: leadID}, eventID)
}

func (s *Store) retractQualifyingSubject(ctx context.Context, target RecordInput, eventID ids.UUID) error {
	sub, err := consentSubject(target)
	if err != nil {
		return err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	if err := requireUpdateOnSubject(ctx, sub.entityType); err != nil {
		return err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.HoldWritableLive(ctx, tx, sub.entityType, sub.id); err != nil {
			return err
		}
		var kind string
		var occurred time.Time
		column := pgx.Identifier{sub.column}.Sanitize()
		err := tx.QueryRow(ctx, `
			UPDATE consent_qualifying_event
			   SET retracted_at = now(), retracted_by = @actor
			 WHERE id = @event AND `+column+` = @subject AND kind = ANY(@kinds::text[]) AND retracted_at IS NULL
			RETURNING kind, occurred_at`, pgx.StrictNamedArgs{"event": eventID, fieldSubject: sub.id, exchangeActorArg: by, "kinds": handRecordedKindList()}).Scan(&kind, &occurred)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("consent: withdrawing the exchange: %w", err)
		}
		// Audit-only, as recording is: the public-event catalog has no type for
		// a lawful basis, and the trail answers who withdrew what.
		_, err = storekit.AuditEvent(ctx, tx, "update", sub.entityType, sub.id, map[string]any{
			"qualifying_event_retracted": kind,
			fieldOccurredAt:              occurred.UTC().Format(time.RFC3339),
		})
		return err
	})
}

// handRecordedKindList is handRecordedKinds as a statement argument.
func handRecordedKindList() []string {
	out := make([]string, 0, len(handRecordedKinds))
	for kind := range handRecordedKinds {
		out = append(out, kind)
	}
	return out
}

// handRecordedSource is the source column of a hand-recorded exchange. An agent's
// row says so, because this row is the legal evidence and an agent was not there.
func handRecordedSource(ctx context.Context) string {
	if actor, ok := principal.Actor(ctx); ok && actor.Type == principal.PrincipalAgent {
		return sourceKindAgent
	}
	return sourceKindHuman
}

// InvalidQualifyingEventError refuses a claim the record could not stand
// behind, naming the field so the surface can point at it.
type InvalidQualifyingEventError struct {
	Field  string
	Reason string
}

func (e *InvalidQualifyingEventError) Error() string { return e.Field + ": " + e.Reason }

// FieldFault carries the verdict to every surface, as this module's other
// refusals do.
func (e *InvalidQualifyingEventError) FieldFault() (field, code, message string) {
	return e.Field, codeInvalid, e.Reason
}

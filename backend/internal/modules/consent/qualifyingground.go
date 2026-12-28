// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// What on the record implies that correspondence is lawful, when the subject
// has recorded no answer of their own.
//
// Split from verdict.go for the file-length ceiling, and the seam is the honest
// one: that file decides a VERDICT from a contact's own answer and this one
// finds the IMPLIED ground beneath it. The two are asked in that order —
// correspondenceVerdict reads the recorded state first and only reaches here
// when there is none — so keeping them apart keeps the precedence visible.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// latestQualifyingEvent finds the most recent thing on the record that makes
// correspondence lawful.
//
// It looks in two places, and the order is the point. A TYPED row wins: an
// in-person exchange or an inquiry is something a named human recorded, and it
// carries the note or the reference a dispute asks for. Failing that the
// captured timeline answers for itself — an inbound message from this contact IS
// the qualifying event, which is what "deterministic and derivable from
// captured data" means (ADR-0098 D2).
//
// Deriving rather than requiring a written row is what keeps the rule honest on
// day one: every mailbox this product has ever captured already contains the
// evidence, and a model that only recognised events recorded after this build
// shipped would tell a rep they may not answer somebody who wrote to them last
// week.
//
// SINCE BOUNDS BOTH SOURCES, and it is the reply window
// (authorizewindows.go). An event older than it stops supporting an unprompted
// message: somebody who asked a question two years ago and never came back has
// not agreed to an ongoing relationship, and treating one inbound as permanent
// authority is what let unrelated cold outreach ride on a single old message.
//
// What this does NOT bound is a same-thread reply. That path never reaches
// here — resolveCategory answers CategoryReplyToInbound from the anchor before
// the legacy verdict is consulted — so a rep answering a months-old thread is
// unaffected. The window governs contact the subject did not prompt.
//
// address names the recipient the event must cover (requestCoversSQL); nil asks
// about the contact as a whole, which only the legacy verdict does.
func latestQualifyingEvent(ctx context.Context, tx pgx.Tx, contactID string, since, asOf time.Time, address *string, entity ids.UUID) (QualifyingEvent, eventSource, error) {
	entity, err := evidenceEntity(ctx, tx, entity)
	if err != nil {
		return QualifyingEvent{}, sourceNone, err
	}
	event, found, err := recordedQualifyingEvent(ctx, tx, contactID, since, asOf, address, entity)
	if err != nil {
		return QualifyingEvent{}, sourceNone, err
	}
	if found {
		return event, sourceRecorded, nil
	}
	event, found, err = inboundQualifyingEvent(ctx, tx, subjectRef{Kind: entityContact, ID: contactID, Address: optional.OrEmpty(address)}, since, entity)
	if err != nil {
		return QualifyingEvent{}, sourceNone, err
	}
	if found {
		return event, sourceDerived, nil
	}
	// And a MEETING, last of the three because it is the newest arm rather than
	// the weakest — a meeting is stronger evidence than an inbound message. The
	// order costs nothing: each arm answers about a different record, so at most
	// one of them describes any given fact, and reaching this one means neither
	// a human nor the mail timeline had already answered.
	event, found, err = meetingQualifyingEvent(ctx, tx, contactID, since, asOf, entity)
	if err != nil {
		return QualifyingEvent{}, sourceNone, err
	}
	if found {
		return event, sourceDerived, nil
	}
	return QualifyingEvent{}, sourceNone, nil
}

// eventSource says where a qualifying event came from, and therefore whether
// the transmit path still owes it a stamp.
//
// One value rather than two adjacent bools: `found` and `derived` are the same
// type in neighbouring positions, so nothing but care stopped a future arm
// returning them the wrong way round — and returning them the wrong way round
// means either stamping a duplicate of a row that already exists, or relying on
// a basis that was never written down.
type eventSource int

const (
	// sourceNone: nothing on the record makes correspondence lawful.
	sourceNone eventSource = iota
	// sourceRecorded: a stored row already proves it, so there is nothing to stamp.
	sourceRecorded
	// sourceDerived: read off the timeline, and the transmit path must record it
	// before relying on it (Art 5(2)).
	sourceDerived
)

// RecordDerivedQualifyingEvent stamps a derived qualifying event onto the
// record, so what authorized a send is a fact somebody can look up rather than
// a computation this build happened to make.
//
// ADR-0098 D2 requires the flip be "stamped with which event and when", and
// Art 5(2) is why: a lawful basis nobody wrote down is an assertion, and the
// controller carries the burden of showing it. Deriving the event at read time
// answers the question correctly; it does not answer it accountably.
//
// Only the TRANSMIT path calls this. A preview authorizes nothing, and writing
// a legal fact because somebody opened a composer would record a basis for a
// message that was never sent.
//
// The insert is idempotent on the source record — the same inbound message
// re-derived on the next send must not stack a second row claiming a second
// event happened — and the guarantee is the database's unique index, not a
// check this function performs and a concurrent caller races past.
func RecordDerivedQualifyingEvent(ctx context.Context, tx pgx.Tx, contactID string, event QualifyingEvent, capturedBy string) error {
	if err := stampQualifyingEvent(ctx, tx, contactID, event, sourceKindDerived, capturedBy, nil); err != nil {
		return fmt.Errorf("consent: stamp the qualifying event that allowed this send: %w", err)
	}
	return nil
}

// RecordSubjectInquiry stamps the event a subject writes by ASKING: they filled
// in a public booking form, which is them initiating correspondence as surely as
// writing a message is (ADR-0098 D2 lists form, booking and call together).
//
// Written when it HAPPENS rather than derived when somebody sends, and that is
// the difference from the row above. An inquiry leaves no inbound message on the
// timeline — nobody wrote to us, they filled in a form — so there is nothing for
// a later derivation to read, and an event nobody records is a basis nobody has.
//
// The booked meeting is the evidence: the row cites it, which is what makes this
// answerable to somebody asking WHY this contact could be mailed. The source is
// `captured` rather than `derived` because no reading produced it — the door
// that took the booking knew.
//
// It shares stampQualifyingEvent with the derived writer deliberately. The two
// arrive by different routes and mean different things, and the row they write
// is one row with one idempotency rule; spelling that twice is how the two come
// to disagree about what a duplicate is.
//
// The row covers only the address the subject booked from, so the request is
// not read as one for the contact's other addresses.
func RecordSubjectInquiry(
	ctx context.Context, tx pgx.Tx, contactID string, event QualifyingEvent, address, capturedBy string,
) error {
	booker := correspondence.Fold(address)
	if booker == "" {
		return errors.New("consent: an inquiry names the address it was made from")
	}
	if err := stampQualifyingEvent(ctx, tx, contactID, event, sourceKindCaptured, capturedBy, []string{booker}); err != nil {
		return fmt.Errorf("consent: stamp the inquiry this contact made: %w", err)
	}
	return nil
}

// The `source` column's values. A user's own claim writes sourceKindHuman and
// their agent's writes sourceKindAgent (qualifyingevent.go). The rest are machine.
const (
	sourceKindHuman = "human"
	sourceKindAgent = "agent"
	// sourceKindDerived: read off the timeline at send time.
	sourceKindDerived = "derived"
	// sourceKindCaptured: the door that took the event wrote it as it happened.
	sourceKindCaptured = "captured"
)

// stampQualifyingEvent is the one insert every machine-written qualifying event
// goes through.
//
// ON CONFLICT, not NOT EXISTS: two concurrent writers naming the same source
// record both pass a read-then-write check and both insert. The unique index on
// the source record is what actually makes this idempotent — which also means a
// booking already stamped as an inquiry is not stamped again when the send path
// later derives something from the same activity.
func stampQualifyingEvent(
	ctx context.Context, tx pgx.Tx, contactID string, event QualifyingEvent, source, capturedBy string, addresses []string,
) error {
	entities, found, err := qualifyingSourceEntities(ctx, tx, event)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	_, err = tx.Exec(ctx, `
 INSERT INTO consent_qualifying_event
 (contact_id,kind,source_entity_type,source_entity_id,occurred_at,source,captured_by,recorded_for_entities,recorded_for_addresses)
 VALUES (@subject,@kind,@source_type,@source_id,@occurred,@source,@actor,@entities,@addresses)
 ON CONFLICT (contact_id,source_entity_type,source_entity_id) WHERE source_entity_id IS NOT NULL
 DO UPDATE SET recorded_for_entities=ARRAY(SELECT DISTINCT unnest(
 coalesce(consent_qualifying_event.recorded_for_entities,'{}'::uuid[]) || EXCLUDED.recorded_for_entities) ORDER BY 1)
 WHERE NOT EXCLUDED.recorded_for_entities <@ coalesce(consent_qualifying_event.recorded_for_entities,'{}'::uuid[])`,
		pgx.StrictNamedArgs{
			fieldSubject: contactID, fieldKind: event.Kind, "source_type": event.SourceEntityType,
			"source_id": event.SourceEntityID, exchangeOccurredArg: event.OccurredAt, carrySourceArg: source,
			exchangeActorArg: capturedBy, "entities": entities, "addresses": addresses,
		})
	return err
}

// Human statements and booking inquiries are recorded facts. Inferred events
// are re-read from their source so a cached decision cannot outlive a correction.
func recordedQualifyingEvent(ctx context.Context, tx pgx.Tx, contactID string, since, asOf time.Time, address *string, entity ids.UUID) (QualifyingEvent, bool, error) {
	sub, known, err := qualifyingSubjectRef(subjectRef{Kind: entityContact, ID: contactID})
	if err != nil || !known {
		return QualifyingEvent{}, false, err
	}
	return recordedSubjectQualifyingEvent(ctx, tx, sub, since, asOf, address, entity)
}

func recordedSubjectQualifyingEvent(ctx context.Context, tx pgx.Tx, sub subject, since, asOf time.Time, address *string, entity ids.UUID) (QualifyingEvent, bool, error) {
	column := pgx.Identifier{sub.column}.Sanitize()
	var event QualifyingEvent
	var id string
	var sourceType, sourceID, note *string
	var args []any
	arg := func(value any) string { args = append(args, value); return storekit.SQLf("$%d", len(args)) }
	contact, from, until, addr := arg(sub.id), arg(since), arg(asOf), arg(address)
	entityArg := arg(entity)
	qualification, err := recordedQualificationSQL(ctx, "q", &args)
	if err != nil {
		return QualifyingEvent{}, false, err
	}
	err = tx.QueryRow(ctx, `
		SELECT id, kind, occurred_at, source_entity_type, source_entity_id, note
		FROM consent_qualifying_event q
		WHERE `+column+` = `+contact+` AND occurred_at >= `+from+` AND occurred_at <= `+until+` AND retracted_at IS NULL
		  AND (`+addr+`::text IS NULL OR `+requestCoversSQL("recorded_for_addresses", addr)+`)
		  AND `+recordedEntitiesSQL("recorded_for_entities", entityArg)+`
          AND `+qualification+`
		ORDER BY occurred_at DESC
		LIMIT 1`, args...).Scan(&id, &event.Kind, &event.OccurredAt, &sourceType, &sourceID, &note)
	if errors.Is(err, pgx.ErrNoRows) {
		return QualifyingEvent{}, false, nil
	}
	if err != nil {
		return QualifyingEvent{}, false, fmt.Errorf("read the qualifying event: %w", err)
	}
	if sourceType != nil {
		event.SourceEntityType = *sourceType
	}
	if sourceID != nil {
		event.SourceEntityID = *sourceID
	}
	if note != nil {
		event.Note = *note
	}
	if handRecordedKinds[event.Kind] {
		event.ID = id
	}
	return event, true, nil
}

// liveInboundSQL admits an unarchived message that came in. The batch read of
// the same question uses it too.
const liveInboundSQL = `a.direction = 'inbound' AND a.archived_at IS NULL`

// inboundQualifyingEvent derives the event from the captured timeline: they
// WROTE to us, and the message itself is the proof.
//
// Authorship, not filing. The activity is reached through activity_link — the
// same table every contact-scoped timeline read walks, so this cannot count a
// message the record does not show — but a link is a FILING and says only that
// the message belongs on this contact's record. Being copied on a message
// somebody else wrote is not the subject initiating correspondence, and
// counting it would let anyone manufacture a lawful basis for writing to a
// third party by putting them in Cc. So the participant row has to name them as
// the author too, through the shared authorIsTheSubject rule. It names them by
// record, or by address or channel account on a row that names no record.
//
// Both halves are load-bearing. Without the link this would count a message
// nobody filed under the contact; without the authorship test it counts one they
// merely received. Capture files a message under every participant it resolves
// (capture/sinkmaillinks.go), so the link alone stopped meaning authorship the
// moment a cc'd contact could be filed under.
func inboundQualifyingEvent(ctx context.Context, tx pgx.Tx, subject subjectRef, since time.Time, entity ids.UUID) (QualifyingEvent, bool, error) {
	var event QualifyingEvent
	var activityID string
	args := []any{subject.Kind, subject.ID, subject.Address, subject.ChannelProvider, subject.ChannelUserID, since, entity}
	entityArg := storekit.SQLf("$%d", len(args))
	visible, err := activityEvidenceSQL(ctx, entityArg, &args)
	if err != nil {
		return QualifyingEvent{}, false, err
	}
	err = tx.QueryRow(ctx, `
		SELECT a.id, a.occurred_at
		FROM activity a
		JOIN activity_link l ON l.activity_id = a.id AND l.contact_id = $2::uuid
		JOIN activity_participant p ON p.activity_id = a.id
		WHERE `+liveInboundSQL+`
		  AND `+authorIsTheSubject+`
		  AND `+occurredday.FromSQL("a", "$6")+`
		  AND `+visible+`
		ORDER BY a.occurred_at DESC
		LIMIT 1`, args...).Scan(&activityID, &event.OccurredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return QualifyingEvent{}, false, nil
	}
	if err != nil {
		return QualifyingEvent{}, false, fmt.Errorf("read the inbound qualifying message: %w", err)
	}
	event.Kind = kindInboundMessage
	event.SourceEntityType = entityActivity
	event.SourceEntityID = activityID
	return event, true, nil
}

// meetingQualifyingEvent derives the event from a meeting the subject was in.
//
// A meeting is stronger evidence than an inbound message, and the product could
// not see one. An email can be unsolicited — anybody may write to us — while a
// meeting means both sides put time in a calendar. So a partner we had invited,
// and were meeting next week, was refused as somebody who "has never written to
// you", and the invitation itself made it worse: the classifier read a machine
// generated calendar mail as transactional and judged the contact noise on it.
//
// ATTENDANCE, from the participant rows, not the counterparty. A meeting names
// no counterparty at all — attendance is a LIST, so the calendar mapper leaves
// the field unset — which is exactly why the mail-shaped derivation above could
// never answer for one.
//
// FOUR BOUNDS, and every one of them is what stops this being a way to write
// your own permission slip. A qualifying event makes it LAWFUL to mail somebody,
// and everything below is caller-supplied unless it is bounded.
//
// A CONNECTOR must have captured it. `POST /activities` takes kind, occurred_at
// and links from the request body, and the log path stamps a participant row for
// every linked contact (activities/participantlog.go) — so any seat that can see
// a contact could otherwise log a "meeting" naming them and mail them on the
// strength of it. A connector-captured meeting came from a calendar the mailbox
// owner actually holds. This is the same boundary capture's own noise sweep
// draws, for the same reason.
//
// And it must NAME NOBODY, which is the bound the connector clause cannot carry.
// A connector reports the kind per message and the extension ingress copies it
// off a third-party unit's record with no vocabulary check in front of it
// (compose/extingress.go), so a message a connector really did capture can wear
// this kind and still be mail. Mail is what the arm above weighs, on the
// authorship test this one deliberately does not apply — so without this clause
// a message somebody was merely copied on, relabelled, is a permission slip to
// write to everyone who was on it. Counterparty-less is the shape no caller
// forges by choosing a string: attendance is a list, and the calendar mapper is
// what leaves the field unset.
//
// Capture's read of the same rows answers the forged word differently, and the
// difference is structural rather than a disagreement: it runs inside the
// capture transaction, so it can leave the row under judgement out of the answer
// that outranks a judgement (capture's metInPersonTx). This one reads long after
// that row was written and has nothing to leave out, so the shape is what it
// has.
//
// The meeting must not have been DECLINED or abandoned. meeting_status carries
// `no_show` and `canceled`, and neither is a meeting that happened: an invitation
// somebody declined is the opposite of evidence they welcome contact. NULL is
// admitted — the calendar mappers record no acceptance state, so most captured
// meetings carry none, and refusing those would refuse the whole feature.
//
// And it must have taken place by the reading clock (relstrength.MeetingInTouchSQL). A
// booking still in the diary is not ground yet: the derived row is stamped and
// read back later without revalidating its source.
//
// No authorship test, unlike the inbound arm — that is a difference rather than
// an omission. That arm needs role 'from' because a filing link says only that a
// message belongs on somebody's record, and being copied on somebody else's mail
// initiates nothing. Attendance carries no such ambiguity: every attendee of a
// meeting a connector captured is a party to it.
func meetingQualifyingEvent(ctx context.Context, tx pgx.Tx, contactID string, since, asOf time.Time, entity ids.UUID) (QualifyingEvent, bool, error) {
	var event QualifyingEvent
	var activityID string
	args := []any{contactID, since, asOf, entity}
	entityArg := storekit.SQLf("$%d", len(args))
	visible, err := activityEvidenceSQL(ctx, entityArg, &args)
	if err != nil {
		return QualifyingEvent{}, false, err
	}
	err = tx.QueryRow(ctx, `
		SELECT a.id, a.occurred_at
		FROM activity a
		JOIN activity_participant p ON p.activity_id = a.id AND p.contact_id = $1::uuid AND p.relinked_at IS NULL
		WHERE `+capturedMeetingSQL("$3")+`
		  AND `+occurredday.FromSQL("a", "$2")+`
		  AND `+visible+`
		ORDER BY a.occurred_at DESC
		LIMIT 1`, args...).Scan(&activityID, &event.OccurredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return QualifyingEvent{}, false, nil
	}
	if err != nil {
		return QualifyingEvent{}, false, fmt.Errorf("read the qualifying meeting: %w", err)
	}
	event.Kind = KindMeeting
	event.SourceEntityType = entityActivity
	event.SourceEntityID = activityID
	return event, true, nil
}

// capturedMeetingSQL is "activity a is a meeting that counts as evidence". A
// connector captured it and it names no counterparty string. It was not declined
// or abandoned, and it took place by asOf (relstrength.MeetingInTouchSQL). A
// meeting a rep typed by hand is not evidence of anything the contact did.
// meetingQualifyingEvent and requestedNegotiation both read this one rule.
func capturedMeetingSQL(asOf string) string {
	// A caller matching the subject on a participant row also guards
	// `p.relinked_at IS NULL`: a relinked row is a member's edit, not attendance.
	return `a.kind = 'meeting' AND a.archived_at IS NULL
		  AND a.counterparty_email IS NULL
		  AND a.captured_by LIKE 'connector:%'
		  AND ` + relstrength.MeetingInTouchSQL("a", asOf)
}

// subjectAgreedMeetingSQL is shared by appointment authorization and privacy
// notice settlement. A relink or a meeting typed by a member cannot claim the
// contact accepted it. Each caller applies its own past/future time window.
func subjectAgreedMeetingSQL(activity, party string) string {
	return activity + `.kind = 'meeting' AND ` + activity + `.archived_at IS NULL AND ` + activity + `.counterparty_email IS NULL AND ` + activity + `.captured_by LIKE 'connector:%' AND ` + party + `.relinked_at IS NULL AND (` + party + `.response = 'accepted' OR ` + party + `.role = 'organizer')`
}

// agreedAppointment reports whether the subject accepted or organised a
// calendar meeting still to come that nobody called off. A message about moving
// it continues something they agreed to. A named meeting must be that meeting;
// with none named, any such meeting answers. A hand-typed meeting, and a
// participant a relink moved onto them, show nothing they agreed to.
func agreedAppointment(ctx context.Context, tx pgx.Tx, contactID string, named *ids.UUID, asOf time.Time, entity ids.UUID) (bool, error) {
	args := []any{contactID, asOf, entity, named}
	visible, err := activityEvidenceSQL(ctx, "$3", &args)
	if err != nil {
		return false, err
	}
	var found bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM activity a
		  JOIN activity_participant p ON p.activity_id = a.id AND p.contact_id = $1::uuid
		  WHERE `+subjectAgreedMeetingSQL("a", "p")+`
		    AND `+relstrength.MeetingAheadSQL("a", "$2")+`
		    AND ($4::uuid IS NULL OR a.id = $4::uuid)
		    AND `+visible+`)`, args...).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("read the agreed appointment: %w", err)
	}
	return found, nil
}

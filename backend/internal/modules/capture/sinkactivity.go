// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Landing ONE activity row: the upsert on the natural key, the links, the
// participants, and the audit and event that go with a row that is new.
//
// Only the timeline row itself. Orchestrating a whole record — the raw
// original, the gates that can drop a message, the counterparty ladder, the
// post-commit work — is sink.go.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// captureActivity lands one activity: upsert on the natural key, links,
// audit and event only when the row is new — a replay writes nothing.
func (s *Sink) captureActivity(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields) (datasource.EntityRef, bool, counterpartyDecision, error) {
	// One clock read for the whole capture. A provider payload carrying no
	// timestamp falls back to now(), and THREE things downstream ask for that
	// answer — the activity row, its audit image, and the reply fact — so asking
	// separately files one message under three different times, and the reply
	// event then claims to describe an activity it disagrees with. fields is a
	// value copy, so settling it here settles it for every one of them.
	invited, found, err := s.invitationAlreadyFiled(ctx, tx, rec, fields)
	if err != nil {
		return invited, false, counterpartyDecision{}, err
	}
	if found {
		// The booking owns the meeting's title and start. The host's calendar
		// settles its guests, and the Docs Google attaches after the call reach it.
		meeting, held, err := lockedMeetingForSeat(ctx, tx, ids.From[ids.ActivityKind](invited.ID))
		if err == nil && held {
			if err = s.settleBookedRoster(ctx, tx, meeting, rec); err == nil {
				err = s.recordMeetingDocuments(ctx, tx, meeting, rec, true)
			}
		}
		return invited, false, counterpartyDecision{}, err
	}
	if fields, err = settledFields(ctx, tx, rec, fields); err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	// Whose credential carried this record, asked once for its two readers: the
	// birth decision and this seat's import row.
	memberBound, err := memberBoundCredentialTx(ctx, tx, fields.ChannelProvider)
	if err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	// A transport the installation shares can still carry one member's own
	// account, which makes the message that member's correspondence.
	memberBound = memberBound || fields.memberOwned
	// ONE decision per capture, taken before the row exists and carried to both
	// the insert and this seat's import row. Asking twice would not merely cost
	// two reads: the marker step RE-OPENS a settled thread verdict as it
	// decides, and running that write a second time is a second claim on a row
	// the first pass already moved.
	birth, err := decideBirthTx(ctx, tx, rec, fields, memberBound)
	if err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	// The identity the OTHER door may have filed this message under. Asked
	// before the insert, because a row already holding it is the row this
	// capture is about — and asked after decideBirthTx, so a take-over below
	// carries the same birth decision an ordinary capture would.
	//
	// The natural key still gets the first word inside upsertActivity: its own
	// ON CONFLICT is the more specific answer, and a replay of this
	// connector's own delivery must stay a replay rather than becoming a
	// cross-door resolution.
	known, alreadyFiled, err := s.activityFiledElsewhere(ctx, tx, rec, fields)
	if err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	if known, err = s.foldOwnDuplicate(ctx, tx, known, alreadyFiled, rec); err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	// The row the other door filed IS the row this capture is about, so the
	// insert is never attempted. Skipping it rather than inserting and
	// discarding matters: upsertActivity's ON CONFLICT only covers this
	// connector's own natural key, so a speculative insert under a DIFFERENT
	// key would succeed and leave the duplicate this whole path exists to
	// prevent.
	id, created := known, false
	if !alreadyFiled {
		if err := s.checkTaskAssignee(ctx, tx, rec, fields); err != nil {
			return datasource.EntityRef{}, false, counterpartyDecision{}, err
		}
		id, created, err = s.upsertActivity(ctx, tx, rec, fields, birth)
		if err != nil {
			return s.upsertRefused(ctx, tx, id, err, rec, fields, birth, memberBound)
		}
	}
	ref := datasource.EntityRef{Type: datasource.EntityActivity, ID: id.UUID}
	if !created {
		return s.captureExistingActivity(ctx, tx, id, rec, fields, birth, joinedCapture{memberBound: memberBound, alreadyFiled: alreadyFiled})
	}
	// Everything a NEW row still needs: its links, its files, its contacts, its
	// audit and event, and the ladder's decision about who it is with. Split out
	// so this function reads as the three answers a capture can have — the row
	// was already here, the row is new, or the capture failed.
	// Filed under the cross-door identity before the row is finished, so an
	// importer arriving later resolves onto it instead of landing a twin.
	if err := s.claimRecordIdentity(ctx, tx, id, rec); err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	decision, err := s.finishNewActivity(ctx, tx, id, rec, fields, birth, memberBound)
	if err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	// Asked only for a row this capture inserted, under the insert lock, so a
	// replay or a message another door filed never reaches the hook.
	if s.birthChatHold(ctx, tx, id, rec, fields, birth) && holdBornChatTx(ctx, tx, id) {
		// A held message creates no contact and files no label, as for the later hook.
		decision.linkOnly, decision.held = true, true
	}
	if err := s.foldReplacedSeries(ctx, tx, id, rec); err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	return ref, true, decision, nil
}

// finishNewActivity completes an activity row this capture just minted. It runs
// only for a genuinely new row: a replay writes none of it, which is what makes
// an at-least-once sync loop cost no duplicate audit entries.
func (s *Sink) finishNewActivity(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision,
	memberBound bool,
) (counterpartyDecision, error) {
	if err := s.linkActivity(ctx, tx, id, rec.Links); err != nil {
		return counterpartyDecision{}, err
	}
	// The files, after the links: the account roll-up a captured file carries is
	// read from the activity's own company link, which does not exist until
	// the line above has run.
	//
	// Named here, once the message is known to be new. The bytes were stored
	// before the transaction when the short read found them kept
	// (sinkprestage.go), and are stored here otherwise. Dropped internal mail,
	// a replay and a private message keep no bytes: the short read asks the
	// same gates. What a committed capture names nowhere is deleted after it.
	rec, err := s.keepPartsAndOriginal(ctx, tx, id, rec, fields)
	if err != nil {
		return counterpartyDecision{}, err
	}
	if err := s.logPartDrops(ctx, tx, rec); err != nil {
		return counterpartyDecision{}, err
	}
	// Who was in it (ACT-DDL-3). Stamped here, beside the links, because the
	// connector principal bound to THIS context is the only place the mailbox
	// owner is known — every consumer downstream sees an activity whose
	// captured_by reads `connector:gmail` and cannot recover the human behind
	// it. The participant rows are the record of that fact.
	if err := stampMessageEnds(ctx, tx, id, actorUserID(ctx), fields, rec); err != nil {
		return counterpartyDecision{}, err
	}
	// Everyone else who was in it — the CCs, the meeting's organizer and
	// attendees. Separate from the two ends above because these are resolved
	// against our own contacts here rather than promoted later.
	// The party list is OURS to trust only when the PROVIDER stated it — our own
	// mailbox owner attested as the sender, or a calendar enumerating its
	// attendees. On anything inbound it is the sender's text.
	if err := stampBirthParties(ctx, tx, id, rec, fields); err != nil {
		return counterpartyDecision{}, err
	}
	// And the names those rows just recorded, for an attendee who is ALREADY a
	// contact. A calendar invitation names every attendee in full, and that is
	// the only full name a contact minted from a bare address ever gets: the
	// ladder that names contacts never runs for a meeting, because attendance is
	// a list and the mapper leaves the counterparty unset. The other ordering —
	// an attendee who becomes a contact later — belongs to the cohort repair.
	if !internalMailAdmitted(ctx) && s.nameParticipants != nil && namesSomebody(rec.Participants) {
		if err := s.nameParticipants(ctx, tx, id); err != nil {
			return counterpartyDecision{}, err
		}
	}
	if err := s.recordInternalMailTx(ctx, tx, id); err != nil {
		return counterpartyDecision{}, err
	}
	// Capture-audit minimization (ADR-0072/A118): the after-image is
	// metadata-only, never the subject/body (capturedActivityAuditImage).
	auditID, err := storekit.Audit(ctx, tx, "create", "activity", id.UUID, nil, capturedActivityAuditImage(rec, fields))
	if err != nil {
		return counterpartyDecision{}, err
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, activityCaptureEventPayload(ctx, fields.Kind, fields.ChannelProvider, rec.NaturalKey.SourceSystem)); err != nil {
		return counterpartyDecision{}, err
	}
	if internalMailAdmitted(ctx) {
		return counterpartyDecision{}, s.finishInternalMail(ctx, tx, id, rec, fields, birth, memberBound)
	}
	if err := s.emitReply(ctx, tx, auditID, id, rec, fields); err != nil {
		return counterpartyDecision{}, err
	}
	// The tiered creation gate decides and records in THIS transaction, so a
	// SUCCESSFUL gate leaves no window between an activity landing and its
	// disposition being known. A gate FAULT is contained by the savepoint inside
	// decideCounterpartyGuarded: it costs the derivation only, the message still
	// commits, and the link-less activity plus its capture_ensure_fault
	// breadcrumb are what the reconcile pass looks for. Failing the whole capture
	// would throw away a message we had already successfully read.
	decision, err := s.decideCounterpartyGuarded(ctx, tx, rec, id.UUID)
	if err != nil {
		return counterpartyDecision{}, err
	}
	decision = withNotesMailHold(rec, decision)
	// A meeting names no counterparty, so the gate above created nothing and
	// nothing has filed this row anywhere. The contacts who were in it are already
	// resolved on the participant rows, so the links come from there — BEFORE
	// the audience limiter, which decides what a link-less record is born as.
	derivedLinks := 0
	// Mail private to this seat goes on no lead, as it creates no contact.
	private, _, err := capturedMessageIsPrivateTx(ctx, tx, rec, fields)
	if err != nil {
		return counterpartyDecision{}, err
	}
	if fields.Kind == meetingKind {
		derivedLinks, err = s.linkResolvedMeetingParticipants(ctx, tx, id, len(rec.Links), private)
		if err != nil {
			return counterpartyDecision{}, err
		}
		if err := s.recordMeetingDocuments(ctx, tx, id, rec, false); err != nil {
			return counterpartyDecision{}, err
		}
	}
	// And a MESSAGE under the contacts who were on it beyond its counterparty —
	// the cc'd contact the ladder never judged, whose own inbound mail is what
	// makes writing back to them lawful (sinkmaillinks.go).
	//
	// A SUPPRESSED sender is filed under nobody: that judgement was about the
	// message, and a newsletter naming a contact is not correspondence with them.
	//
	// It answers no count, and derivedLinks is deliberately not grown by it. The
	// limiter below only ever NARROWS — its single write sets participants — so a
	// count here could not widen a message a hold was placed on. What it WOULD do
	// is skip that narrowing for a message filed under nobody but the contacts
	// copied on it, leaving mail workspace-readable that the limiter exists to
	// hold. The meeting arm feeds the count because an attendee link means a
	// record stands behind the meeting; a cc'd contact is not that claim.
	if fields.Kind != meetingKind && !decision.notesMail {
		if err := s.fileMailUnderParticipants(ctx, tx, id, len(rec.Links), decision, private); err != nil {
			return counterpartyDecision{}, err
		}
	}
	if err := limitLinkLessAudience(ctx, tx, id, rec, fields.Kind, decision, derivedLinks); err != nil {
		return counterpartyDecision{}, err
	}
	if err := s.landNotesMail(ctx, tx, rec, fields, decision); err != nil {
		return counterpartyDecision{}, err
	}
	// This mailbox's own record of having imported the message, and the
	// recompute over it. After limitLinkLessAudience, because that decides the
	// audience a link-less message is BORN with and the recompute must derive
	// from the state the capture actually settled on rather than from the one it
	// held mid-transaction.
	if err := s.recordThisImport(ctx, tx, id, rec, fields, birth, memberBound); err != nil {
		return counterpartyDecision{}, err
	}
	if err := s.joinThread(ctx, tx, id, rec, true); err != nil {
		return counterpartyDecision{}, err
	}
	// The trace runs LAST, so it can carry the reason the ladder just settled on:
	// a message from a sender a previous verdict judged noise commits exactly
	// like any other and is then archived by the hide sweep, and a trace saying
	// only "captured" would answer "why did this not appear" with "it did".
	if err := s.traceActivity(ctx, tx, rec, id.UUID, decision); err != nil {
		return counterpartyDecision{}, err
	}
	return decision, nil
}

// finishInternalMail is what an admitted internal operational mail still owes:
// this seat's import and its thread. It names no counterparty and is filed nowhere.
func (s *Sink) finishInternalMail(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision, memberBound bool,
) error {
	if err := s.recordThisImport(ctx, tx, id, rec, fields, birth, memberBound); err != nil {
		return err
	}
	return s.joinThread(ctx, tx, id, rec, true)
}

// activityCaptureEventPayload builds the activity.captured event for the
// capture ingestion path. Website-note metadata belongs to the direct-log writer.
func activityCaptureEventPayload(ctx context.Context, kind, channelProvider, sourceSystem string) eventsapi.PublicEventActivityCaptured {
	p := eventsapi.PublicEventActivityCaptured{Kind: kind, SourceSystem: &sourceSystem}
	p.Imported, p.ImportRunId = storekit.ImportMark(ctx)
	// Present only for a message, matching the envelope's own rule. This is the
	// path that carries every inbound channel message, so a consumer that could
	// once read the transport off the kind reads it here instead (ADR-0107/A158).
	if channelProvider != "" {
		p.ChannelProvider = &channelProvider
	}
	return p
}

func (s *Sink) upsertActivity(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord,
	fields ActivityFields, birth birthDecision,
) (ids.ActivityID, bool, error) {
	if err := auth.Require(ctx, capturedActivityObject, principal.ActionCreate); err != nil {
		return ids.ActivityID{}, false, err
	}
	if err := lockActivityInsertTx(ctx, tx, rec); err != nil {
		return ids.ActivityID{}, false, err
	}
	var id ids.ActivityID
	now := s.clock()
	askDue := !fields.DueAt.IsZero() && !values.DueInWindow(fields.DueAt, now)
	if askDue && s.dueAsker == nil {
		return ids.ActivityID{}, false, fmt.Errorf("this task has a due date far outside the allowed window, and nobody is set up to ask about it: %w", apperrors.ErrInvalidArgument)
	}
	entity, err := chatEntityTx(ctx, tx, fields.through)
	if err != nil {
		return ids.ActivityID{}, false, err
	}
	fields.legalEntity = entity
	query, args := capturedActivityInsert(ctx, rec, fields, birth, now)
	err = tx.QueryRow(ctx, query, args...).Scan(&id)
	if err == nil {
		if askDue && !fields.AssigneeID.IsZero() {
			err := s.dueAsker.AskDueTx(ctx, tx, DueQuestion{TaskID: id, OwnerID: fields.AssigneeID, Summary: fields.Subject, Due: fields.DueAt})
			if err != nil {
				return ids.ActivityID{}, false, err
			}
		}
		// Field-level provenance (B-E02.12) for the content fields this
		// capture set — same source/author the row itself carries.
		var stamps []storekit.FieldStamp
		for _, f := range []struct{ field, value string }{
			{"subject", fields.Subject}, {"body", fields.Body}, {"direction", fields.Direction},
		} {
			if f.value != "" {
				stamps = append(stamps, storekit.FieldStamp{Field: f.field})
			}
		}
		if err := storekit.StampFields(ctx, tx, "activity", id.UUID, captureSource(rec), rec.CapturedBy, stamps); err != nil {
			return ids.ActivityID{}, false, err
		}
		if err := recordChatEchoTx(ctx, tx, fields); err != nil {
			return ids.ActivityID{}, false, err
		}
		if err := recordChatDownloadsTx(ctx, tx, fields, id.UUID); err != nil {
			return ids.ActivityID{}, false, err
		}
		if rec.Counterparty.SentByOwner() && !internalMailAdmitted(ctx) {
			if err := repairStrangerFactsTx(ctx, tx, rec.Counterparty.Email); err != nil {
				return ids.ActivityID{}, false, err
			}
		}
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ids.ActivityID{}, false, fmt.Errorf("capture: activity upsert: %w", err)
	}
	// Replay: the natural key already landed — return the incumbent. Returning
	// a record is a read, so the row scope binds on this path too; an activity
	// scopes through its links, which can move after the first capture.
	err = tx.QueryRow(ctx,
		`SELECT id FROM activity WHERE source_system = $1 AND source_id = $2`,
		rec.NaturalKey.SourceSystem, rec.NaturalKey.SourceID).Scan(&id)
	if err != nil {
		return ids.ActivityID{}, false, fmt.Errorf("capture: activity replay lookup: %w", err)
	}
	err = s.shownAfterRuleLift(ctx, tx, id, fields, rec)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			// The id rides WITH the refusal: the caller's next question is
			// whether this seat can prove anything about that row, and asking
			// it needs the row the conflict resolved to. Nothing about the row
			// is returned — the id names it, the refusal still names neither.
			return id, false, skipInvisibleIncumbent(rec, "activity")
		}
		return ids.ActivityID{}, false, err
	}
	return id, false, nil
}

func capturedActivityInsert(ctx context.Context, rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision, now time.Time) (string, []any) {
	occurredAt := fields.OccurredAt
	audience, audienceReason := birth.bornAudience()
	// The label reads the opening: an envelope block is English in any language.
	args := []any{
		fields.Kind, optional.NonEmpty(fields.ChannelProvider), optional.NonEmpty(fields.Subject), optional.NonEmpty(fields.Body), occurredAt, optional.NonEmpty(fields.Direction),
		rec.NaturalKey.SourceSystem, rec.NaturalKey.SourceID, captureSource(rec), capturedByFor(ctx, rec), optional.NonEmpty(rec.ThreadKey), optional.NonEmpty(correspondence.Fold(rec.Counterparty.Email)),
		rec.Counterparty.SentByOwner(), rec.Counterparty.ListUnsubscribe, audience, optional.NonEmpty(audienceReason), fields.HasCalendarPart, meetingHostUserID(ctx, fields.Kind), optional.NonEmpty(string(textlang.OfMessage(fields.Body, fields.Subject))), nullableID(rec.StoredOriginal), fields.DurationSeconds, nullableID(fields.SentByColleague), optional.NonEmpty(fields.CalendarMethod),
		fields.judged.foreignLink, fields.judged.senderWasStranger, inboundSenderAuthenticated(rec, fields), string(fields.BodyCompleteness.stored()), senderIsMachine(rec, fields),
		fields.occurredPrecision(),
		nullableID(fields.InvitationFromSeat),
		optional.NonEmpty(fields.AgendaFingerprint),
		nullableID(fields.AssigneeID), nullableTime(storedDue(fields.DueAt, now)),
		optional.NonEmpty(fields.CalendarUID),
		fields.CalendarEvent,
		fields.forwardedFrom != nil,
		mailquote.OwnEnd(fields.Kind, fields.Subject, optional.NonEmpty(fields.Body)),
		closesThread(fields),
		nullableTime(fields.sourceRevision), fields.sourceRevisionSeq, nullableID(fields.businessChatLink), fields.businessChatCustomerKeys,
		nullableID(fields.legalEntity), fields.Kind == kindEmail && fields.forwardedFrom == nil, optional.NonEmpty(fields.SourceActivityID),
	}
	query := `INSERT INTO activity(kind,channel_provider,subject,body,occurred_at,direction,source_system,source_id,source,captured_by,thread_key,counterparty_email,counterparty_outbound_attested,bulk_mail_attested,audience,audience_reason,has_calendar_part,host_user_id,language,raw_capture_id,duration_seconds,sent_by_colleague,calendar_method,foreign_link,sender_was_stranger,inbound_sender_authenticated,body_completeness,sender_is_machine,occurred_precision,invitation_sender,agenda_fingerprint,assignee_id,due_at,calendar_uid,calendar_event,forwarded_to_self,body_own_end,closes_thread,source_revision,source_revision_seq,business_chat_link_id,business_chat_customer_keys,legal_entity_id,original_mail_context,source_activity_id)
 VALUES (` + storekit.Placeholders(args) + `) ON CONFLICT(source_system,source_id) WHERE source_system IS NOT NULL AND source_id IS NOT NULL DO NOTHING RETURNING id`
	return query, args
}

// storedDue is the due date the row keeps: none for a day outside the shared
// window, which upsertActivity puts to the task's owner instead.
func storedDue(due, now time.Time) time.Time {
	if !due.IsZero() && !values.DueInWindow(due, now) {
		return time.Time{}
	}
	return due
}

// closesThread decides once, from a complete mail's own words, whether the
// mail only closes its thread. A partly decoded, calendar or forwarded mail stays undecided.
func closesThread(fields ActivityFields) *bool {
	if fields.BodyCompleteness.stored() != BodyComplete || fields.HasCalendarPart || fields.forwardedFrom != nil {
		return nil
	}
	return salutation.ClosesThread(fields.Kind, fields.Direction, fields.Subject, optional.NonEmpty(fields.Body))
}

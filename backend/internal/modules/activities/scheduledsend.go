// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/heldreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// scheduleCeiling bounds how far ahead a message may be scheduled. A year-out
// send is not a plan, it is a row nobody will remember writing, whose consent
// and recipients will have moved on long before it fires.
const scheduleCeiling = 90 * 24 * time.Hour

// payloadVersionCurrent is the frozen-payload schema this build writes. Rows
// outlive the code that wrote them, so a reader checks this rather than
// assuming the struct it compiled against is the one on disk.
const payloadVersionCurrent = 2

// The scheduling fields, named once. They are a wire contract, an audit key and
// a refusal's field name at the same time, so a typo in any one spelling would
// answer the caller about a field they did not send.
// Exported because compose names the same two fields — the agent door's
// refusals and the replay discriminator — and a second spelling of a wire field
// is a second thing to get wrong.
const (
	FieldScheduledAt = "scheduled_at"
	FieldScheduledTZ = "scheduled_tz"
)

// fieldScheduledIntent is the audit key of the chosen local send time.
const fieldScheduledIntent = "scheduled_intent"

// ScheduleTimer wakes a scheduled send when it comes due. It is the seam
// between the decision to defer, which this module owns, and the job runner,
// which it must not reach into directly.
//
// ScheduleTx runs in the caller's transaction for the same reason DeliveryStager
// does: the row and its timer are one fact. A timer without a row fires at
// nothing; a row without a timer waits forever.
type ScheduleTimer interface {
	ScheduleTx(ctx context.Context, tx pgx.Tx, id ids.UUID, due time.Time) error
}

// ReviewCloser closes the review a settled message leaves behind.
//
// A refusal freezes the message and opens a review for it. That review is over
// the moment the message's fate is decided, and this module settles it two
// ways: the message is CANCELLED, or it is RESUMED and the engine now allows it
// so it goes out. Both left a live review showing a decider work about a
// message that is settled, and somebody could then record an override for a
// send that cannot happen — or, in the resumed case, for one that already has.
//
// RESCHEDULING IS NOT ONE OF THEM, deliberately. A moved message is still going
// out and its decision is still outstanding, and the fire path that carries it
// opens no review of its own — so closing here would leave a message refused at
// its new moment held with nothing routable in front of anybody. See
// RescheduleInTx.
//
// ONE METHOD TAKING THE OUTCOME rather than one method per outcome. What
// differs between them is a sentence and a terminal state; what is identical is
// the pair of obligations — end the review, retract the card it was handed to.
// Splitting them gives a fresh chance to forget the second, which is the half
// that was missing from the only closer that existed before.
//
// Injected because consent is a sibling module and this one may not reach into
// it. Nil is a composition with no review surface, and a settling message then
// does what it always did: the review it leaves behind is the state this seam
// exists to end, not a reason to refuse the cancel.
//
// In the CALLER's transaction, so the message settling and the review closing
// are one fact.
type ReviewCloser interface {
	CloseReviewForIntentTx(
		ctx context.Context, tx pgx.Tx, intentID ids.UUID, outcome ReviewOutcome) error
}

// ReviewOutcome names what settled the message, in this module's own words.
//
// A STRING VOCABULARY rather than consent's own closure type, because that type
// lives in a sibling module this one may not import. Consent maps each of these
// onto the state and the sentence the row should carry; activities says only
// what happened to the message, which is the fact it owns.
type ReviewOutcome string

const (
	// ReviewOutcomeCancelled is a message nobody will send.
	ReviewOutcomeCancelled ReviewOutcome = "cancelled"
	// ReviewOutcomeSent is a held message resumed and allowed by the engine.
	// It consumes no instruction, so the directed path's closer never ran.
	ReviewOutcomeSent ReviewOutcome = "sent"
	// ReviewOutcomeMoved is a message moved to a new moment. It closes only a
	// review nobody has decided yet.
	ReviewOutcomeMoved ReviewOutcome = "moved"
)

// HeldNotifier puts a stopped message in front of the human who scheduled it.
//
// A message the system refused to send is a decision waiting for a rep, and a
// decision they have to go looking for is one they make late or not at all. This
// is the seam to the approval inbox — the surface this product already uses for
// "something needs you" (ADR-0104 §5, DRAFT-AC-N-11a).
//
// Both halves run in the caller's transaction, for the reason DeliveryStager
// does: a hold and the item a rep acts on are one fact, and so are a rep's
// answer and the item disappearing.
//
// Nil is a surface with no inbox wired. A hold still happens — refusing to stop
// a message because nobody can be told would send mail a gate refused, which is
// far worse than a quiet stop.
type HeldNotifier interface {
	NotifyHeldInTx(ctx context.Context, tx pgx.Tx, in HeldNotice) error
	// ResolveHeldInTx clears the item once the message is answered, saying how.
	// An item outliving the answer asks the same question twice.
	ResolveHeldInTx(ctx context.Context, tx pgx.Tx, scheduledSendID ids.UUID, how HeldResolution) error
}

// HeldNotice is one stopped message as the rep needs to see it: whose it is,
// what it said, and which gate refused.
type HeldNotice struct {
	ScheduledSendID ids.UUID
	ScheduledBy     ids.UUID
	Reason          string
	Subject         string
	ScheduledAt     time.Time
}

// SendSchedule retains a chosen local time. Without Intent, At and TZ carry
// a legacy instant whose original local choice cannot be recovered.
type SendSchedule struct {
	At     time.Time
	TZ     string
	Intent *values.IntentTime
}

// scheduledPayload is the frozen message, versioned because these rows outlive
// the code that wrote them. Explicit JSON tags, never the internal struct's
// field names: a rename in a later refactor must not change what a pending
// message says.
//
// Attachments are IDS, not bytes. The fire path re-resolves them so a document
// archived or superseded between scheduling and sending is caught by the same
// gate an immediate send passes through.
// ScheduledSend is one message waiting for its moment.
type ScheduledSend struct {
	frozen         scheduledPayload
	PayloadVersion int
	PrincipalKind  string
	// BornHeld is a held refusal nobody has since given a send time.
	BornHeld        bool
	additionalLinks []byte
	ID              ids.UUID
	Status          string
	ScheduledAt     time.Time
	ScheduledWall   *time.Time
	ScheduledTZ     string
	OriginKind      string
	Anchor          ids.ActivityID
	Subject         string
	Recipients      []string
	// recipientContacts are the readable contacts by the address the payload
	// spells, Cc and Bcc included. Only a To address may be named on the wire.
	recipientContacts map[string]recipientContact
	Cc                []string
	Bcc               []string
	Body              string
	ScheduledBy       ids.UUID
	ActivityID        ids.UUID
	HeldReason        string
	// The delivery's state once the message fired: pending, sent or parked,
	// why it parked, and when the provider confirmed it. Empty before the fire.
	DeliveryStatus  string
	DeliveryOutcome string
	SentAt          *time.Time
	// How far the delivery got. It holds the attempts started, the ladder's
	// length, whether an attempt began the handover to the provider, and the
	// sentence the latest failed attempt recorded. DeliveryHasState is false
	// before the fire.
	DeliveryHasState        bool
	DeliveryAttempts        int
	DeliveryMaxAttempts     int
	DeliveryHandoverStarted bool
	DeliveryLastFault       string
	// DeliveryID is the delivery the fire staged, zero before the fire.
	// CanSendAgain says the caller may send it again (mailresend.Parked).
	DeliveryID ids.UUID
	// CurrentDeliveryID is the delivery the message stands on now: the repeat
	// "Send again" made, or DeliveryID when there is none.
	CurrentDeliveryID ids.UUID
	CanSendAgain      bool
	// ReviewID is the live review over this message's refusal, or zero, and
	// ReviewActions what the caller may do about it.
	ReviewID      ids.UUID
	ReviewActions []string
	// Links are the records an account-started message files itself under,
	// frozen at composition. Empty on a reply, whose records come from its
	// anchor; the ones a reply adds beyond those travel in also_links and are
	// the fire's concern, not this read's.
	Links []ActivityLinkInput
	// What the sender said about the message — the claimed category, the
	// marketing purpose, the legacy purpose key, the evidence — frozen with it
	// so a surface previewing the row asks the engine the SAME question the
	// fire will. These are every input the frozen payload holds that the
	// preview door accepts; a preview asked with fewer answers about a
	// different message and disagrees with the send.
	Context          commsauthz.Category
	MarketingPurpose string
	ConsentPurpose   string
	Evidence         commsauthz.Evidence
	Version          int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Scheduled-send states.
//
// 'released' is deliberately not 'sent' AT THAT MOMENT: the fire transaction has
// handed the message to the delivery machinery and the provider has not been
// called, so the delivery can still park or fail. It is a step, not an ending —
// when the provider confirms receipt the row reads 'sent' like any other message
// this system sent (ADR-0104 §5).
//
// 'sent' is never WRITTEN here. It is derived at read from the delivery's own
// status (scheduledSendColumns), because comms owns the receipt and a second
// writer would be a second place for the two to disagree about one message.
const (
	ScheduledStatusScheduled = "scheduled"
	ScheduledStatusReleased  = "released"
	ScheduledStatusSent      = "sent"
	ScheduledStatusCancelled = "cancelled"
	ScheduledStatusHeld      = "held"
)

// Hold reasons. Each names what a human has to decide about, because "held" on
// its own tells a rep nothing they can act on.
const (
	HeldConsentWithdrawn = heldreason.ConsentWithdrawn
	HeldSenderInactive   = "sender_inactive"
	// HeldPassportRevoked is its own reason rather than sender_inactive: the
	// human is fine, and telling them their account is inactive would send them
	// to the wrong place. What stopped the message is the agent credential it
	// was scheduled under.
	HeldPassportRevoked = "passport_revoked"
	HeldMissedWindow    = "missed_window"
	HeldTimerExhausted  = "timer_exhausted"
	HeldSendRefused     = heldreason.SendRefused
	HeldFollowupSettled = "followup_settled"
	HeldMeetingCanceled = "meeting_canceled"
)

// InvalidScheduleError refuses a due moment the server will not accept. It maps
// to 422 on every surface: a rep who picked a bad moment can pick another one.
type InvalidScheduleError struct {
	Field  string
	Reason string
}

func (e *InvalidScheduleError) Error() string {
	return fmt.Sprintf("%s %s", e.Field, e.Reason)
}

// FieldFault names the field the caller has to correct.
func (e *InvalidScheduleError) FieldFault() (field, code, message string) {
	return e.Field, "invalid_schedule", e.Error()
}

// SendOutcome is what a send returned: an activity when it went now, a
// scheduled record when it will go later. Exactly one is populated.
type SendOutcome struct {
	Activity  *commonapi.Activity
	Scheduled *ScheduledSend
}

// SendOrSchedule is the ONE branch between sending now and sending later.
//
// Every door — the reply handler, the account-started handler, and both MCP
// tools — calls this rather than choosing for itself, so "send later" cannot
// exist on one transport and not another, and neither can a gate that only the
// immediate path runs.
//
// A nil schedule, or one already due, sends immediately through the unchanged
// path. Anything else prepares the message exactly as an immediate send would —
// so a bad recipient, a withheld consent or an unreadable attachment refuses at
// the keyboard, where the rep can still fix it — and then freezes it.
func (s *Store) SendOrSchedule(
	ctx context.Context,
	origin SendOrigin,
	in SendEmailInput,
	sched *SendSchedule,
	gate ConsentGate,
	stager DeliveryStager,
	timer ScheduleTimer,
) (SendOutcome, error) {
	if sched != nil {
		normalized, err := normalizeSchedule(*sched)
		if err != nil {
			return SendOutcome{}, err
		}
		sched = &normalized
	}
	if sched == nil || !sched.At.After(s.now()) {
		sent, err := s.SendEmail(ctx, origin, in, gate, stager)
		if err != nil {
			return SendOutcome{}, err
		}
		return SendOutcome{Activity: &sent}, nil
	}
	scheduled, err := s.scheduleSend(ctx, origin, in, *sched, gate, stager, timer)
	if err != nil {
		return SendOutcome{}, err
	}
	return SendOutcome{Scheduled: &scheduled}, nil
}

// scheduleSend freezes a validated message for later.
//
// It runs the same preparation an immediate send runs and drops the rendering.
// So the rep learns now, not tomorrow, that a recipient is unreachable. The row
// stores the human's input and the sending legal entity. The sign-off, the
// footer and the attachments are re-derived at fire, for that entity.
func (s *Store) scheduleSend(
	ctx context.Context,
	origin SendOrigin,
	in SendEmailInput,
	sched SendSchedule,
	gate ConsentGate,
	stager DeliveryStager,
	timer ScheduleTimer,
) (ScheduledSend, error) {
	if timer == nil {
		return ScheduledSend{}, errNoScheduleTimer
	}
	normalized, err := normalizeSchedule(sched)
	if err != nil {
		return ScheduledSend{}, err
	}
	sched = normalized
	if err := validateSchedule(sched, s.now()); err != nil {
		return ScheduledSend{}, err
	}
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return ScheduledSend{}, err
	}
	if actor.UserID == (ids.UUID{}) {
		return ScheduledSend{}, errNoSchedulingUser
	}
	// Prepared and asked as the fire will be. A refusal is never held, so the
	// sender keeps the message in the composer and nothing is accepted.
	var prepared PreparedSend
	if err := s.checkAs(ctx, schedulerOfActor(actor), stager, func(ctx context.Context, quiet *Store) (PreparedSend, error) {
		var err error
		prepared, err = quiet.PrepareSend(ctx, origin, in, gate, stager)
		return prepared, err
	}, origin); err != nil {
		return ScheduledSend{}, s.answerRefusal(ctx, origin, in, stager, err, false)
	}
	in.SendingEntity = prepared.in.SendingEntity

	row := freshScheduledRow(origin, in, sched, actor.UserID)
	payload, err := json.Marshal(row.frozen)
	if err != nil {
		return ScheduledSend{}, fmt.Errorf("scheduled send: freezing the message: %w", err)
	}
	originLinks, err := marshalOriginLinks(origin)
	if err != nil {
		return ScheduledSend{}, err
	}
	alsoLinks, err := marshalAlsoLinks(origin)
	if err != nil {
		return ScheduledSend{}, err
	}

	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := s.fileTypedRecipientsTx(ctx, tx, origin, in.Recipients); err != nil {
			return err
		}
		prov := provenanceOf(actor)
		// The row's stamps come back from the insert, so the answer to a
		// scheduling carries the times a later read of the same row shows.
		if err := tx.QueryRow(ctx, `
 INSERT INTO scheduled_send
  (id,status,scheduled_at,scheduled_tz,scheduled_wall,
   origin_kind,anchor_activity_id,origin_links,also_links,
   payload,payload_version,scheduled_by,principal_kind,
   agent_actor_id,agent_passport_id,agent_on_behalf_of)
 SELECT @id,@status,planned.instant,COALESCE(planned.timezone,@zone),planned.wall_time,
  @origin,@anchor,@origin_links::jsonb,@also_links::jsonb,
  @payload::jsonb,@payload_version,@seat,@principal,
  @agent_actor,@passport,@on_behalf
 FROM public.update_intent_time(NULL,NULL,NULL,@wall::text::timestamp,@zone,@at) AS planned
 RETURNING created_at,updated_at,scheduled_wall,scheduled_at`, pgx.NamedArgs{
			"id": row.ID, "status": row.Status, "at": row.ScheduledAt, argZone: row.ScheduledTZ, argWall: sched.wallClock(),
			"origin": row.OriginKind, "anchor": nullableAnchor(origin), "origin_links": originLinks, "also_links": alsoLinks,
			"payload": payload, "payload_version": payloadVersionCurrent, argSeat: row.ScheduledBy, "principal": principalKind(actor),
			"agent_actor": prov.ActorID, "passport": prov.PassportID, "on_behalf": prov.OnBehalfOf,
		}).Scan(&row.CreatedAt, &row.UpdatedAt, &row.ScheduledWall, &row.ScheduledAt); err != nil {
			return fmt.Errorf("scheduled send: recording the intention: %w", err)
		}
		return s.finishScheduleTx(ctx, tx, origin, in, row, timer)
	})
	if err != nil {
		return ScheduledSend{}, err
	}
	return row, nil
}

var (
	// errNoScheduleTimer refuses a deferred send on a surface wired without a
	// timer. Like errNoDeliveryStager this is a composition defect rather than
	// a client-correctable condition, so it carries no sentinel: it must
	// surface as the 500 it is rather than borrow a refusal that would tell
	// the caller something untrue about their request.
	errNoScheduleTimer = errors.New("activities: send path has no scheduling machinery wired")
	// errNoSchedulingUser refuses to defer a send nobody can be re-derived from.
	// Fire rebuilds its authority from this id (ADR-0104 §4); a row without one
	// could only fire under an authority it invented.
	errNoSchedulingUser = errors.New("activities: a scheduled send needs a user to fire under")
)

// finishScheduleTx writes what must commit with the new row: its audit entry,
// the discarded draft, the replaced message's cancellation and the timer.
func (s *Store) finishScheduleTx(ctx context.Context, tx pgx.Tx, origin SendOrigin, in SendEmailInput, row ScheduledSend, timer ScheduleTimer) error {
	if _, err := storekit.Audit(ctx, tx, "schedule", "scheduled_send", row.ID, nil, map[string]any{
		FieldScheduledAt:     row.ScheduledAt,
		FieldScheduledTZ:     row.ScheduledTZ,
		fieldScheduledIntent: row.IntentWire(),
		fieldSubject:         row.Subject,
	}); err != nil {
		return err
	}
	if err := discardComposedDraftTx(ctx, tx, in.MailDraftID, origin); err != nil {
		return err
	}
	if err := s.replaceScheduledTx(ctx, tx, in.Replaces); err != nil {
		return err
	}
	return timer.ScheduleTx(ctx, tx, row.ID, row.ScheduledAt)
}

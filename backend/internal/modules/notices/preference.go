// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

// How a seat wants to be reached, per CLASS rather than per kind.
//
// A reader who muted "an automation fired" has not muted "somebody is waiting
// on your approval", and a producer that spells one more kind must not arrive
// under a setting nobody was ever shown. ClassFor is the one place a produced
// kind becomes a class, so a kind nothing places is refused there rather than
// delivered as though a decision had been made about it.
//
// The choice is the SEAT's own, taken from the principal exactly as their
// notices are: holding the seat is the whole authority needed to decide how
// often the product may interrupt you, and no colleague decides it for them.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/noticekeys"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// Where a class of notice is delivered. The table's own CHECK holds the same
// four words, and a fifth one added here without the migration beside it is a
// write the database refuses.
const (
	DeliveryOff    = "off"
	DeliveryInApp  = "in_app"
	DeliveryEmail  = "email"
	DeliveryDigest = "digest"
)

var deliveryChoices = []string{DeliveryOff, DeliveryInApp, DeliveryEmail, DeliveryDigest}

// fieldDelivery names the transport in a refusal. Three refusals are about this
// one field and a caller matches on the name, so they spell it once.
const fieldDelivery = "delivery"

// The classes a seat decides about.
//
// ClassApprovalPending is spelled as KindApprovalPending, its first kind. A
// colleague's request to join a booking link rides it too: both hold someone
// up until the reader answers.
const (
	classAutomation = "automation"
	// ClassWebsiteLead holds accepted website submissions addressed to their final owner.
	ClassWebsiteLead = "website_lead"
	// KindWebsiteLead announces one accepted website submission.
	KindWebsiteLead = "website_lead"
	// ClassMeetingBooking holds what a guest did on a booking page: booked,
	// moved or canceled a meeting with the reader.
	ClassMeetingBooking = "meeting_booking"
	classLeadSLA        = "lead_sla"
	classCapture        = "capture"
	classCoach          = "coach"
	classSystem         = "system"
	// classProjectHealth holds the readings the health job writes. Muting
	// housekeeping is not asking to hear nothing when the product itself marks
	// a project of yours at risk.
	classProjectHealth = "project_health"

	// KindProjectHealthAI tells a project's owner the health job judged it.
	KindProjectHealthAI       = "project_health_ai"
	KindPrivacyReviewRequired = "privacy_review_required"
	// KindOptOutReceiptMissed tells the privacy operators a receipt a refusal
	// requires did not go out.
	KindOptOutReceiptMissed = noticekeys.OptOutReceiptMissedKind

	KindApprovalPending  = "approval_pending"
	ClassApprovalPending = KindApprovalPending

	// KindExtension is a notice an extension raised. It rides the system class,
	// which is delivered in the app and can be switched off. A unit's notice is
	// housekeeping a reader may mute. A class of its own would need a row on
	// every settings screen before any unit had earned one.
	KindExtension = "extension_notice"
)

// noticeClasses is the closed set a seat is offered, in the order a settings
// screen reads them: the lanes that carry the most first, the housekeeping
// last.
var noticeClasses = []string{
	classAutomation, classLeadSLA, ClassApprovalPending, ClassWebsiteLead, ClassMeetingBooking, classProjectHealth, classCapture, classCoach, classSystem,
}

// classByKind places every kind a system flow raises.
//
// The kinds are spelled by their producers — compose's noticesseam.go and
// vcardstagereview.go — and a module may not import compose, so this map is
// where the two meet. A kind missing from it is refused by ClassFor rather than
// delivered under whatever the fallback happened to be.
// KindMeetingInvitationAttention tells a host an invitation of theirs waits for them.
const KindMeetingInvitationAttention = "meeting_invitation_attention"

// KindMeetingTeamRequest tells a colleague a host named them on a booking link.
const KindMeetingTeamRequest = "meeting_team_request"

// The three changes a guest makes on a booking page, each told to the host and
// to every colleague the meeting holds time for.
const (
	KindBookingMade     = "booking_made"
	KindBookingMoved    = "booking_moved"
	KindBookingCanceled = "booking_canceled"
)

// KindDealValueNetBasis tells a deal's owner its value was re-stated without tax.
const KindDealValueNetBasis = "deal_value_net_basis"

// KindTaskTaken tells a record's owner that a colleague took an unassigned task filed under it.
const KindTaskTaken = "task_taken"

var classByKind = map[string]string{
	KindWebsiteLead:                ClassWebsiteLead,
	"data_task_failed":             classSystem,
	KindPrivacyReviewRequired:      classSystem,
	KindOptOutReceiptMissed:        classSystem,
	"automation":                   classAutomation,
	"lead_sla":                     classLeadSLA,
	"capture_backlog_stalled":      classCapture,
	"vcard_staging_failed":         classSystem,
	KindMeetingInvitationAttention: classSystem,
	KindApprovalPending:            ClassApprovalPending,
	KindMeetingTeamRequest:         ClassApprovalPending,
	KindBookingMade:                ClassMeetingBooking,
	KindBookingMoved:               ClassMeetingBooking,
	KindBookingCanceled:            ClassMeetingBooking,
	KindExtension:                  classSystem,
	KindDealValueNetBasis:          classSystem,
	KindTaskTaken:                  classSystem,
	KindTaskWork:                   classSystem,
	KindProjectHealthAI:            classProjectHealth,
	// The answer to a colleague's own request to be handed a record.
	"ownership_request_accepted":  classSystem,
	"ownership_request_declined":  classSystem,
	"ownership_request_expired":   classSystem,
	"ownership_request_withdrawn": classSystem,
	// The answer to a colleague's own request for edit access to a record.
	"edit_access_accepted":  classSystem,
	"edit_access_declined":  classSystem,
	"edit_access_expired":   classSystem,
	"edit_access_withdrawn": classSystem,
}

// ClassFor answers which class a notice kind is decided about under.
//
// The coaching kinds are read off the CONTRACT's own vocabulary rather than
// copied into the map above: NoticeKind is closed and coach-only by its own
// note — the kinds an automation raises are deliberately absent from it — so a
// kind the contract admits is a colleague's words, and a fifth one placed
// itself the day the contract grew it.
func ClassFor(kind string) (string, error) {
	class, placed := classOf(kind)
	if !placed {
		return "", fmt.Errorf("notices: no notification class for kind %q", kind)
	}
	return class, nil
}

// classOf is the placement itself, for the caller that asks whether a kind can
// be placed rather than requiring that it is. Refusing a write over an
// unplaceable kind and skipping one line of a digest over it are different
// answers, and only one of them is an error.
func classOf(kind string) (string, bool) {
	if class, placed := classByKind[kind]; placed {
		return class, true
	}
	if crmcontracts.NoticeKind(kind).Valid() {
		return classCoach, true
	}
	return "", false
}

// DefaultDelivery is what the installation decides for a seat that never chose.
//
// An approval holds a colleague up until the reader answers, and a guest's
// booking puts a meeting in the reader's diary, so both leave the product.
// Everything else waits on the screen they are already looking at.
func DefaultDelivery(class string) string {
	if class == ClassApprovalPending || class == ClassMeetingBooking {
		return DeliveryEmail
	}
	return DeliveryInApp
}

// Preference is one class's effective setting for one seat.
//
// Chosen tells a DECISION from a DEFAULT. A seat that never chose follows the
// installation and moves when that default moves; one that chose in_app stays
// there. Collapsing the two would silently re-decide for everybody on the day a
// default changed, which is the distinction the app_user delivery columns keep
// with pointers for the same reason.
type Preference struct {
	Class    string
	Delivery string
	Chosen   bool
}

// MyNotificationPreferences answers the CALLING contact's own settings — one
// entry per class, the effective delivery in each, and whether it was chosen.
// The seat is not a parameter: another contact's settings cannot be expressed.
func (s *Store) MyNotificationPreferences(ctx context.Context) ([]Preference, error) {
	human, err := actingSeat(ctx, "reading your notification settings")
	if err != nil {
		return nil, err
	}
	var chosen map[string]string
	if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var txErr error
		chosen, txErr = chosenBy(ctx, tx, human)
		return txErr
	}); err != nil {
		return nil, fmt.Errorf("notices: reading your notification settings: %w", err)
	}
	return effective(chosen), nil
}

// SaveNotificationPreference records how the caller wants one class delivered
// and answers their WHOLE set, so a screen rendering one row per class cannot
// take a stale copy of the others from its own memory.
func (s *Store) SaveNotificationPreference(ctx context.Context, class, delivery string) ([]Preference, error) {
	human, err := deliverySeat(ctx, "changing your notification settings")
	if err != nil {
		return nil, err
	}
	if err := checkPreference(class, delivery); err != nil {
		return nil, err
	}
	var chosen map[string]string
	if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		// FIRST, because everything below depends on one answer to "what has
		// this seat decided". READ COMMITTED gives each statement its own view,
		// so two tabs saving the same class both read "nothing decided here",
		// both pass the no-op skip, and the second's write lands with a
		// before-image naming a null the first had already filled — two ledger
		// entries and two announcements for one net change, and a ledger that
		// cannot say what the change was from. Two tabs saving DIFFERENT
		// classes race over the answer instead: each is handed the whole set as
		// it stood before the other committed.
		//
		// The write identity rather than SELECT … FOR UPDATE: a FIRST save has
		// no row to lock, and that is precisely the racing case.
		if err := storekit.LockWriteIdentity(ctx, tx, "notification_preference",
			preferenceIdentity(human)); err != nil {
			return err
		}
		var txErr error
		if chosen, txErr = chosenBy(ctx, tx, human); txErr != nil {
			return txErr
		}
		return savePreference(ctx, tx, human, class, delivery, chosen)
	}); err != nil {
		return nil, fmt.Errorf("notices: changing your notification settings: %w", err)
	}
	return effective(chosen), nil
}

// savePreference writes the one class and announces it, leaving chosen holding
// what the seat has decided after the write.
//
// Split from its caller because the transaction body is the whole write shape —
// row, ledger entry, announcement — and reading it beside the principal check
// and the merge made the reader hold three things at once.
func savePreference(ctx context.Context, tx pgx.Tx, human ids.UUID, class, delivery string, chosen map[string]string) error {
	before, decided := chosen[class]
	if decided && before == delivery {
		// Nothing moved. A settings page that saves on every render would
		// otherwise fill the ledger with a change nobody made — the ruling
		// identity's SaveMyDelivery makes about the same screen.
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO notification_preference (user_id, class, delivery)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, class)
		DO UPDATE SET delivery = EXCLUDED.delivery, updated_at = now()`,
		human, class, delivery); err != nil {
		return fmt.Errorf("recording the choice: %w", err)
	}
	var previous *string
	if decided {
		previous = &before
	}
	chosen[class] = delivery
	// The entity is the SEAT, the way their delivery settings are audited: the
	// preference row has no id of its own, and what changed is a fact about the
	// contact. The images carry the value, because the ledger is what an operator
	// reads to put back what somebody had — the class alone could not.
	auditID, err := storekit.Audit(ctx, tx, "update", "user", human,
		preferenceImage(class, previous), preferenceImage(class, &delivery))
	if err != nil {
		return err
	}
	// The NAME of the class and not the choice: what somebody decided about
	// their own interruptions is theirs, and a fan-out carrying the value would
	// tell every subscription owner who had switched their mail off.
	return storekit.EmitEvent(ctx, tx, auditID, human,
		crmcontracts.PublicEventNotificationPreferenceChanged{Class: class})
}

// DeliveryFor answers where one class reaches one recipient, inside a
// transaction the caller already holds.
//
// The recipient IS a parameter here, unlike every other read in this file, and
// that is the signature of a different question: the delivery legs run under
// the system principal for a seat they are already delivering to, and there is
// no acting human to compare against. Absence is the installation's default,
// which is why a seat who never chose costs no row.
func DeliveryFor(ctx context.Context, tx pgx.Tx, recipient ids.UserID, class string) (string, error) {
	var delivery string
	err := tx.QueryRow(ctx,
		`SELECT delivery FROM notification_preference WHERE user_id = $1 AND class = $2`,
		recipient, class).Scan(&delivery)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultDelivery(class), nil
	}
	if err != nil {
		return "", fmt.Errorf("notices: reading the recipient's notification setting: %w", err)
	}
	return delivery, nil
}

// preferenceIdentity names what a save decides about: one seat's settings.
//
// PER SEAT AND NOT PER CLASS, because a save does not read or answer one class
// — chosenBy reads the seat's whole set and the caller is handed all of it
// back. Keyed per class, two tabs changing different classes take different
// locks, each reads a set without the other's commit in it, and each is
// answered a set that is already stale; the screen replaces everything it holds
// from that answer, so one tab ends up showing a value the database does not
// have. Serialising a seat's own two saves costs a settings screen nothing.
//
// The class is still what the audit images and the announcement name — that is
// the record that moved, and it is unchanged by which lock got taken.
func preferenceIdentity(human ids.UUID) string {
	return human.String()
}

// actingSeat is the acting human, named by the act for the refusal message.
//
// The CONTACT and not merely a user id: a system principal can carry a human's
// id. Automatic work must not read or settle what reached a human; their agent
// may.
func actingSeat(ctx context.Context, act string) (ids.UUID, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() || actor.UserID.IsZero() {
		return ids.Nil, fmt.Errorf("%s needs an authenticated contact: %w", act, apperrors.ErrPermissionDenied)
	}
	return actor.UserID, nil
}

// deliverySeat is actingSeat for deciding what reaches a human, which only that
// human does. An agent choosing that would decide what its grantor hears about
// the agent. Identity's delivery settings make the same ruling.
func deliverySeat(ctx context.Context, act string) (ids.UUID, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() {
		return ids.Nil, fmt.Errorf("%s needs an authenticated contact: %w", act, apperrors.ErrPermissionDenied)
	}
	return actor.UserID, nil
}

// checkPreference refuses a choice outside the vocabulary.
// mailedAsTheyLand is the classes a seat may have mailed one notice at a time.
var mailedAsTheyLand = []string{ClassApprovalPending, ClassWebsiteLead, ClassMeetingBooking}

func checkPreference(class, delivery string) error {
	if !slices.Contains(noticeClasses, class) {
		return &values.ParseError{
			Field: "class", Code: "unknown",
			Message: "that is not a class of notification this product sends",
		}
	}
	if !slices.Contains(deliveryChoices, delivery) {
		return &values.ParseError{
			Field: fieldDelivery, Code: "unknown",
			Message: "delivery is off, in_app, email or digest",
		}
	}
	if delivery == DeliveryEmail && !slices.Contains(mailedAsTheyLand, class) {
		return &values.ParseError{
			Field: fieldDelivery, Code: "value_not_allowed",
			Message: "only approvals, new website leads and bookings can be mailed as they land; " +
				"choose the daily digest to have this class reach you by mail",
		}
	}
	if class == classCoach && delivery == DeliveryOff {
		// A coaching notice is a COLLEAGUE's words placed in this seat's queue,
		// not the product's own housekeeping. A reader may decide where those
		// words reach them; dropping them silently would leave the lead who
		// wrote them believing they had been read.
		return &values.ParseError{
			Field: fieldDelivery, Code: "value_not_allowed",
			Message: "a colleague's coaching can be routed but not switched off",
		}
	}
	return nil
}

// chosenBy reads the rows this seat has actually decided.
//
// Absence is the answer for every other class, so the merge happens in Go
// rather than in SQL: the closed class list is the product's, not the
// database's, and a LEFT JOIN against a values list would put half of it into a
// statement where the next reader would not look for it.
func chosenBy(ctx context.Context, tx pgx.Tx, human ids.UUID) (map[string]string, error) {
	rows, err := tx.Query(ctx,
		`SELECT class, delivery FROM notification_preference WHERE user_id = $1`, human)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	chosen := map[string]string{}
	for rows.Next() {
		var class, delivery string
		if err := rows.Scan(&class, &delivery); err != nil {
			return nil, err
		}
		chosen[class] = delivery
	}
	return chosen, rows.Err()
}

// mutedFor reads which kinds this seat has asked not to be interrupted about.
//
// The lane readers all narrow by it, so they take it here rather than each
// deriving the set from a preference read of their own.
func mutedFor(ctx context.Context, tx pgx.Tx, human ids.UUID) ([]string, error) {
	chosen, err := chosenBy(ctx, tx, human)
	if err != nil {
		return nil, err
	}
	return mutedKinds(chosen), nil
}

// mutedKinds lists the kinds that arrive under a class this seat switched off.
//
// The inversion runs over classByKind, which places every kind a SYSTEM flow
// raises. The kinds it does not hold are the coaching ones, which ClassFor
// places from the contract's own vocabulary instead — and coach is the one
// class checkPreference refuses `off` for, so a kind this inversion cannot see
// is by construction a kind nobody can mute.
//
// TestAClassOutsideTheKindMapCannotBeMuted holds that pairing, because it is
// the assumption that would fail silently: the day a mutable class gained a
// kind placed outside the map, this would go on answering and that class would
// quietly keep filling the lane the reader switched off.
//
// Sorted, so the argument this becomes is the same list in the same order on
// every call — a map's range order is not, and an unstable argument turns one
// statement into many as far as the query plan cache is concerned.
func mutedKinds(chosen map[string]string) []string {
	muted := []string{}
	for kind, class := range classByKind {
		if chosen[class] == DeliveryOff {
			muted = append(muted, kind)
		}
	}
	slices.Sort(muted)
	return muted
}

// effective merges what a seat chose over the classes the product offers.
//
// A stored class the product no longer sends is left out rather than rendered:
// a retired class is not a decision anybody can act on, and the row stays where
// it is in case the class comes back.
func effective(chosen map[string]string) []Preference {
	out := make([]Preference, 0, len(noticeClasses))
	for _, class := range noticeClasses {
		if delivery, decided := chosen[class]; decided {
			out = append(out, Preference{Class: class, Delivery: delivery, Chosen: true})
			continue
		}
		out = append(out, Preference{Class: class, Delivery: DefaultDelivery(class), Chosen: false})
	}
	return out
}

// preferenceImage renders one side of the audit's pair: the class is the field
// and the choice is its value, the way the delivery columns audit on app_user.
//
// A seat who never chose shows a JSON null where one who chose shows the word —
// the distinction the whole Chosen flag exists for, and the one an operator
// reading the ledger needs to put back what was there.
//
//craft:ignore naked-any the audit seam takes an entity's own snapshot shape, serialized to jsonb
func preferenceImage(class string, delivery *string) map[string]any {
	return map[string]any{class: delivery}
}

// ApprovalNoticeKey names one announcement of a pending decision across every
// seat told about it. The writer, the retraction and the centre's routing all
// read this one spelling.
func ApprovalNoticeKey(approvalID ids.UUID) string { return noticekeys.Approval(approvalID) }

func approvalOfNoticeKey(kind, noticeKey string) (ids.UUID, bool) {
	if kind != KindApprovalPending {
		return ids.Nil, false
	}
	return noticekeys.ParseApproval(noticeKey)
}

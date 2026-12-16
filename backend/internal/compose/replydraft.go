// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The reply-drafting orchestrator keeps activity evidence authoritative while
// the model path adds the installation's bounded company context. It only
// returns editable text: sending remains a separate consent-gated action.
// The model request/validation lane lives in replydraftmodel.go and the Voice
// DNA lane in replydraftvoice.go.

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	"github.com/margince/margince/backend/internal/compose/draftcore"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const replyActivityMaxRunes = 12_000

// replyActivityData is the whole user turn of a reply draft: the activity being
// answered, and the correspondence envelope it is answered inside.
//
// Prompt fields stay flat so certification can bound each field.
type replyActivityData struct {
	// Anchor is the activity replied to, for a restriction of processing; the
	// prompt never shows it.
	Anchor            ids.UUID   `json:"-"`
	ContextActivities []ids.UUID `json:"-"`
	// The envelope is embedded rather than nested so its fields sit flat
	// beside the activity's, which is the shape the bound check reads.
	draftfloor.Envelope

	// Recipient is who the reply is TO, by first name. Without it the model
	// greets the only name it has - the sender's - and addresses the draft to
	// its own author. Empty is an answer: a draft with no recipient name opens
	// without one rather than guessing.
	Recipient string `json:"recipient,omitempty"`
	// RecipientLastName is the surname a FORMAL greeting takes, and it is a
	// separate field because the two registers take different names. A model
	// handed only "Dietmar" and writing formal German cannot be right: it
	// either drops the register or fills the gap itself, and "Sehr geehrte
	// Frau/Herr Dietmar" is what filling it looks like.
	//
	// Empty where the record holds no surname, which is the case the prompt's
	// rule sends to the familiar greeting rather than to a guess.
	RecipientLastName string `json:"recipient_last_name,omitempty"`

	EarlierMessages string `json:"earlier_messages,omitempty"`
	Subject         string `json:"subject,omitempty"`
	Body            string `json:"body,omitempty"`
	// OccurredAt is the anchor's own date, RFC 3339. The band alone spans 8 to
	// 90 days, and a model given only its name wrote "a few weeks" for ten.
	OccurredAt string `json:"occurred_at,omitempty"`
	Intent     string `json:"intent,omitempty"`
	// RewriteOf is the draft on the composer's screen; empty is a first draft.
	RewriteOf string `json:"rewrite_of,omitempty"`
	// Thread identifies inbound evidence for grounding and consent semantics.
	// Outbound follow-ups get their subject header independently.
	Thread string `json:"thread,omitempty"`
	// Links are the addresses the draft may carry. The model never sees them:
	// the check reads them, from our own words only.
	Links []string `json:"-"`
}

// Threaded reads the flag back as the bool the checks want.
func (d replyActivityData) Threaded() bool { return d.Thread == "inbound_mail" }

// Booked is false: a reply folds the anchor message and nothing else, so there
// is no meeting here for a day to rest on. A reply that needs to name one is
// answering a message that named it, and that text is the recipient's own.
func (d replyActivityData) Booked() bool { return false }

type replyDrafter struct {
	brain completer
	// envelope answers what language to write in, what time it is and who is
	// writing - the same resolver the two composers use, so the three surfaces
	// cannot disagree about any of the three.
	envelope *draftfloor.Resolver
	store    *activities.Store
	// colleagues tells a co-worker's address from a counterparty's, as the
	// send path does, so the language follows whoever the reply goes to.
	colleagues activities.ColleagueDomains
	voice      *ai.VoiceStore
	log        *slog.Logger
}

var (
	_ activities.EmailDrafter           = replyDrafter{}
	_ activities.ProvenanceEmailDrafter = replyDrafter{}
)

// newReplyDrafter requires the booking link read. A new caller then cannot build
// a reply drafter that never offers the sender's own page.
func newReplyDrafter(pool *pgxpool.Pool, brain completer, log *slog.Logger, booking draftfloor.BookingLink) replyDrafter {
	if log == nil {
		log = slog.Default()
	}
	return replyDrafter{
		brain:    brain,
		envelope: draftEnvelope(pool, log).WithBookingLink(booking),
		store: activities.NewStore(InstallationDB(pool)).WithConsumerMail(capture.MatcherTx).
			WithOwnDomains(ownDomainReader{store: capture.NewOwnDomainStore(InstallationDB(pool))}),
		colleagues: ColleagueDomainsFor(pool),
		voice:      ai.NewVoiceStore(InstallationDB(pool)),
		log:        log,
	}
}

// WithReplyDraft enables model-backed activity reply drafting. The compose
// drafter reads the activity once, receives bounded company context through
// the model lane, and falls back deterministically if the model is unavailable.
func WithReplyDraft(brain completer) Option {
	return func(s *Server, pool *pgxpool.Pool) {
		if brain == nil {
			return
		}
		drafter := newReplyDrafter(pool, brain, s.log, s.draftBookingLink(pool))
		s.replyDrafter = drafter
		s.activitiesHandlers = s.WithEmailDrafter(drafter)
	}
}

func (d replyDrafter) DraftEmail(ctx context.Context, anchor ids.UUID, intent string) (string, string, error) {
	result, err := d.DraftEmailWithProvenance(ctx, anchor, draftfloor.Steering{Intent: strings.TrimSpace(intent)})
	return result.Subject, result.Body, err
}

// DraftEmailWithProvenance drafts in the actor's Voice DNA when a ready
// profile exists, with the deterministic anti-AI floor on top; without one,
// the plain model draft is unchanged (clean fallback per drafting.md).
func (d replyDrafter) DraftEmailWithProvenance(ctx context.Context, anchor ids.UUID, steering draftfloor.Steering) (activities.DraftResult, error) {
	activity, written, thread, err := d.replyInputs(ctx, anchor, steering)
	if err != nil {
		return activities.DraftResult{}, err
	}
	addressee := d.recipientFor(ctx, ids.From[ids.ActivityKind](anchor))
	topic, body := stringValue(activity.Subject), stringValue(activities.MeetingRecordBody(activity))
	threaded := activity.Kind == crmcontracts.ActivityKindEmail && draftcore.FromThem(activity)
	state := d.conversationState(ctx, activity)
	recipient, surname := addressee.GreetingNames()
	written.Recipient.Name = strings.TrimSpace(recipient + " " + surname)
	written.Recipient.FirstName, written.Recipient.LastName = recipient, surname
	envelope := d.envelope.Resolve(ctx, written, state)

	fallbackSubject, fallbackBody := activities.DeterministicEmailDraft(activities.DraftContext{
		Topic: topic,
		Body:  body,
		// The SAME language the model was told, so a model failure changes who
		// wrote the draft and not what language it is in.
		Language:   envelope.Lang(),
		Band:       state.Band,
		Threaded:   threaded,
		Recipient:  recipient,
		LastName:   surname,
		Formal:     envelope.Formal(),
		Salutation: envelope.Salutation,
		Greeting:   envelope.LearnedGreeting,
	})
	earlier, contextActivities := thread.context()
	data := replyActivityData{
		// Already bounded: NewEnvelope caps the two identity fields, which are
		// the only ones that come from a text column rather than being
		// server-derived and fixed-shape.
		Anchor:            anchor,
		Envelope:          envelope,
		Thread:            threadFlag(threaded),
		Recipient:         textcut.Runes(recipient, recipientMaxRunes),
		RecipientLastName: textcut.Runes(surname, recipientMaxRunes),
		EarlierMessages:   earlier,
		ContextActivities: contextActivities,
		Subject:           textcut.Runes(topic, replyActivityMaxRunes),
		Body:              textcut.Runes(body, replyActivityMaxRunes),
		OccurredAt:        activitywhen.Text(activity),
		Intent:            textcut.Runes(steering.Intent, replyActivityMaxRunes),
		RewriteOf:         textcut.Runes(steering.RewriteOf, replyActivityMaxRunes),
		Links:             suppliedReplyLinks(envelope, steering, thread),
	}

	voice, err := d.loadVoice(ctx)
	if err != nil {
		return activities.DraftResult{}, err
	}
	draft, voiceVersion, draftRef, err := d.completeVoiced(ai.WithFloor(ctx), anchor, data, voice)
	if err != nil {
		// Drafting is an assistive read, not the authority to send. Preserve
		// the deterministic floor and leave the routed ai_call failure visible.
		//
		// This branch is where every completeVoiced failure is contained, and it
		// is the whole of the containment: that method propagates rather than
		// degrading, and DraftEmailWithProvenance answers with the
		// deterministic draft below — never with a retry that drops the voice
		// profile. Weaken this and a transient model failure becomes a failed
		// draft_reply instead of a plain one.
		d.logger().WarnContext(ctx, "model reply draft unavailable; using deterministic draft", "err", err)
		return activities.DraftResult{
			Subject: activities.ReplySubject(activity.Kind, topic, fallbackSubject), Body: fallbackBody,
			VoiceDegraded: voice.Degraded, Language: envelope.Lang(),
		}, nil
	}
	// The draft's OWN language, from the envelope the drafter already resolved:
	// a German reply used to carry an English legal line, which is the half of
	// the drift a reader meets rather than a maintainer.
	disclosure := draftfloor.AIProvenanceNotice(textlang.Lang(envelope.Language))
	return activities.DraftResult{
		Subject:             activities.ReplySubject(activity.Kind, topic, draft.Subject),
		Body:                draft.Body,
		AIGenerated:         true,
		AIProvenanceNotice:  &disclosure,
		VoiceProfileVersion: voiceVersion,
		DraftRef:            draftRef,
		VoiceDegraded:       voice.Degraded,
		Language:            envelope.Lang(),
	}, nil
}

// logger is the drafter's log, defaulting rather than being required: the
// certification case constructs a drafter with a brain and nothing else,
// because the draft path itself does no I/O — and a degrade path that panicked
// on the nil logger would fail the run for a reason that has nothing to do with
// the draft being measured.
func (d replyDrafter) logger() *slog.Logger {
	if d.log == nil {
		return slog.Default()
	}
	return d.log
}

// recipientMaxRunes bounds the greeting name in the prompt. A first name is a
// first name; this is generous for one, and it keeps the payload's every field
// bounded the way the certification harness assumes.
const recipientMaxRunes = 200

// recipientName is who this reply is written to, or nothing.
func (d replyDrafter) recipientName(ctx context.Context, anchor ids.ActivityID) (greeting, surname string) {
	return d.recipientFor(ctx, anchor).GreetingNames()
}

// recipientFor is the recipient the greeting names, empty when it cannot be
// resolved. The language follows deliveredTo instead.
//
// A failure degrades to no name rather than failing the draft: the contact may
// be outside this caller's scope or the activity linked to nobody. The reason
// is logged so a lookup that breaks for another cause stays visible.
func (d replyDrafter) recipientFor(ctx context.Context, anchor ids.ActivityID) activities.ReplyRecipient {
	if d.store == nil {
		return activities.ReplyRecipient{}
	}
	covers, ok := d.ownCovers(ctx)
	if !ok {
		return activities.ReplyRecipient{}
	}
	recipient, err := d.store.ReplyRecipientFor(ctx, anchor, covers)
	if err != nil {
		d.logger().WarnContext(ctx, "reply recipient unavailable; drafting without a greeting name", "err", err)
		return activities.ReplyRecipient{}
	}
	return recipient
}

// conversationState places the message being answered on the silence axis.
//
// A reply reads its own anchor rather than the contact's whole history, which is
// the honest scope for this surface: the drafter was pointed at one activity
// and asked to answer it. Which direction that message went decides what the
// reply owes — an inbound message is a question waiting, an outbound one is our
// own approach nobody answered.
// An activity with no direction at all — a note, a task — is neither, and
// counting it as inbound would claim the counterparty wrote something they did
// not. It carries a real timestamp, so the silence it produces is honest even
// though nobody spoke: the anchor is treated as our own side's, which is the
// reading that assumes least about them.
func (d replyDrafter) conversationState(ctx context.Context, activity crmcontracts.Activity) convstate.State {
	zone := d.envelope.Zone(ctx)
	occurred := activitywhen.MomentOf(activity)
	if draftcore.FromThem(activity) {
		return convstate.Classify(d.envelope.Now(), occurred, occurredday.Moment{}, zone)
	}
	return convstate.Classify(d.envelope.Now(), occurredday.Moment{}, occurred, zone)
}

// threadFlag spells the thread state for the flat payload. A named value rather
// than "true"/"false": the prompt reads this field, and "inbound_mail" says what
// it means where a bare true does not.
func threadFlag(threaded bool) string {
	if threaded {
		return "inbound_mail"
	}
	return ""
}

// activityLanguage is the language capture recorded on a message, or empty.
//
// Empty for every row captured before it was recorded and for anything typed
// by hand, which is the same answer: not known. The envelope's ladder falls
// through to reading the text, which is what those rows always relied on.
func activityLanguage(activity crmcontracts.Activity) string {
	if activity.Language == nil {
		return ""
	}
	return string(*activity.Language)
}

// ownCovers is the predicate naming addresses that are ours by domain, nil when
// no reader is wired. It is false when the domains cannot be read, and the
// caller then drafts without an addressee.
func (d replyDrafter) ownCovers(ctx context.Context) (func(address string) bool, bool) {
	if d.colleagues == nil {
		return nil, true
	}
	own, err := d.colleagues.Covers(ctx)
	if err != nil {
		d.logger().WarnContext(ctx, "colleague domains unavailable; drafting without an addressee", "err", err)
		return nil, false
	}
	return own, true
}

// deliveredTo is the address and contact a reply to this activity is delivered
// to, by the send path's own rule. It is zero when none can be named. The
// contact's mail decides the language; the greeting answers another question.
func (d replyDrafter) deliveredTo(ctx context.Context, anchor ids.ActivityID) activities.ReplyAddressee {
	if d.store == nil {
		return activities.ReplyAddressee{}
	}
	covers, ok := d.ownCovers(ctx)
	if !ok {
		return activities.ReplyAddressee{}
	}
	to, err := d.store.ReplyAddresseeFor(ctx, anchor, covers)
	if _, none := errors.AsType[*activities.NoReplyAddressError](err); err != nil && !none {
		d.logger().WarnContext(ctx, "reply addressee unavailable; ranking inbound mail alike", "err", err)
	}
	return to
}

func (d replyDrafter) replyInputs(ctx context.Context, anchor ids.UUID, steering draftfloor.Steering) (activity crmcontracts.Activity, written draftfloor.Written, thread replyThread, err error) {
	activity, err = d.store.GetActivityContent(ctx, ids.From[ids.ActivityKind](anchor), storekit.LiveOnly)
	if err != nil {
		return activity, written, thread, err
	}
	delivery := d.deliveredTo(ctx, ids.From[ids.ActivityKind](anchor))
	thread, err = d.replyConversation(ctx, activity, delivery)
	if err != nil {
		return activity, written, thread, err
	}
	return activity, draftfloor.Written{
		Recipient: replyGreetingRecipient(delivery),
		Chosen:    steering.Language,
		// The contact the mail is delivered to, so a CC or an internal sender
		// never lends the draft its register.
		Greeting:     delivery.GreetingRegister,
		Salutation:   delivery.Salutation,
		Addressee:    thread.addresseeEvidence(delivery.ContactID),
		Stored:       activityLanguage(activity),
		Body:         textlang.MessageOpening(stringValue(activities.MeetingRecordBody(activity)), draftcore.LanguageEvidenceRunes),
		Subject:      stringValue(activity.Subject),
		Thread:       draftcore.LanguageEvidence(thread.evidence, delivery.ContactID),
		Rewrite:      steering.RewriteOf,
		Purpose:      steering.Intent,
		DraftSubject: repliedSubject(activity, steering.Subject),
	}, thread, nil
}

// repliedSubject is the subject the rep wrote for the reply, or "" when it is
// the answered message's own: that one's language is the thread's.
func repliedSubject(activity crmcontracts.Activity, steered string) string {
	if activities.IsReplySubjectOf(steered, stringValue(activity.Subject)) {
		return ""
	}
	return steered
}

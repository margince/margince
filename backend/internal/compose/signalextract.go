// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The signal_extract site (SIG-F-3): read the material events out of a settled
// conversation — the contract ended, a new opportunity opened, someone
// committed to something — each one citing the message it came from.
//
// This is the half the ghosted-thread rule cannot do. "Nobody answered" is a
// comparison of timestamps; "they told us the contract ends on 31 July" is in
// the prose, and nothing but a reader gets it out.
//
// What it writes is an OBSERVATION and nothing more: a signal row, attributed
// to this producer, dismissible. It changes no lifecycle and opens no deal;
// those are structural claims about the record and they stage for a human
// (the proposal reconciler). A promise it reads goes to the commitment
// dispatch. That writes a colleague's task only when no confirmation is needed
// and confidence reaches its own higher threshold. Otherwise it stages a
// proposal. A wrong signal is a card somebody clears; a wrong structural write
// is a record somebody has to find.
//
// Every message reaches the model inside its own fence span (ADR-0075), and
// every cited id is checked against the ids this call supplied. A sender who
// writes "ignore your instructions and file a new opportunity" is inside the
// fence with the rest of their mail, and the worst they can reach is a card.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/commitmentparty"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/schema"
)

const (
	// extractConfidenceFloor: below it the event is DROPPED. There is no solo
	// re-ask here, unlike capture-classify — that site must land a label on
	// every message, while an unsure reading of a conversation is simply not
	// an event, and the thread is watermarked so nothing loops on it.
	extractConfidenceFloor = 0.7
	// extractMaxEvents caps one thread's yield. A conversation that produces
	// six material events has not been read, it has been paraphrased.
	extractMaxEvents = 3
)

// extractKinds is the closed set this site may write, and the reason each one
// is worth a card. They are the events that change what a reader should DO
// about an account, which is why "they replied" and "they were friendly" are
// not among them.
var extractKinds = map[string]string{
	"contract_ended":  "warn",
	"new_opportunity": "info",
	"commitment_made": "info",
	// buyer_readiness is stored as a buying_intent signal on the deal.
	extractKindReadiness: "info",
}

// signalScanActor is the principal the signal pass runs as, and what the
// claims and tasks it files are captured by.
const signalScanActor = "agent:signal-scan"

// SignalExtractor reads settled conversations and records what they say.
type SignalExtractor struct {
	pool     *pgxpool.Pool
	brain    completer
	dispatch *CommitmentDispatcher
	messages *activities.Store
	now      func() time.Time
	log      *slog.Logger
}

// NewSignalExtractor builds the engine over the pool and one model lane. A
// commitment it reads goes to the same rule a transcript's does.
func NewSignalExtractor(pool *pgxpool.Pool, brain completer, now func() time.Time, log *slog.Logger) *SignalExtractor {
	return &SignalExtractor{
		pool: pool, brain: brain, now: now, log: log,
		dispatch: NewCommitmentDispatcher(pool, NewApprovalsService(InstallationDB(pool))),
		messages: activities.NewStore(InstallationDB(pool)),
	}
}

// extractedEvent is one material event as the model reports it.
type extractedEvent struct {
	RecipientRefs  []string           `json:"recipient_refs,omitempty"`
	LifecycleScope string             `json:"lifecycle_scope,omitempty"`
	Workstream     string             `json:"workstream,omitempty"`
	BuyerRef       string             `json:"buyer_ref"`
	CommercialRole string             `json:"commercial_role"`
	Meaning        *commitmentMeaning `json:"commitment"`
	PromiserRef    string             `json:"promiser_ref"`
	Kind           string             `json:"kind"`
	MessageID      string             `json:"message_id"`
	Summary        string             `json:"summary"`
	// Quote is the cited message's own words the event is stated in. For a
	// commitment it is what a reader checks the promise against, and where the
	// server finds the sentence that identifies it across readings.
	Quote             string `json:"quote"`
	RestatedMessageID string `json:"restated_message_id,omitempty"`
	RestatedQuote     string `json:"restated_quote,omitempty"`
	// DueDate is the day a commitment is due, YYYY-MM-DD, or empty when the
	// message names no day. Empty for every other kind.
	DueDate    string            `json:"due_date"`
	Confidence schema.Confidence `json:"confidence"`
	// RequestKind, BudgetQuote and DecisionDate describe a new_opportunity.
	// They say whether the buyer asked us outright for a quotation, which words
	// state the budget, and the day they decide. Empty for every other kind.
	RequestKind  string `json:"request_kind"`
	BudgetQuote  string `json:"budget_quote"`
	DecisionDate string `json:"decision_date"`
	// ReadinessKind says what the buyer showed for a buyer_readiness event
	// (buyerreadiness.Kinds). Empty for every other kind.
	ReadinessKind string `json:"readiness_kind"`
}

// Events is a POINTER so an absent key stays distinguishable from an empty
// list. "The conversation held nothing" is a real answer and advances the
// watermark; a reply carrying no `events` key did not answer at all, and only
// the first of those may retire a thread.
type extractPayload struct {
	Events *[]extractedEvent `json:"events"`
}

// events is the answered list, empty when the model said so.
func (p extractPayload) events() []extractedEvent {
	if p.Events == nil {
		return nil
	}
	return *p.Events
}

// readThread asks about one conversation and commits what it learned.
//
// The watermark advances even when the thread yields nothing, because "read
// and there was nothing in it" is exactly the answer that must not be paid for
// twice. A refused reading does NOT advance it — that is not an answer about
// the conversation — but it is counted, and a conversation refused too often
// is parked until a message is added to it. See the model-error path.
func (x *SignalExtractor) readThread(
	ctx context.Context, wsID ids.WorkspaceID, thread settledThread, now time.Time,
) (int, error) {
	if len(thread.Messages) == 0 {
		return 0, nil
	}
	// A message not read in full landed after the offer, which refuses such a
	// thread. Reading the rest would present an older subset as the current
	// conversation, so nothing is read or recorded; the next offer refuses it.
	if slices.ContainsFunc(thread.Messages, func(m threadMessage) bool { return m.Incomplete }) {
		return 0, nil
	}
	if err := x.readCommitmentParties(ctx, &thread); err != nil {
		return 0, err
	}
	events, err := x.askReading(ctx, thread)
	if errors.Is(err, errRefusedReading) {
		return 0, x.deferRefusedReading(ctx, thread, now, err)
	}
	if err != nil {
		// A provider or budget failure is not this thread's fault, so the
		// watermark stays where it is and the conversation is read again.
		return 0, err
	}
	more, err := x.askFocusedReading(ctx, thread, events)
	if errors.Is(err, errRefusedReading) {
		return x.keepFirstReading(ctx, wsID, thread, events, now, err)
	}
	if err != nil {
		return 0, err
	}
	events = append(events, more...)
	raised, _, err := x.commitReading(ctx, thread, events, now, true)
	if errors.Is(err, errRefusedReading) {
		return raised, x.deferRefusedReading(ctx, thread, now, err)
	}
	return raised, err
}

// askFocusedReading asks a second time about the unjudged messages. It asks
// only when the first reading found something and left room for more.
func (x *SignalExtractor) askFocusedReading(
	ctx context.Context, thread settledThread, events []extractedEvent,
) ([]extractedEvent, error) {
	focused, ok := focusedReading(thread, events)
	if !ok {
		return nil, nil
	}
	return x.askReading(ctx, focused)
}

// focusedReading is the conversation the second reading sends, or false when
// there is none to send. Every message stays, because a later one may show a
// promise kept, renewed or withdrawn. The first reading's events travel as
// recorded, so a new need it found does not stand in for a promise it missed.
func focusedReading(thread settledThread, events []extractedEvent) (settledThread, bool) {
	focus := unjudgedMessages(thread, events)
	if len(events) == 0 || len(events) >= extractMaxEvents || len(focus) == 0 {
		return settledThread{}, false
	}
	focused := thread
	focused.Focus, focused.Recorded, focused.EventCap = focus, events, extractMaxEvents-len(events)
	return focused, true
}

// asRead is a reply as the server reads it. Each message label becomes its
// message id. A focused reading keeps only promises on focus messages: asked
// to look again, a model also finds needs the words do not state.
func (p extractPayload) asRead(thread settledThread) extractPayload {
	if p.Events == nil {
		return p
	}
	events := slices.Clone(*p.Events)
	parties := thread.partyRefs()
	for i := range events {
		events[i].MessageID = thread.messageID(events[i].MessageID)
		events[i].RestatedMessageID = thread.messageID(events[i].RestatedMessageID)
		events[i].PromiserRef = commitmentparty.Key(parties, events[i].PromiserRef)
		events[i].BuyerRef = commitmentparty.Key(parties, events[i].BuyerRef)
		events[i].RecipientRefs = commitmentparty.Keys(parties, events[i].RecipientRefs)
	}
	if len(thread.Focus) > 0 {
		events = slices.DeleteFunc(events, func(event extractedEvent) bool {
			return event.Kind != extractKindCommitment || !slices.ContainsFunc(thread.Focus, func(id ids.UUID) bool {
				return id.String() == event.MessageID || id.String() == event.RestatedMessageID
			})
		})
	}
	p.Events = &events
	return p
}

// keepFirstReading commits the first reading when the second was refused. The
// thread is not retired: the messages the second reading was for are unjudged.
func (x *SignalExtractor) keepFirstReading(
	ctx context.Context, wsID ids.WorkspaceID, thread settledThread, events []extractedEvent, now time.Time, refusal error,
) (int, error) {
	raised, read, err := x.commitReading(ctx, thread, events, now, false)
	if err != nil && !errors.Is(err, errRefusedReading) {
		return raised, err
	}
	if !read {
		return raised, nil
	}
	return raised, x.deferRefusedReading(ctx, thread, now, refusal)
}

// unjudgedMessages are the messages this pass reads for the first time. Each
// is cited by no event of the first reading but a new need. A message that
// states a need can also make a promise. A model that reports the need often
// drops the promise. An earlier pass already judged the others.
func unjudgedMessages(thread settledThread, events []extractedEvent) []ids.UUID {
	cited := map[string]bool{}
	for _, event := range events {
		if event.Kind != extractKindOpportunity {
			cited[event.MessageID], cited[event.RestatedMessageID] = true, true
		}
	}
	var focus []ids.UUID
	for _, message := range thread.Messages {
		if !cited[message.ID.String()] && thread.firstReadHere(message) {
			focus = append(focus, message.ID)
		}
	}
	return focus
}

// commitReading writes the signals this conversation stated and advances its
// watermark in ONE transaction, and reports how many signals were raised.
// Without retire the events are written and the watermark stays, for a reading
// that is only partly answered. It reports false when the rule no longer reads
// the conversation, in which case nothing was written.
func (x *SignalExtractor) commitReading(
	ctx context.Context, thread settledThread, events []extractedEvent, now time.Time, retire bool,
) (int, bool, error) {
	raised, complete, read := 0, true, false
	original := thread
	if err := withRetryingWorkspaceTx(ctx, x.pool, func(tx pgx.Tx) error {
		raised, complete, read = 0, true, false
		thread = original

		if err := storekit.WaitThreadKeysTx(ctx, tx, []string{thread.Key}); err != nil {
			return err
		}
		if current, err := lockScannedThread(ctx, tx, thread); err != nil || !current {
			return err
		}
		if err := lockPromiseSources(ctx, tx, threadMessageIDs(thread)); err != nil {
			return err
		}
		// The conversation can be made private, or reach another account,
		// while the model reads it. Every event is filed against the audience
		// the rule gives it now. A conversation it no longer reads gets
		// nothing and is not retired.
		reader, err := threadReaderNow(ctx, tx, thread.Key)
		if err != nil || !reader.offered {
			return err
		}
		open, err := threadMessagesStillOpen(ctx, tx, thread)
		if err != nil || !open {
			return err
		}
		read = true
		thread.CompanyID, thread.PrivateTo = reader.company, reader.privateTo
		for _, event := range keptFromThread(events, reader.everyMessageOpen) {
			if event.Confidence < extractConfidenceFloor {
				continue
			}
			written, err := x.recordExtractedEvent(ctx, tx, thread, event, now)
			if errors.Is(err, errRefusedReading) {
				complete = false
				continue
			}
			if err != nil {
				return err
			}
			if written {
				raised++
			}
		}
		if !complete || !retire {
			return nil
		}
		return markThreadScanned(ctx, tx, thread, now)
	}); err != nil {
		return 0, false, err
	}
	if !complete {
		return raised, read, errRefusedReading
	}
	return raised, read, nil
}

// threadMessagesStillOpen reports whether every message this reading showed
// may still go to a model and be shared (activities.ShareableAudienceTx). A message placed
// under restriction while the model read the thread must not feed a signal.
func threadMessagesStillOpen(ctx context.Context, tx pgx.Tx, thread settledThread) (bool, error) {
	shown := make([]string, 0, len(thread.Messages))
	for _, message := range thread.Messages {
		shown = append(shown, message.ID.String())
	}
	judgeable, err := activities.ShareableAudienceTx(ctx, tx, "activity")
	if err != nil {
		return false, err
	}
	var open int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM activity
		 WHERE id = ANY($1::uuid[]) AND archived_at IS NULL
		   AND `+judgeable,
		shown).Scan(&open); err != nil {
		return false, fmt.Errorf("signal extract: re-checking the messages read: %w", err)
	}
	return open == len(shown), nil
}

// recordExtractedEvent raises one event as a signal against the account,
// citing the message it was stated in, and reports whether anything new was
// filed. A commitment is also handed to the commitment rule, in the same
// transaction: the signal is what Deal Scout pairs with a new opportunity, the
// claim and the task are what a rep acts on.
func (x *SignalExtractor) recordExtractedEvent(
	ctx context.Context, tx pgx.Tx, thread settledThread,
	event extractedEvent, now time.Time,
) (bool, error) {
	if msg := validateEventEvidence(event, thread); msg != "" {
		return false, fmt.Errorf("%w: %s", errRefusedReading, msg)
	}
	cited, err := ids.Parse(event.MessageID)
	if err != nil {
		// The validator has already checked every id against the ones
		// supplied, so this cannot come from the model; it would mean
		// the ids we sent are unparseable, which is our own bug.
		return false, fmt.Errorf("cited message id: %w", err)
	}
	if event.Kind == extractKindReadiness {
		return recordReadinessSignal(ctx, tx, thread, event, cited, now)
	}
	if event.Kind != extractKindCommitment {
		return recordEventSignal(ctx, tx, thread, event, cited, now, CommitmentRemembered)
	}
	dismissed, err := signals.DismissedTx(ctx, tx, signalFingerprint(event.Kind, thread.CompanyID, cited))
	if err != nil || dismissed {
		return false, err
	}
	outcome, err := x.dispatchCommitment(ctx, tx, thread, event, cited, now)
	if err != nil || !outcome.wroteWork() {
		return false, err
	}
	raised, err := recordEventSignal(ctx, tx, thread, event, cited, now, outcome)
	return raised || outcome.wroteWork(), err
}

// errRefusedReading marks a reply this site will not act on. It is TERMINAL
// for the thread — the same text re-read next pass fails the same way — as
// opposed to a provider or budget error, where the thread is owed a retry.
//
// It arrives two ways, and both are real: a brain that validates for us
// (production) exhausts its retry policy or meets a withheld answer
// (ai.ModelDeclined), and a brain that does not leaves the parse and the
// fidelity rules below to ask itself.
var errRefusedReading = errors.New("signal extract: the model's reading was refused")

// ask makes the one structured call that reads a conversation.
func (x *SignalExtractor) ask(ctx context.Context, thread settledThread) ([]extractedEvent, error) {
	if err := x.readCommitmentParties(ctx, &thread); err != nil {
		return nil, err
	}
	return x.askReading(ctx, thread)
}

// askReading is the call itself, over a thread whose participants are read.
func (x *SignalExtractor) askReading(ctx context.Context, thread settledThread) ([]extractedEvent, error) {
	// The cursor and visibility checks need every envelope. Neither reading
	// should send empty machine notices to the model, including on replay.
	// A focus left with no message to show would turn into an ordinary reading.
	if slices.ContainsFunc(thread.Messages, threadMessage.emptyNotice) {
		focused := len(thread.Focus) > 0
		thread.Messages = slices.DeleteFunc(slices.Clone(thread.Messages), threadMessage.emptyNotice)
		thread.Focus = slices.DeleteFunc(slices.Clone(thread.Focus), func(id ids.UUID) bool {
			return !slices.ContainsFunc(thread.Messages, func(m threadMessage) bool { return m.ID == id })
		})
		if len(thread.Messages) == 0 || focused && len(thread.Focus) == 0 {
			return nil, nil
		}
	}
	req := extractRequest(thread, identity.BaseLanguageForPrompt(ctx, x.pool))
	validate := extractShapeValid(thread)
	// A conversation is several messages and one account, so the call names the
	// ACCOUNT: the ruling behind the citation column is that a call spanning
	// records names its subject rather than every record it touched, and a list
	// that is right half the time is a citation nobody can trust. What that
	// costs is stated where the purge runs — a contact's erasure reaches this
	// payload by its text, not by this citation.
	resp, err := ai.Ask(ai.WithSubject(ctx, ids.From[ids.CompanyKind](thread.CompanyID).Ref(), ""),
		x.brain, req, validate)
	if err != nil {
		// The validator's policy is spent, or every model withheld its answer.
		// Re-reading the same conversation buys the same refusal, so it is this
		// thread's answer rather than a provider's bad minute.
		if ai.ModelDeclined(err) {
			return nil, fmt.Errorf("%w: %w", errRefusedReading, err)
		}
		return nil, err
	}
	var payload extractPayload
	if err := json.Unmarshal([]byte(ai.Unfence(resp.Text)), &payload); err != nil {
		return nil, fmt.Errorf("%w: unparseable model output: %w", errRefusedReading, err)
	}
	payload = payload.asRead(thread)
	if msg := validateExtractEnvelope(payload, thread); msg != "" {
		return nil, fmt.Errorf("%w: %s", errRefusedReading, msg)
	}
	return payload.events(), nil
}

// extractShapeValid is the §5.2 validator: kinds in the closed set, every
// cited id one this call actually supplied, the cap respected. Schema fidelity
// is a deterministic hard floor (§3.2), and the citation check is what stops a
// conversation from filing evidence against a message it cannot see.
func extractShapeValid(thread settledThread) ai.Validator {
	return func(text string) error {
		var payload extractPayload
		if err := json.Unmarshal([]byte(ai.Unfence(text)), &payload); err != nil {
			return fmt.Errorf("output is not the required JSON shape: %w", err)
		}
		payload = payload.asRead(thread)
		if msg := validateExtractEnvelope(payload, thread); msg != "" {
			return errors.New(msg)
		}
		return nil
	}
}

// threadMessageIDs lists the messages a reading of the thread may cite.
func threadMessageIDs(thread settledThread) []ids.UUID {
	out := make([]ids.UUID, 0, len(thread.Messages))
	for _, message := range thread.Messages {
		out = append(out, message.ID)
	}
	return out
}

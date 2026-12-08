// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Capture labels route attention without deleting, archiving or suppressing records.
// Each call commits separately so interrupted passes keep their completed work.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/capturelabel"
	"github.com/margince/margince/backend/internal/compose/usableanswer"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/capturekind"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

const (
	// classifyBatchSize is the AIRT-PARAM-35 batch pin: ten messages per
	// call, bodies truncated, fits the light tier's window.
	classifyBatchSize = 10
	// classifyBodyLimit truncates each body for the prompt (AIRT-PARAM-35).
	classifyBodyLimit = 1500
	// classifyConfidenceFloor: below it the item is re-asked SOLO rather than
	// guessed in-batch.
	classifyConfidenceFloor = 0.7
	// classifierUnreported stands where a provider named no model. Spelled out
	// rather than left empty so a stored row says "we do not know what judged
	// this" instead of looking like a column nobody filled.
	classifierUnreported = "unreported"
)

var classifyLabels = map[string]bool{"commitment": true, "meeting": true, capturekind.Other: true}

// replyVerdicts is this site's second closed set. Its members are the module's
// own constants rather than three more string literals, so the prompt's
// vocabulary and the column's CHECK constraint cannot drift into disagreeing.
//
// Held by: TestTheReplyVerdictVocabularyIsSpelledOnceEverywhere
// (backend/gates/replyverdictvocabulary_test.go)
var replyVerdicts = map[string]bool{
	activities.ReplyVerdictPositive: true,
	activities.ReplyVerdictNegative: true,
	activities.ReplyVerdictNeutral:  true,
}

// CaptureClassifier drives the batched label pass for every workspace.
// The label columns are the activities module's; this engine reads and
// writes them only through its store.
type CaptureClassifier struct {
	pool  *pgxpool.Pool
	store captureLabelStore
	caps  *capture.PassCaps
	brain completer
	log   *slog.Logger
}

// captureLabelStore is the part of the activities store the pass reads and
// writes. The certification case stands an in-memory backlog behind it, so the
// pass it certifies is the one that ships, folds and floors included.
type captureLabelStore interface {
	UnlabeledCaptureMessages(ctx context.Context, ruleset string, limit, bodyLimit int) ([]unlabeledMessage, error)
	SetCaptureLabel(ctx context.Context, id ids.UUID, label string, readVersion int64) (bool, error)
	SetCaptureLabelAndReply(ctx context.Context, id ids.UUID, label string, readVersion int64, verdict, classifier string) (bool, error)
	MarkCaptureLabelDeclined(ctx context.Context, id ids.UUID, ruleset string) (bool, error)
	MarkCaptureLabelUnsure(ctx context.Context, id ids.UUID, ruleset string, readVersion int64) (bool, error)
	DelayCaptureLabel(ctx context.Context, id ids.UUID, readVersion int64, backoff time.Duration) (bool, error)
}

// unusableClassifyAnswer is a model reply the pass could not read: it did not
// parse, or it broke the id contract. It is told apart from a failed call so a
// certification run can count it against the model.
type unusableClassifyAnswer struct{ err error }

func (e *unusableClassifyAnswer) Error() string { return e.err.Error() }
func (e *unusableClassifyAnswer) Unwrap() error { return e.err }

// NewCaptureClassifier builds the engine over the pool and one model lane.
func NewCaptureClassifier(pool *pgxpool.Pool, brain completer, log *slog.Logger) *CaptureClassifier {
	db := InstallationDB(pool)
	return &CaptureClassifier{
		pool: pool, store: activities.NewStore(db), caps: capture.NewPassCaps(db), brain: brain, log: log,
	}
}

// unlabeledMessage is one backlog row as the prompt sees it.
type unlabeledMessage = activities.UnlabeledMessage

// classifyResult is one model verdict.
type classifyResult struct {
	ID         string            `json:"id"`
	Label      string            `json:"label"`
	Confidence schema.Confidence `json:"confidence"`
	// Reply is whether an INBOUND message was a positive, negative or neutral
	// answer, and is empty on an outbound one — a message we sent is not a reply
	// anybody gave us.
	//
	// It rides this call rather than taking one of its own. The pass has already
	// been handed the text and already paid for the tokens, so a second question
	// about the same message costs a field rather than a call; a separate reply
	// pass would double the per-message cost to re-read what this one was given.
	Reply string `json:"reply,omitempty"`
}

type classifyPayload struct {
	Results []classifyResult `json:"results"`
}

// RunWorkspace drains up to cap backlog messages in the workspace already
// bound in ctx. A budget stop, or no provider bound, ends the pass cleanly — the
// remainder requeues implicitly (it is simply still unlabeled). A message the
// models decline or stay unsure about is stamped and leaves the backlog
// (classifyEach). One whose call fails for any other reason waits out
// verdictRetryBackoff, and the rest of its batch is asked alone. A store error
// fails the pass. The pass is bounded by the model calls it makes as well as
// by rows settled (sweepCalls).
//
// The cap is PER WORKSPACE, matching capture_counterparty_verdict, whose own
// counter is declared inside its workspace loop for a stated reason: a shared
// counter lets one large backlog consume the whole budget and starve every
// workspace after it.
func (c *CaptureClassifier) RunWorkspace(ctx context.Context, maxLabels int) error {
	if maxLabels <= 0 {
		var err error
		if maxLabels, err = c.caps.Classify(ctx); err != nil {
			return err
		}
	}
	calls := newSweepCalls(maxLabels, classifyBatchSize)
	settled := 0
	for settled < maxLabels && calls.remain() {
		batch, err := c.store.UnlabeledCaptureMessages(ctx, capturelabel.Ruleset, min(classifyBatchSize, maxLabels-settled), classifyBodyLimit)
		if err != nil {
			return fmt.Errorf("classify: reading backlog: %w", err)
		}
		if len(batch) == 0 {
			return nil
		}
		n, err := c.classifyBatch(ctx, batch, calls)
		settled += n
		if sweepPaused(err) {
			// ≥100% band or no model: non-interactive work stops for this
			// cycle; what is labeled is committed, the rest waits (§2.8).
			c.log.InfoContext(ctx, "capture classify: stopping the pass", "settled", settled, "reason", err)
			return nil
		}
		if err != nil {
			// A store error, a cancelled pass or an unreadable answer. A
			// failed call never gets here: classifyOne delays its message.
			return fmt.Errorf("classify: draining the backlog: %w", err)
		}
		if n == 0 {
			// Nothing was labeled or stamped, so the same rows would be read
			// again: another pass labeled them first, or their text changed.
			c.log.InfoContext(ctx, "capture classify: batch made no progress, moving on")
			return nil
		}
	}
	return nil
}

// classifyBatch labels one batch with ONE model call and commits the
// labels — the per-call commit IS the checkpoint (AIRT-PARAM-35). Items
// below the confidence floor are re-asked solo. A batch the models decline, or
// whose call fails, is asked message by message. So the one message at fault is
// stamped or delayed, and the rest proceed. Returns how many rows were labeled,
// stamped or delayed.
func (c *CaptureClassifier) classifyBatch(ctx context.Context, batch []unlabeledMessage, calls *sweepCalls) (int, error) {
	if !calls.take() {
		return 0, nil
	}
	verdicts, judge, err := c.ask(ctx, batch)
	if declinedByTheModels(err) || modelFault(ctx, err) {
		return c.classifyEach(ctx, batch, calls)
	}
	if err != nil {
		return 0, err
	}
	settled := 0
	var retry []unlabeledMessage
	byID := indexByID(batch)
	// A message with no usable answer is retried alone like a below-floor one.
	// Left out of the pass instead, a batch of bad answers at the front of the
	// backlog would be read again first, forever.
	answered := make(map[string]bool, len(verdicts))
	for _, v := range verdicts {
		msg, ok := byID[v.ID]
		if !ok {
			continue // validator guarantees this cannot happen; belt and braces
		}
		answered[v.ID] = true
		if v.Confidence < classifyConfidenceFloor {
			retry = append(retry, msg)
			continue
		}
		applied, err := c.commitLabel(ctx, msg, v, judge)
		if err != nil {
			return settled, err
		}
		if applied {
			settled++
		}
	}
	for _, msg := range batch {
		if !answered[msg.ID.String()] {
			retry = append(retry, msg)
		}
	}
	solo, err := c.classifyEach(ctx, retry, calls)
	return settled + solo, err
}

// classifyEach asks about each message in its own call and commits a label
// above the floor. A call starts at the first rung and moves up only after a
// provider error or two refused answers. A message every rung declines stays
// unlabeled and is stamped. So does one whose solo answer is still below the
// floor. The stamp keeps it out of the backlog until the prompt changes. A
// message whose call fails waits out verdictRetryBackoff instead.
func (c *CaptureClassifier) classifyEach(ctx context.Context, msgs []unlabeledMessage, calls *sweepCalls) (int, error) {
	settled := 0
	for _, msg := range msgs {
		if !calls.take() {
			return settled, nil
		}
		applied, err := c.classifyOne(ctx, msg)
		if err != nil {
			return settled, err
		}
		if applied {
			settled++
		}
	}
	return settled, nil
}

// classifyOne is one solo call and the one write its outcome takes. That is a
// label, or the stamp for a decline or an answer below the floor.
func (c *CaptureClassifier) classifyOne(ctx context.Context, msg unlabeledMessage) (bool, error) {
	solo, soloJudge, err := c.ask(ctx, []unlabeledMessage{msg})
	if declinedByTheModels(err) {
		recorded, markErr := c.store.MarkCaptureLabelDeclined(ctx, msg.ID, capturelabel.Ruleset)
		c.log.WarnContext(ctx, "capture classify: the models declined one message, which stays unlabeled",
			"activity_id", msg.ID, "recorded", recorded, "err", err)
		return recorded, markErr
	}
	if modelFault(ctx, err) {
		delayed, delayErr := c.store.DelayCaptureLabel(ctx, msg.ID, msg.Version, verdictRetryBackoff)
		c.log.WarnContext(ctx, "capture classify: labelling one message failed, so it waits before it is asked again",
			"activity_id", msg.ID, "delayed", delayed, "backoff", verdictRetryBackoff, "err", err)
		return delayed, delayErr
	}
	if err != nil {
		return false, err
	}
	if len(solo) != 1 || solo[0].Confidence < classifyConfidenceFloor {
		return c.store.MarkCaptureLabelUnsure(ctx, msg.ID, capturelabel.Ruleset, msg.Version)
	}
	return c.commitLabel(ctx, msg, solo[0], soloJudge)
}

// modelFault reports whether a labelling call failed for a reason of its own:
// not a decline, not a pause and not a cancelled pass. Such a fault may be the
// message's own doing, so the message waits and the rest of the pass goes on.
// An answer that passed the validator and still could not be read ends the
// pass, so a certification run counts it against the model.
func modelFault(ctx context.Context, err error) bool {
	var unusable *unusableClassifyAnswer
	return err != nil && !declinedByTheModels(err) && !sweepPaused(err) &&
		!errors.As(err, &unusable) && ctx.Err() == nil
}

// commitLabel writes one label and the reply verdict this call also produced,
// in one transaction. A label that did not apply takes no reply verdict,
// because both are about the text read. The reply rides the label's confidence,
// so a message below the floor stores neither. A mail with no words of its own
// answers nothing, and takes no reply verdict whatever the model said. Nor does
// a chat line, read without the line it answers.
func (c *CaptureClassifier) commitLabel(ctx context.Context, msg unlabeledMessage, v classifyResult, judge string) (bool, error) {
	if v.Reply == "" || msg.Body == "" || msg.IsChat() {
		return c.store.SetCaptureLabel(ctx, msg.ID, v.Label, msg.Version)
	}
	return c.store.SetCaptureLabelAndReply(ctx, msg.ID, v.Label, msg.Version, v.Reply, judge)
}

// classifyRequest builds the ONE model call that labels one batch. It is a pure
// function of the batch so the same request can be issued outside the engine —
// by the certification lane — without re-creating it, because a re-creation
// certifies a copy rather than the prompt that ships.
//
// One fence for the whole call, wrapping each message in its own span. This
// prompt carries several senders at once, and none of them has seen the nonce,
// so no message can close its own span — and therefore none can reach the text
// of another sender's mail and label it. It is minted here, per request: a
// boundary reused across calls is one a previous sender has already been shown.
//
//promptlang:exempt the reply is a closed set of label enum values keyed by id, never a sentence — validateClassifyPayload refuses anything outside classifySchema's vocabulary, so a language instruction could only translate an enum into a parse failure.
//promptvoice:exempt the reply is a closed set of label enum values keyed by id, never a sentence.
func classifyRequest(batch []unlabeledMessage) model.Request {
	fence := promptfence.New()
	return model.Request{
		System:         capturelabel.SystemFor(fence),
		Messages:       []model.Message{{Role: chatRoleUser, Content: capturelabel.Prompt(fence, batch)}},
		MaxTokens:      ai.ReasoningOutputMaxTokens,
		ResponseSchema: classifySchema(classifyIDs(batch)),
		SecretStripper: ai.NewSecretStripper(),
		Subjects:       model.AboutActivities(classifyActivityIDs(batch)...),
	}
}

func classifyActivityIDs(batch []unlabeledMessage) []ids.UUID {
	out := make([]ids.UUID, len(batch))
	for i, m := range batch {
		out[i] = m.ID
	}
	return out
}

// ask makes one structured classify call for the given messages, and reports
// which model answered.
//
// The judge is returned beside the verdicts because a reply verdict is stored
// with the classifier that reached it: a positive-reply rate that moved after a
// model change and one that moved because customers changed their minds are
// different facts, and without this they are indistinguishable afterwards.
func (c *CaptureClassifier) ask(ctx context.Context, batch []unlabeledMessage) ([]classifyResult, string, error) {
	req := classifyRequest(batch)
	validate := classifyShapeValid(batch)
	resp, err := ai.Ask(ctx, c.brain, req, validate)
	if err != nil {
		return nil, "", err
	}
	var payload classifyPayload
	if err := json.Unmarshal([]byte(ai.Unfence(resp.Text)), &payload); err != nil {
		return nil, "", &unusableClassifyAnswer{fmt.Errorf("classify: unparseable model output: %w", err)}
	}
	if msg := validateClassifyPayload(payload, batch); msg != "" {
		return nil, "", &unusableClassifyAnswer{fmt.Errorf("classify: %s", msg)}
	}
	return resolveClassifyRefs(payload.Results, batch), judgeOf(resp), nil
}

// resolveClassifyRefs rewrites each validated result's ref to its activity id
// and drops the results that are not usable.
func resolveClassifyRefs(results []classifyResult, batch []unlabeledMessage) []classifyResult {
	return resolveBatchRefs(usableanswer.Keep(results, classifyResult.usable), capturelabel.Refs(batch))
}

// judgeOf names what actually answered.
//
// ServedModel is the provider's own report and is preferred. It is legitimately
// empty when a provider reports none, and the fallback SAYS SO rather than
// storing a blank or silently substituting the configured tier: a row reading
// "unreported" is honest about not knowing, where an empty string would read as
// a column nobody had got round to filling.
func judgeOf(resp model.Response) string {
	if resp.ServedModel != "" {
		return resp.ServedModel
	}
	return classifierUnreported
}

// classifyShapeValid is the §5.2 validator: every requested id exactly
// once, ids verbatim, labels in the closed set — schema fidelity is a
// deterministic hard floor (§3.2).
func classifyShapeValid(batch []unlabeledMessage) ai.Validator {
	return func(text string) error {
		var payload classifyPayload
		if err := json.Unmarshal([]byte(ai.Unfence(text)), &payload); err != nil {
			return fmt.Errorf("output is not the required JSON shape: %w", err)
		}
		if msg := validateClassifyPayload(payload, batch); msg != "" {
			return errors.New(msg)
		}
		return nil
	}
}

// validateClassifyPayload names the first §2.8 batch-fidelity violation,
// or "" when the payload is exact.
func validateClassifyPayload(payload classifyPayload, batch []unlabeledMessage) string {
	if msg := checkBatchFidelity(payload.Results, classifyIDs(batch)); msg != "" {
		return msg
	}
	// This site's own vocabulary, checked here rather than in the shared id
	// contract: an error naming the wrong closed set sends a reader to the
	// wrong prompt.
	refs := capturelabel.Refs(batch)
	inbound := make(map[string]bool, len(batch))
	for _, m := range batch {
		inbound[refs.For(m.ID.String())] = m.Inbound
	}
	for _, r := range payload.Results {
		if !r.usable() {
			continue // dropped by resolveClassifyRefs; its other fields are never read
		}
		if r.Reply == "" {
			continue // absent is the answer for outbound mail and for anything that does not read as a reply
		}
		if !replyVerdicts[r.Reply] {
			return fmt.Sprintf("reply %q is not positive|negative|neutral", clampToken(r.Reply))
		}
		// A verdict on OUR OWN message is refused rather than dropped. The
		// column's CHECK constraint would refuse it too, but a write that has to
		// be rejected at the database is one the engine already believed; the
		// batch is wrong here, and the whole batch is re-asked.
		if !inbound[r.ID] {
			return fmt.Sprintf("a reply verdict on outbound message %s: we wrote it, so it answers nobody", clampToken(r.ID))
		}
	}
	return ""
}

// usable is whether the answer names a label of this site and a confidence in
// [0,1]. An answer that does not is dropped and its message asked again alone.
func (r classifyResult) usable() bool { return r.fault() == "" }

// fault says what makes the answer unusable, or "" when it is usable.
func (r classifyResult) fault() string {
	switch {
	case !classifyLabels[r.Label]:
		return fmt.Sprintf("label %q is not commitment|meeting|other", clampToken(r.Label))
	case !usableanswer.ConfidenceInRange(r.Confidence):
		return fmt.Sprintf("confidence %v is outside [0,1]", r.Confidence)
	}
	return ""
}

func (r classifyResult) answeredID() string { return r.ID }

func (r classifyResult) answering(id string) classifyResult { r.ID = id; return r }

// classifyIDs is the refs one batch asks about, in the order it sends them.
// The schema lets the model name them and the validator requires an answer
// for each.
func classifyIDs(batch []unlabeledMessage) []string {
	return capturelabel.Refs(batch).All()
}

// classifySchema is the generation-time shape guardrail (§2.8).
func classifySchema(requested []string) json.RawMessage {
	return schema.Must(schema.Object(
		map[string]schema.Node{
			"results": schema.Array(schema.Object(
				map[string]schema.Node{
					"id":                    requestedIDNode(requested),
					"label":                 schema.Enum("commitment", "meeting", capturekind.Other),
					extractionConfidenceKey: schema.Number(),
					// Optional, because an outbound message has no reply verdict
					// to give and a schema demanding one would push the model to
					// invent a judgement about our own mail. Spelled as null
					// rather than left out of required: the strict profile
					// refuses an object with an unrequired property.
					"reply": schema.Optional(schema.Enum("positive", "negative", "neutral")),
				},
				"id", "label", extractionConfidenceKey, "reply",
			)),
		},
		"results",
	))
}

func indexByID(batch []unlabeledMessage) map[string]unlabeledMessage {
	out := make(map[string]unlabeledMessage, len(batch))
	for _, m := range batch {
		out[m.ID.String()] = m
	}
	return out
}

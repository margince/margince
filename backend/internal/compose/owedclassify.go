// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// A missing reply alone cannot distinguish a request from a receipt.
// Only a confirmed request can drive a personal reminder.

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

	"github.com/margince/margince/backend/internal/compose/owedverdict"
	"github.com/margince/margince/backend/internal/compose/usableanswer"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

const (
	// owedBatchSize is how many messages one call judges. Ten, like the
	// capture-label pass: the same bodies, the same truncation, the same
	// light-tier window.
	owedBatchSize = 10
	// owedReadGroup is how many backlog messages one read returns for several
	// batches. The read walks the waiting queue, and the walk costs the same
	// whatever its limit, so one read per batch repeats it.
	// Five batches, not the whole budget: a message made private after the read
	// must not still go to a model many minutes later.
	owedReadGroup = 5 * owedBatchSize
	// owedBodyLimit truncates each body for the prompt.
	owedBodyLimit = 1500
	// owedPriorBodyLimit truncates OUR earlier message in the thread, which
	// rides along as context.
	//
	// Shorter than the judged body on purpose. It is there to say what the
	// customer is answering, not to be judged itself, and reusing 1500 would
	// double a full batch to some thirty thousand characters — which crowds the
	// small-local window this task's ladder starts on, for context that only has
	// to carry the gist.
	owedPriorBodyLimit = 600
	// owedRestaleCap bounds the re-judge sweep per workspace per pass,
	// separately from the new-mail cap. Two budgets because they are two
	// populations: new mail must never wait behind a sweep of history.
	owedRestaleCap = 200
	// Weak solo answers stay reviewable without claiming Focus priority.
	owedConfidenceFloor = 0.7
)

// owedVerdicts is the closed set the validator admits, derived from the store's
// own constants rather than retyped: the column has a CHECK constraint on these
// two words, and a third spelling here would be a verdict the database refuses
// after the model call has already been paid for.
var owedVerdicts = map[string]bool{
	activities.OwedVerdictAsksUs:    true,
	activities.OwedVerdictInformsUs: true,
}

// OwedClassifier drives the verdict pass for one workspace at a time.
//
// The column belongs to activities; this engine reads and writes it only
// through that store, like the capture-label engine beside it.
type OwedClassifier struct {
	pool  *pgxpool.Pool
	store *activities.Store
	// caps answers how many new messages one run may judge per workspace: the
	// admin's setting. A shared counter would let one backlog starve the rest.
	caps  *capture.PassCaps
	brain completer
	log   *slog.Logger
	// now bounds the backlog read at an instant, and is a field so a test can
	// pin it: the candidates are the WAITING queue's, whose own horizon and
	// staleness rules are measured from this moment.
	now func() time.Time
}

// NewOwedClassifier builds the engine over the pool and one model lane.
//
// The own-domain seam is bound here because the backlog is the WAITING QUEUE
// narrowed to unjudged rows, and that queue excludes a colleague's message.
// Unbound, the pass would spend model calls judging internal mail the queue
// would never show anybody.
func NewOwedClassifier(pool *pgxpool.Pool, brain completer, now func() time.Time, log *slog.Logger) *OwedClassifier {
	if now == nil {
		now = time.Now
	}
	db := InstallationDB(pool)
	return &OwedClassifier{
		pool: pool,
		store: activities.NewStore(db).WithOwnDomains(
			ownDomainReader{store: capture.NewOwnDomainStore(db)}).WithRecordZone(installationZoneTx).WithWorkingHours(workingHoursResolver(pool)),
		caps:  capture.NewPassCaps(db),
		brain: brain,
		log:   log,
		now:   now,
	}
}

// installationZoneTx is the zone the installation's calendar days end in.
func installationZoneTx(ctx context.Context, tx pgx.Tx) (*time.Location, error) {
	return identity.ZoneAppliedTx(ctx, tx)
}

// owedCandidate is one backlog row as the prompt sees it.
type owedCandidate = activities.OwedCandidate

// The JSON keys the schema declares and the payload decodes.
//
// Named rather than typed twice, because a schema key that stops matching its
// struct tag decodes to a zero value — and a zero verdict then fails the
// validator as "not asks_us|informs_us", which is a confusing way to learn that
// a key was renamed in one place and not the other.
const (
	owedResultsKey = "results"
	owedVerdictKey = "verdict"
)

// owedResult is one model verdict.
type owedResult struct {
	ID         string            `json:"id"`
	Verdict    string            `json:"verdict"` // owedVerdictKey
	Ask        string            `json:"ask"`     // owedverdict.AskKey
	Confidence schema.Confidence `json:"confidence"`
}

type owedPayload struct {
	Results []owedResult `json:"results"` // owedResultsKey
}

// RunWorkspace judges up to cap backlog messages in the installation's workspace.
//
// A budget stop, or no provider bound, ends the pass cleanly: what is judged is
// committed and the rest is simply still unjudged, which the next cycle reads
// again. Only infrastructure faults return an error.
func (c *OwedClassifier) RunWorkspace(ctx context.Context, maxVerdicts int) error {
	if err := c.store.CaptureEmailRequests(ctx, c.now()); err != nil {
		return err
	}
	if err := c.judgeWorkspace(ctx, maxVerdicts); err != nil {
		return err
	}
	return c.store.CaptureEmailRequests(ctx, c.now())
}

// judgeWorkspace judges new mail first, then re-judges what older rules decided.
//
// THE ORDER IS A RULE, not an accident of statement order. The two populations
// have separate budgets and separate reads precisely so that a sweep of history
// can never delay a customer who wrote this morning: on the deploy that moves
// the prompt, every judged row in the installation is stale at once, and a
// single shared bound would spend the whole pass on them.
func (c *OwedClassifier) judgeWorkspace(ctx context.Context, maxVerdicts int) error {
	if c.brain == nil {
		return nil
	}
	if maxVerdicts <= 0 {
		var err error
		if maxVerdicts, err = c.caps.OwedClassify(ctx); err != nil {
			return err
		}
	}
	if err := c.drain(ctx, maxVerdicts, owedReadGroup, "backlog", func(limit int) ([]owedCandidate, time.Time, error) {
		return c.store.ForOwedReads().OwedBacklog(ctx, owedverdict.Ruleset, c.now(), limit, owedBodyLimit, owedPriorBodyLimit)
	}, c.judgeStillOffered); err != nil {
		return err
	}
	return c.drain(ctx, owedRestaleCap, owedBatchSize, "re-judge", func(limit int) ([]owedCandidate, time.Time, error) {
		return c.store.ForOwedReads().OwedRestale(ctx, owedverdict.Ruleset, limit, owedBodyLimit, owedPriorBodyLimit)
	}, c.judgeBatch)
}

// drain judges one population until it is empty, its budget is spent, or it
// stops making progress. `what` names it in the log.
//
// One read returns up to `group` messages, judged in batches of owedBatchSize
// before the next read. A message judged, declined or left unsure is stamped, so
// the next read does not offer it again. sweepCalls still bounds the calls,
// because a declined batch splits into one call per message.
func (c *OwedClassifier) drain(ctx context.Context, maxVerdicts, group int, what string, next func(limit int) ([]owedCandidate, time.Time, error), judge func(context.Context, []owedCandidate, time.Time, *sweepCalls) (int, error)) error {
	judged := 0
	calls := newSweepCalls(maxVerdicts, owedBatchSize)
	for judged < maxVerdicts && calls.remain() {
		// The instant this group was read, on the database's clock. The write
		// compares against it, so a slow call cannot overwrite a verdict reached
		// while it was thinking.
		messages, readAt, err := next(min(group, maxVerdicts-judged))
		if err != nil {
			return fmt.Errorf("owed classify: reading %s: %w", what, err)
		}
		if len(messages) == 0 {
			return nil
		}
		for start := 0; start < len(messages) && judged < maxVerdicts && calls.remain(); start += owedBatchSize {
			n, err := judge(ctx, messages[start:min(start+owedBatchSize, len(messages))], readAt, calls)
			judged += n
			if sweepPaused(err) {
				c.log.InfoContext(ctx, "owed classify: stopping the pass",
					"population", what, "judged", judged, "reason", err)
				return nil
			}
			if err != nil {
				return fmt.Errorf("owed classify: draining %s: %w", what, err)
			}
			if n == 0 {
				// Nothing was judged or stamped, so the same rows would be read
				// again. They wait for the next cycle.
				c.log.InfoContext(ctx, "owed classify: batch made no progress, moving on",
					"population", what)
				return nil
			}
		}
	}
	return nil
}

// The same assessment serves both the workspace writer and the repair pass.
type owedPredictionSink struct {
	assessed func(owedCandidate)
	accept   func(context.Context, owedCandidate, owedResult) (bool, error)
	decline  func(context.Context, owedCandidate, error) (bool, error)
	unsure   func(context.Context, owedCandidate) (bool, error)
}

// judgeStillOffered judges the batch minus any message the backlog no longer
// offers or whose text or context changed since the read. A batch is read with
// its group, so a message can have become private or been edited by the time its
// turn comes. The message shown as our last one can also have changed.
//
// A dropped message counts as progress. That keeps a batch dropped whole from
// reading as one that stalled.
func (c *OwedClassifier) judgeStillOffered(ctx context.Context, batch []owedCandidate, readAt time.Time, calls *sweepCalls) (int, error) {
	asked := make([]ids.UUID, len(batch))
	for i, m := range batch {
		asked[i] = m.ID
	}
	offered, err := c.store.ForOwedReads().OwedStillOffered(ctx, owedverdict.Ruleset, c.now(), asked)
	if err != nil {
		return 0, fmt.Errorf("owed classify: rechecking a batch: %w", err)
	}
	kept := slices.DeleteFunc(slices.Clone(batch), func(m owedCandidate) bool {
		now, ok := offered[m.ID]
		var prior activities.PriorOutbound
		if m.PriorOutbound != nil {
			prior = *m.PriorOutbound
		}
		return !ok || now.Version != m.Version || now.Prior != prior.ID || now.PriorVersion != prior.Version
	})
	if len(kept) == 0 {
		return len(batch), nil
	}
	n, err := c.judgeBatch(ctx, kept, readAt, calls)
	return n + len(batch) - len(kept), err
}

// judgeBatch sends the model only messages with words of their own. One that is
// only a quote or a forward asks nothing of us: it is stamped declined, unjudged.
func (c *OwedClassifier) judgeBatch(ctx context.Context, batch []owedCandidate, readAt time.Time, calls *sweepCalls) (int, error) {
	worded := make([]owedCandidate, 0, len(batch))
	for _, msg := range batch {
		if msg.Body != "" {
			worded = append(worded, msg)
			continue
		}
		if _, err := c.store.MarkOwedVerdictDeclined(ctx, msg.ID, owedverdict.Ruleset, msg.Version); err != nil {
			return 0, err
		}
	}
	if len(worded) == 0 {
		return len(batch), nil
	}
	judged, err := c.predictBatch(ctx, worded, calls, owedPredictionSink{
		accept: func(ctx context.Context, msg owedCandidate, result owedResult) (bool, error) {
			ask := owedverdict.VerbatimAsk(result.Verdict, result.Ask, msg.Body)
			return c.store.SetOwedVerdictAsked(ctx, msg.ID, result.Verdict, owedverdict.Ruleset, readAt, ask)
		},
		decline: func(ctx context.Context, msg owedCandidate, cause error) (bool, error) {
			recorded, err := c.store.MarkOwedVerdictDeclined(ctx, msg.ID, owedverdict.Ruleset, msg.Version)
			if err != nil {
				return false, err
			}
			c.log.WarnContext(ctx, "owed classify: the models declined one message, which stays unjudged", "activity_id", msg.ID, "recorded", recorded, "err", cause)
			return recorded, nil
		},
		unsure: func(ctx context.Context, msg owedCandidate) (bool, error) {
			return c.store.MarkOwedVerdictDeclined(ctx, msg.ID, owedverdict.Ruleset, msg.Version)
		},
	})
	return judged + len(batch) - len(worded), err
}

func (c *OwedClassifier) predictBatch(ctx context.Context, batch []owedCandidate, calls *sweepCalls, sink owedPredictionSink) (int, error) {
	solo := func(msg owedCandidate) (bool, error) { return c.predictOne(ctx, msg, sink) }
	if len(batch) <= 1 {
		return sweepEach(calls, batch, solo)
	}
	if !calls.take() {
		return 0, nil
	}
	verdicts, err := c.ask(ctx, batch)
	if declinedByTheModels(err) {
		return sweepEach(calls, batch, solo)
	}
	if err != nil {
		return 0, err
	}
	if sink.assessed != nil {
		for _, msg := range batch {
			sink.assessed(msg)
		}
	}
	return settleBatch(calls, batch, verdicts,
		func(msg owedCandidate) string { return msg.ID.String() },
		func(msg owedCandidate, v owedResult) (bool, error) { return sink.accept(ctx, msg, v) }, solo)
}

func (r owedResult) confident() bool { return r.Confidence >= owedConfidenceFloor }

// predictOne is one solo call and the one sink callback its outcome takes.
func (c *OwedClassifier) predictOne(ctx context.Context, msg owedCandidate, sink owedPredictionSink) (bool, error) {
	solo, err := c.ask(ctx, []owedCandidate{msg})
	if declinedByTheModels(err) {
		return sink.decline(ctx, msg, err)
	}
	if err != nil {
		return false, err
	}
	if sink.assessed != nil {
		sink.assessed(msg)
	}
	if len(solo) != 1 || !solo[0].confident() {
		return sink.unsure(ctx, msg)
	}
	return sink.accept(ctx, msg, solo[0])
}

// owedSite is the contract site this request is built for. A unit may
// override its system text, so the request names it.
const owedSite = "owed"

// owedRequest builds the ONE model call that judges one batch.
//
// A pure function of the batch, so the certification lane issues the request
// that SHIPS rather than a re-creation of it — a copy certifies a copy.
//
// One fence for the whole call, wrapping each message in its own span. The
// prompt carries several senders at once and none of them has seen the nonce,
// so no message can close its own span and reach the text of another sender's
// mail to have it judged.
//
//promptlang:exempt the reply is a closed set of verdict enum values keyed by id, plus an ask copied verbatim from the mail; owedverdict.VerbatimAsk drops any ask that is not a span of it, so a language instruction could only make a quote stop matching.
//promptvoice:exempt the reply is verdict enum values and a verbatim span of the sender's mail, never a sentence the model writes.
func owedRequest(batch []owedCandidate) model.Request {
	fence := promptfence.New()
	return model.Request{
		Site:           owedSite,
		System:         owedverdict.SystemFor(fence),
		Messages:       []model.Message{{Role: chatRoleUser, Content: owedverdict.Prompt(fence, batch)}},
		MaxTokens:      ai.ReasoningOutputMaxTokens,
		ResponseSchema: owedSchema(owedIDs(batch)),
		SecretStripper: ai.NewSecretStripper(),
		Subjects:       model.AboutActivities(owedActivityIDs(batch)...),
	}
}

// ask makes one structured call for the given messages.
func (c *OwedClassifier) ask(ctx context.Context, batch []owedCandidate) ([]owedResult, error) {
	resp, err := ai.Ask(ctx, c.brain, owedRequest(batch), owedShapeValid(batch))
	if err != nil {
		return nil, err
	}
	var payload owedPayload
	if err := json.Unmarshal([]byte(ai.Unfence(resp.Text)), &payload); err != nil {
		return nil, fmt.Errorf("owed classify: unparseable model output: %w", err)
	}
	if msg := validateOwedPayload(payload, batch); msg != "" {
		return nil, fmt.Errorf("owed classify: %s", msg)
	}
	return resolveOwedResults(payload, batch), nil
}

// owedShapeValid is the deterministic hard floor beneath the response schema:
// every requested id exactly once, ids verbatim, verdicts in the closed set.
func owedShapeValid(batch []owedCandidate) ai.Validator {
	return func(text string) error {
		var payload owedPayload
		if err := json.Unmarshal([]byte(ai.Unfence(text)), &payload); err != nil {
			return fmt.Errorf("output is not the required JSON shape: %w", err)
		}
		if msg := validateOwedPayload(payload, batch); msg != "" {
			return errors.New(msg)
		}
		return nil
	}
}

// validateOwedPayload names the first batch-fidelity violation, or "" when the
// payload is exact.
func validateOwedPayload(payload owedPayload, batch []owedCandidate) string {
	if msg := checkBatchFidelity(payload.Results, owedIDs(batch)); msg != "" {
		return msg
	}
	// The vocabulary is this site's own, so it is checked here rather than in
	// the shared contract: "is this a verdict" and "is this a label" are
	// different questions, and an error naming the wrong closed set sends a
	// reader to the wrong prompt.
	return ""
}

// usable is whether the answer names a verdict of this site and a confidence in
// [0,1]. An answer that does not is dropped and its message asked again alone.
func (r owedResult) usable() bool { return r.fault() == "" }

// fault says what makes the answer unusable, or "" when it is usable.
func (r owedResult) fault() string {
	switch {
	case !owedVerdicts[r.Verdict]:
		return fmt.Sprintf("verdict %q is not asks_us|informs_us", clampToken(r.Verdict))
	case !usableanswer.ConfidenceInRange(r.Confidence):
		return fmt.Sprintf("confidence %v is outside [0,1]", r.Confidence)
	}
	return ""
}

// resolveOwedResults reads the payload back to activity ids and drops the
// results that are not usable.
func resolveOwedResults(payload owedPayload, batch []owedCandidate) []owedResult {
	return resolveBatchRefs(usableanswer.Keep(payload.Results, owedResult.usable), owedverdict.Refs(batch))
}

func (r owedResult) answeredID() string { return r.ID }

func (r owedResult) answering(id string) owedResult { r.ID = id; return r }

// owedIDs is the refs one batch asks about: what the schema lets the model
// name and what the validator requires it to answer.
func owedIDs(batch []owedCandidate) []string {
	return owedverdict.Refs(batch).All()
}

// owedSchema is the generation-time shape guardrail.
func owedSchema(requested []string) json.RawMessage {
	return schema.Must(schema.Object(
		map[string]schema.Node{
			owedResultsKey: schema.Array(schema.Object(
				map[string]schema.Node{
					"id":                    requestedIDNode(requested),
					owedVerdictKey:          schema.Enum(activities.OwedVerdictAsksUs, activities.OwedVerdictInformsUs),
					owedverdict.AskKey:      schema.String(),
					extractionConfidenceKey: schema.Number(),
				},
				"id", owedVerdictKey, owedverdict.AskKey, extractionConfidenceKey)),
		},
		owedResultsKey))
}

func owedActivityIDs(batch []owedCandidate) []ids.UUID {
	out := make([]ids.UUID, len(batch))
	for i, c := range batch {
		out[i] = c.ID
	}
	return out
}

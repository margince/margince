// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// homeLoopCase is the agent loop case of a Home review. The site check walks
// its correction outcome too. So a change to how corrections count stales only
// the Home records.
type homeLoopCase struct {
	*agentLoopCase
	widget bool
}

func (c *homeLoopCase) Evaluate(trace aitasks.Trace) aitasks.Outcome {
	if c.widget {
		return c.gradeHome(runner.Result{Final: sellerday.CandidateAnswer(trace.Output)})
	}
	return c.agentLoopCase.Evaluate(trace)
}

// EvaluateRecovery is the grader the certification run calls. A widget answer has
// no loop to replay, so it carries no recovery measure.
func (c *homeLoopCase) EvaluateRecovery(trace aitasks.Trace) (aitasks.Outcome, *aitasks.LoopRecoveryMeasure) {
	if c.widget {
		return c.Evaluate(trace), nil
	}
	return c.agentLoopCase.EvaluateRecovery(trace)
}

// CorrectionOutcome replays a recorded Home run and says how its correction turn
// ended. The grade does not read it.
func (c *homeLoopCase) CorrectionOutcome(trace aitasks.Trace) aitasks.Correction {
	if c.widget {
		return aitasks.Correction{}
	}
	var recorded agentLoopRun
	if json.Unmarshal([]byte(trace.Output), &recorded) != nil {
		return aitasks.Correction{}
	}
	job, next := c.runJob(), 0
	watch := &correctionWatch{replay: agentLoopReplay{replies: recorded.Replies, next: &next}, pending: job.HomeDraft.Pending}
	res, err := runner.New(c.tools, watch).Run(context.Background(), job)
	ended := aitasks.Correction{Outcome: aitasks.CorrectionGaveUp, Requested: watch.requested}
	// A run can end with refused decisions before it asks: its last attempt went
	// to a broken reply. The recording keeps reply text only, so a live run its
	// output budget stopped replays as a request it never sent.
	switch completed := err == nil && res.Outcome == runner.OutcomeCompleted; {
	case !watch.asked && (completed || !job.HomeDraft.Pending()):
		ended.Outcome = aitasks.CorrectionNone
	case completed:
		ended.Outcome = aitasks.CorrectionCorrected
	}
	return ended
}

// correctionWatch notes whether the loop sent the correction prompt: the runner
// sends it only while the draft still holds refused decisions. It counts the
// draft's own validation events, as production stores them.
type correctionWatch struct {
	replay    agentLoopReplay
	pending   func() bool
	asked     bool
	requested map[string]int
}

func (w *correctionWatch) Complete(ctx context.Context, req model.Request) (model.Response, runner.Meta, error) {
	w.asked = w.asked || w.pending()
	resp, meta, err := w.replay.Complete(ctx, req)
	meta.RecordValidation = w.record
	return resp, meta, err
}

func (w *correctionWatch) record(_ int, events []homereview.Validation) {
	for _, event := range events {
		if event.Outcome != "requested" {
			continue
		}
		if w.requested == nil {
			w.requested = map[string]int{}
		}
		w.requested[event.Rule]++
	}
}

func (w *correctionWatch) PromptWindow() int { return w.replay.PromptWindow() }

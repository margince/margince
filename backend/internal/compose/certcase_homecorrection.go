// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// homeLoopCase is the agent loop case of a Home review. The site check walks
// its correction outcome too. So a change to how corrections count stales only
// the Home records.
type homeLoopCase struct{ *agentLoopCase }

func (c *homeLoopCase) Evaluate(trace aitasks.Trace) aitasks.Outcome {
	return c.agentLoopCase.Evaluate(trace)
}

// CorrectionOutcome replays a recorded Home run and says how its correction turn
// ended. The grade does not read it.
func (c *homeLoopCase) CorrectionOutcome(trace aitasks.Trace) string {
	var recorded agentLoopRun
	if json.Unmarshal([]byte(trace.Output), &recorded) != nil {
		return ""
	}
	job, next := c.runJob(), 0
	watch := &correctionWatch{replay: agentLoopReplay{replies: recorded.Replies, next: &next}, pending: job.HomeDraft.Pending}
	res, err := runner.New(c.tools, watch).Run(context.Background(), job)
	// A run can end with refused decisions before it asks: its last attempt went
	// to a broken reply. The recording keeps reply text only, so a live run its
	// output budget stopped replays as a request it never sent.
	switch completed := err == nil && res.Outcome == runner.OutcomeCompleted; {
	case !watch.asked && (completed || !job.HomeDraft.Pending()):
		return aitasks.CorrectionNone
	case completed:
		return aitasks.CorrectionCorrected
	default:
		return aitasks.CorrectionGaveUp
	}
}

// correctionWatch notes whether the loop sent the correction prompt: the runner
// sends it only while the draft still holds refused decisions.
type correctionWatch struct {
	replay  agentLoopReplay
	pending func() bool
	asked   bool
}

func (w *correctionWatch) Complete(ctx context.Context, req model.Request) (model.Response, runner.Meta, error) {
	w.asked = w.asked || w.pending()
	return w.replay.Complete(ctx, req)
}

func (w *correctionWatch) PromptWindow() int { return w.replay.PromptWindow() }

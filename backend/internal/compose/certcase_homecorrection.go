// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
)

// CorrectionOutcome replays a recorded Home run and says how it ended its correction
// turn. The loop asks again only after it refused an answer, so a second answer
// means the first was refused. It is apart from Evaluate, so the grade and the
// site-check stamp stay as they are. Off Home it reports nothing.
func (c *agentLoopCase) CorrectionOutcome(trace aitasks.Trace) string {
	var recorded agentLoopRun
	if c.job.Home == nil || json.Unmarshal([]byte(trace.Output), &recorded) != nil {
		return ""
	}
	next := 0
	res, err := runner.New(c.tools, agentLoopReplay{replies: recorded.Replies, next: &next}).Run(context.Background(), c.job)
	if err != nil {
		return ""
	}
	// Each read has a trace step of its own; every other call was an answer.
	answers := res.StepsUsed - len(res.Steps)
	switch completed := res.Outcome == runner.OutcomeCompleted; {
	case completed && answers > 1:
		return aitasks.CorrectionCorrected
	case !completed && answers > 0:
		return aitasks.CorrectionGaveUp
	default:
		return aitasks.CorrectionNone
	}
}

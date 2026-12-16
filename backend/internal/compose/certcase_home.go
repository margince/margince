// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

type homeCases struct{}

func (homeCases) Site() aitasks.Site {
	return aitasks.Site{Task: ai.TaskHomeReview, Variant: homeReviewSpec().Name, Kind: ai.SiteKindAgentLoop}
}

//nolint:ireturn // The certification harness runs each site through PreparedCase.
func (homeCases) Prepare(fixture, expected json.RawMessage) (aitasks.PreparedCase, error) {
	var f struct {
		Clock time.Time             `json:"clock"`
		Facts []homereview.Fact     `json:"facts"`
		Tools []agentLoopToolAnswer `json:"tools"`
	}
	var want string
	if json.Unmarshal(fixture, &f) != nil || f.Clock.IsZero() || len(f.Facts) == 0 || json.Unmarshal(expected, &want) != nil {
		return nil, errors.New("supply a clock, facts and expected first action")
	}
	review, err := homereview.Prepare(homereview.Input{Reader: "seller", Day: f.Clock.Format(time.DateOnly), Revision: "fixture", Facts: f.Facts, Check: func(ctx context.Context) error { return ctx.Err() }}, f.Clock)
	if err != nil {
		return nil, err
	}
	return &agentLoopCase{job: homeJob(review, "en"), tools: agentLoopToolSurface{answers: f.Tools}, expected: want}, nil
}

func (c *agentLoopCase) gradeHome(res runner.Result) aitasks.Outcome {
	answer, err := c.job.Home.Accept(res.Final)
	if err != nil || answer.First != c.expected || answer.Partial {
		return aitasks.Outcome{Result: aitasks.OutcomeInvalid, Detail: "wrong priority or incomplete evidence"}
	}
	return aitasks.Outcome{Result: aitasks.OutcomeAccepted, Detail: "first action and open commitments verified"}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package siterank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// Cases measures whether the model prefers company evidence over unrelated links.
type Cases struct{}

// Site binds ranking to the same route as the profile it informs.
func (Cases) Site() aitasks.Site {
	return aitasks.Site{Task: ai.TaskSiteExtract, Variant: "url_rank", Kind: ai.SiteKindOneShot}
}

type rankingCase struct {
	list  shortlist
	first int
}

// Prepare rejects an expected URL that the model cannot select.
//
//nolint:ireturn // Each site supplies its own prepared case.
func (Cases) Prepare(fixture, expected json.RawMessage) (aitasks.PreparedCase, error) {
	var urls []string
	var want string
	if err := json.Unmarshal(fixture, &urls); err != nil || len(urls) < 2 {
		return nil, errors.New("url_rank needs at least two URLs")
	}
	if err := json.Unmarshal(expected, &want); err != nil {
		return nil, fmt.Errorf("url_rank expected URL: %w", err)
	}
	list := candidates(urls[0], urls, 1)
	first := slices.Index(urls, want)
	if !slices.Contains(list.positions, first) {
		return nil, errors.New("expected URL is absent from the shortlist")
	}
	return &rankingCase{list: list, first: first}, nil
}

func (c *rankingCase) Run(ctx context.Context, brain aitasks.Completer) (aitasks.Trace, error) {
	req := request(c.list.rows)
	resp, err := brain.Complete(ctx, req)
	return aitasks.Trace{Requests: []model.Request{req}, Output: resp.Text}, err
}

func (c *rankingCase) Evaluate(trace aitasks.Trace) aitasks.Outcome {
	order := c.list.picks(trace.Output)
	if len(order) == 0 {
		return aitasks.Outcome{Result: aitasks.OutcomeInvalid, Detail: "no listed URL selected"}
	}
	if order[0] != c.first {
		return aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "first choice missed the company overview"}
	}
	return aitasks.Outcome{Result: aitasks.OutcomeAccepted}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const retriedVariant = "widget_retried"

func retriedSite() aitasks.Site {
	return aitasks.Site{Task: ai.TaskSummarize, Variant: retriedVariant, Kind: ai.SiteKindOneShot}
}

// retriedCases stands for a site whose output records a reply its validator
// refused next to the reply it accepted, as the agent loop's does.
type retriedCases struct{}

func (retriedCases) Site() aitasks.Site { return retriedSite() }

func (retriedCases) Prepare(json.RawMessage, json.RawMessage) (aitasks.PreparedCase, error) {
	return retriedCase{}, nil
}

type retriedCase struct{}

const refusedWidgetReply = "a refused first reply"

func (retriedCase) Run(ctx context.Context, completer aitasks.Completer) (aitasks.Trace, error) {
	req := model.Request{
		System:    "Describe the widget in one sentence.",
		Messages:  []model.Message{{Role: roleUser, Content: "subject: widget"}},
		MaxTokens: 1024,
	}
	trace := aitasks.Trace{Requests: []model.Request{req}}
	resp, err := completer.Complete(ctx, req)
	if err != nil {
		return trace, err
	}
	output, err := json.Marshal(map[string]string{"refused": refusedWidgetReply, "accepted": resp.Text})
	trace.Output = string(output)
	return trace, err
}

func (retriedCase) Evaluate(aitasks.Trace) aitasks.Outcome {
	return aitasks.Outcome{Result: aitasks.OutcomeAccepted}
}

func (retriedCase) JudgedOutput(output string) (string, error) {
	var recorded map[string]string
	if err := json.Unmarshal([]byte(output), &recorded); err != nil {
		return "", err
	}
	return recorded["accepted"], nil
}

func TestTheJudgeReadsOnlyTheReplyTheCaseAccepted(t *testing.T) {
	candidateFake := ai.NewFakeClient().Script("the widget is blue and durable")
	judgeFake := ai.NewFakeClient().Script(opinionsOf(90, 1)...)
	census := aitasks.NewRegistry()
	census.Register(retriedSite())
	census.BindCase(retriedSite(), retriedCases{})

	sc := testScenarioOnSite("basic", retriedVariant, wideBands)
	if _, err := certifyTask(t.Context(), ai.TaskSummarize, []Scenario{sc}, census,
		ai.ProviderConfig{Provider: ai.ProviderFake, Model: "candidate"},
		ai.ProviderConfig{Provider: ai.ProviderFake, Model: "judge"}, ai.ProfileEUHosted, 1, quietLogger(), &certifyHooks{
			candidateOpts: []ai.LocalOption{ai.WithFakeClient(candidateFake)},
			judgeOpts:     []ai.LocalOption{ai.WithFakeClient(judgeFake)},
			maxRuns:       1,
		}); err != nil {
		t.Fatalf("certifyTask: %v", err)
	}

	judgeCalls := judgeFake.Calls()
	if len(judgeCalls) != 1 {
		t.Fatalf("the judge was called %d times, want one", len(judgeCalls))
	}
	payload := string(judgeCalls[0].Payload)
	if strings.Contains(payload, refusedWidgetReply) {
		t.Fatalf("the judge was shown a reply the validator refused:\n%s", payload)
	}
	if !strings.Contains(payload, "the widget is blue and durable") {
		t.Fatalf("the judge was never shown the accepted reply:\n%s", payload)
	}
}

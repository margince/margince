// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type mailProvider struct {
	choice           string
	confidence       float64
	asked, escalated int
	first            string
	timeout          bool
}

func (p *mailProvider) Decide(_ context.Context, q decision.Request) (decision.Response, error) {
	p.asked++
	if p.timeout {
		return decision.Response{}, context.DeadlineExceeded
	}
	if len(q.Questions) != 1 || strings.Contains(string(q.State), "never-export") {
		return decision.Response{}, context.Canceled
	}
	return decision.Response{InputTokens: 500, Answers: map[string]decision.Answer{decisionQuestionKey: {Choice: p.choice, Confidence: p.confidence}}}, nil
}

func (p *mailProvider) Complete(_ context.Context, q model.Request) (model.Response, error) {
	p.escalated++
	if _, ok := promptfence.MarkerIn(q.System); !ok || len(q.Messages) != 1 {
		return model.Response{}, context.Canceled
	}
	r := recordedRequest()
	if p.escalated == 1 {
		switch p.first {
		case "length":
			r.FinishReason = "length"
		case "malformed":
			r.Text = "{}"
		}
	}
	return r, nil
}

func TestMailRoute(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	source := activities.MailSnapshot{
		Evidence: activities.MailEvidence{
			At: now, Digest: "never-export", BodyState: "complete", DocumentState: "none", Origin: "human",
			Role: storekit.MailRoleProof{Role: "direct", Since: now}, Authored: "Please review.",
		},
		Admission: activities.CommitmentAdmissionEvidence{OccurredAt: now, ContextAssessed: true},
	}
	for _, tc := range []struct {
		name, choice, stop string
		cheap, strong      int
	}{
		{"direct", "work", "accepted", 1, 0},
		{"escalate", "request", "accepted", 1, 1},
		{"malformed", "uncertain", "accepted", 1, 2},
		{"length", "promise", "accepted", 1, 2},
		{"off_enum", "invalid", "malformed", 2, 0},
		{"timeout", "work", "timeout", 1, 0},
		{"blocked", "work", "blocked", 0, 0},
		{"unpriced", "work", "deferred", 0, 0},
		{"unavailable", "work", "incomplete", 0, 0},
		{"no_strong", "uncertain", "blocked", 1, 0},
		{"notice", "automation", "deterministic", 0, 0},
		{"reuse", "work", "reuse", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := source
			p := &mailProvider{choice: tc.choice, first: tc.name, confidence: 0.99, timeout: tc.name == "timeout"}
			sheet := ai.SeedModelRates(now)
			switch tc.name {
			case "unpriced":
				sheet = nil
			case "unavailable":
				s.Evidence.BodyState = "partial"
			case "notice":
				s.Evidence.Origin = "machine"
				s.Evidence.Wrapper = "automation"
				s.Evidence.Authored = ""
			case "reuse":
				s.Version = 1
				s.Decision = activities.MailAssessment{Work: "work", Origin: "machine", Fresh: true}
			}
			r := mailRoute{
				run: ai.NewMailRun(100000, now, sheet), cheap: mailStage{"gemini_decision", "gemini-decision-2"}, strong: mailStage{"gemini", "gemini-4-hydrogen"},
				decide: p, complete: p, floor: 0.95, permit: func(_ context.Context, _ mailStage, stage, _ string) bool {
					return tc.name != "blocked" && (tc.name != "no_strong" || stage != "strong")
				},
			}
			got := r.assess(t.Context(), s, now)
			if got.Stop != tc.stop || p.asked != tc.cheap || p.escalated != tc.strong || r.run.Spend().Calls != tc.cheap+tc.strong {
				t.Fatalf("result %+v, spend %+v", got, r.run.Spend())
			}
			if tc.strong > 0 && got.Assessment.Suggestions.Requests != 1 {
				t.Fatal("explicit request lost")
			}
			if tc.name == "timeout" && r.run.Spend().Unknown != 1 {
				t.Fatal("unknown billed as zero")
			}
			if tc.cheap > 0 {
				r.assess(t.Context(), s, now)
				if p.asked != tc.cheap {
					t.Fatal("duplicate dispatch")
				}
			}
		})
	}
}

func TestMailRouteCase(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	s := activities.MailSnapshot{
		Evidence: activities.MailEvidence{
			At: now, Digest: "demo", BodyState: "complete", DocumentState: "none", Origin: "human",
			Role: storekit.MailRoleProof{Role: "direct", Since: now}, Authored: "Please review.",
		},
		Admission: activities.CommitmentAdmissionEvidence{OccurredAt: now, ContextAssessed: true},
	}
	c := RecordedMailCase{At: now, PriceDate: now, Snapshot: s, Provider: "gemini_decision", Model: "gemini-decision-2", Floor: .95, Choice: "request", Confidence: .98, InputTokens: 500, ExpectedWork: "work", Requests: 1}
	resp := recordedRequest()
	c.Strong = []model.Response{resp}
	got, err := GradeRecordedMail(c)
	if err != nil || got.Result != aitasks.OutcomeAccepted || got.Spend.Calls != 2 {
		t.Fatalf("owner case %v %+v", err, got)
	}
	c.Requests = 0
	if got, err := GradeRecordedMail(c); err != nil || got.Result != aitasks.OutcomeWrongAnswer {
		t.Fatal("wrong actor count accepted")
	}
}

func recordedRequest() model.Response {
	return model.Response{
		InputTokens: 1000, OutputTokens: 100, ReasoningTokens: 30, CachedTokens: 100, FinishReason: "stop",
		Text: `{"choice":"request","confidence":0.99,"acts":[{"Kind":"request","Actor":"counterparty","Target":"owner","Clause":"Please review.","Condition":"unconditional","State":"open"}]}`,
	}
}

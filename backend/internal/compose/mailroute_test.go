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
	limits           []int
	choice, action   string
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
	if p.first == "protected_context" && !strings.Contains(string(q.State), "Earlier /#/book/proposal-") {
		return decision.Response{}, context.Canceled
	}
	if len(q.Questions) != 2 || strings.Contains(string(q.State), "never-export") {
		return decision.Response{}, context.Canceled
	}
	answers := map[string]decision.Answer{decisionQuestionKey: {Choice: p.choice, Confidence: p.confidence}, mailActionKey: {Choice: p.action, Confidence: p.confidence}}
	if p.first == "missing_action" {
		delete(answers, mailActionKey)
	}
	if p.first == "wrong_key" {
		answers["bogus"] = answers[mailActionKey]
		delete(answers, mailActionKey)
	}
	if p.first == "bad_action" {
		answers[mailActionKey] = decision.Answer{Choice: "other", Confidence: .99}
	}
	if p.first == "unclear_action" {
		answers[mailActionKey] = decision.Answer{Choice: mailActionNo, Confidence: .4}
	}
	tokens := 500
	if p.first == "missing_usage" {
		tokens = 0
	}
	return decision.Response{InputTokens: tokens, Answers: answers}, nil
}

func (p *mailProvider) Complete(_ context.Context, q model.Request) (model.Response, error) {
	p.escalated++
	p.limits = append(p.limits, q.MaxTokens)
	if _, ok := promptfence.MarkerIn(q.System); !ok || len(q.Messages) != 1 || q.SecretStripper == nil || q.ThinkingLevel != "low" || strings.Contains(q.Messages[0].Content, "never-export") {
		return model.Response{}, context.Canceled
	}
	r := recordedRequest()
	if p.escalated == 1 {
		switch p.first {
		case "missed_request":
			r.Text = strings.Replace(r.Text, "Please review.", "Please review the order.", 1)
		case "gemini_stop":
			r.FinishReason = "STOP"
		case "filtered":
			r.FinishReason = "SAFETY"
		case "wrong_model":
			r.ServedModel = "another-model"
		case "weak_work":
			r.Text = `{"choice":"work","confidence":0.4,"acts":[]}`
		case "weak_spam":
			r.Text = `{"choice":"spam","confidence":0.4,"acts":[]}`
		case "unclear_actor":
			r.Text = `{"choice":"uncertain","confidence":0.4,"acts":[]}`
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
		{"missing_usage", "work", mailFailed, 1, 0},
		{"protected_context", "request", "accepted", 1, 1},
		{"escalate", "request", "accepted", 1, 1},
		{"missed_request", "work", mailAccepted, 1, 1},
		{"gemini_stop", "request", mailAccepted, 1, 1},
		{"filtered", "request", mailRefused, 1, 1},
		{"wrong_model", "request", mailRefused, 1, 1},
		{"malformed", "uncertain", "accepted", 1, 2},
		{"length", "promise", "accepted", 1, 2},
		{"missing_action", "work", "malformed", 2, 0},
		{"bad_action", "work", "malformed", 2, 0},
		{"unclear_action", "work", "accepted", 1, 1},
		{"unclear_actor", "request", "accepted", 1, 1},
		{"weak_spam", "request", mailUncertain, 1, 1},
		{"weak_work", "request", mailAccepted, 1, 1},
		{"excerpt", "work", "accepted", 1, 0},
		{"excerpt_noise", "noise", "incomplete", 1, 0},
		{"off_enum", "invalid", "malformed", 2, 0},
		{"timeout", "work", "timeout", 1, 0},
		{"blocked", "work", "blocked", 0, 0},
		{"wrong_key", "work", "malformed", 2, 0},
		{"unpriced", "work", "deferred", 0, 0},
		{"attached", "work", "accepted", 1, 0},
		{"attached_notice", "automation", "incomplete", 1, 0},
		{"attached_request", "request", "accepted", 1, 0},
		{"unavailable", "work", "incomplete", 0, 0},
		{"no_strong", "uncertain", "blocked", 1, 0},
		{"notice", "automation", "deterministic", 0, 0},
		{"reuse", "work", "reuse", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := source
			p := &mailProvider{action: mailActionNo, choice: tc.choice, first: tc.name, confidence: 0.99, timeout: tc.name == "timeout"}
			if tc.choice == mailRequest || tc.choice == mailPromise {
				p.choice = "work"
				p.action = mailActionYes
			}
			sheet := ai.SeedModelRates(now)
			switch tc.name {
			case "missed_request":
				s.Evidence.Subject = "Order contract"
				s.Evidence.Authored = "Please review the order."
			case "excerpt", "excerpt_noise":
				s.Evidence.BodyState = "incomplete"
				s.Evidence.Excerpt = true
			case "protected_context":
				s.Evidence.Subject = "Review /#/book/manage-never-export"
				s.Evidence.Authored += "\nhttps://example.test/#/book/manage-never-export"
				s.Evidence.Prior = []activities.MailTurn{{Text: "Earlier /#/book/proposal-never-export"}}
				s.Evidence.Tasks = []activities.MailTaskFact{{Subject: "Open https://app.hellosign.com/t/never-export"}}
			case "blocked":
				s.Evidence.Subject = "Re: Contract"
				s.Evidence.Prior = []activities.MailTurn{{Text: "Proposal"}}
			case "unpriced":
				sheet = nil
			case "attached", "attached_notice", "attached_request":
				s.Evidence.DocumentState = "unread"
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
			for _, limit := range p.limits {
				if limit != 2048 {
					t.Fatalf("strong mail must allow for reasoning on every attempt, got %d tokens", limit)
				}
			}
			if got.Stop != tc.stop || p.asked != tc.cheap || p.escalated != tc.strong || r.run.Spend().Calls != tc.cheap+tc.strong {
				t.Fatalf("result %+v, spend %+v", got, r.run.Spend())
			}
			if s.Evidence.PartialMail() || tc.name == "unclear_actor" || tc.name == "weak_work" {
				if got.Assessment.Suggestions.Requests+got.Assessment.Suggestions.Promises != 0 || (tc.stop == mailAccepted && (got.Assessment.Work != "work" || got.Assessment.Suggestions.Unresolved != 1)) {
					t.Fatalf("unread files: %+v", got)
				}
			} else if tc.stop == mailAccepted && tc.strong > 0 && got.Assessment.Suggestions.Requests != 1 {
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
	c := RecordedMailCase{At: now, PriceDate: now, Snapshot: s, Provider: "gemini_decision", Model: "gemini-decision-2", Floor: .95, Choice: "work", Action: mailActionYes, ActionConfidence: .98, Confidence: .98, InputTokens: 500, ExpectedWork: "work", Requests: 1}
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
	c.Snapshot.Evidence.DocumentState = "unread"
	got, err = GradeRecordedMail(c)
	if err != nil || got.Result != aitasks.OutcomeInvalid || got.Assessment.Work != "work" || got.Assessment.Suggestions.Unresolved != 1 {
		t.Fatalf("an unverified obligation cannot pass as no action: %v %+v", err, got)
	}
}

func recordedRequest() model.Response {
	return model.Response{
		InputTokens: 1000, OutputTokens: 100, ReasoningTokens: 30, CachedTokens: 100, FinishReason: "stop",
		Text: `{"choice":"request","confidence":0.99,"acts":[{"Kind":"request","Actor":"counterparty","Target":"owner","Clause":"Please review.","Condition":"unconditional","State":"open"}]}`,
	}
}

func TestMailStateKeepsLateRequestWithinEncodedBudget(t *testing.T) {
	e := activities.MailEvidence{Subject: "Contract", Authored: strings.Repeat("<", 2390) + "Sign?", Prior: []activities.MailTurn{{Text: strings.Repeat(">", 512)}}, Tasks: []activities.MailTaskFact{{Subject: "Call buyer"}}}
	state, err := mailState(t.Context(), &e)
	if err != nil || len(state) > mailStateBytes || !e.Excerpt || !strings.Contains(string(state), "Sign?") || !strings.Contains(string(state), "ContextCut") {
		t.Fatalf("budget %d %v", len(state), err)
	}
	e = activities.MailEvidence{Authored: "Thanks.", Prior: []activities.MailTurn{{Text: "Noted."}}, Tasks: []activities.MailTaskFact{{Subject: "Send proposal"}}}
	state, err = mailState(t.Context(), &e)
	if err != nil || !strings.Contains(string(state), "Send proposal") || !strings.Contains(string(state), "Noted.") || e.Excerpt {
		t.Fatal("older open work displaced by recent reply")
	}
}

func TestMailStateDropsOldestTurnsBeforeRecentContext(t *testing.T) {
	e := activities.MailEvidence{Authored: "Yes.", Prior: []activities.MailTurn{{Text: "Latest", Direction: "inbound"}}}
	for range 8 {
		e.Prior = append(e.Prior, activities.MailTurn{Text: strings.Repeat("<", 512)})
	}
	e.Prior = append(e.Prior, activities.MailTurn{Text: "Oldest"})
	state, err := mailState(t.Context(), &e)
	if err != nil || len(state) > mailStateBytes || !strings.Contains(string(state), "Latest") || strings.Contains(string(state), "Oldest") || !strings.Contains(string(state), "ContextCut") || e.Excerpt || len(e.Prior) != 10 {
		t.Fatalf("history budget %d %v", len(state), err)
	}
}

func TestMailRouteKeepsOfflineWorkOpenForActionReview(t *testing.T) {
	now := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	source := activities.MailSnapshot{
		Evidence: activities.MailEvidence{
			Digest: "revision", At: now, BodyState: "complete", DocumentState: "none", Origin: "human",
			Role: storekit.MailRoleProof{Role: "direct", Since: now}, Subject: "Order contract", Authored: "Please review the order.",
		},
	}
	got := (&mailRoute{}).assess(t.Context(), source, now)
	if got.Stop != "disabled" || got.Assessment.Work != "work" || got.Assessment.Suggestions != (activities.MailSuggestions{Unresolved: 1}) {
		t.Fatalf("offline decision finalized an action: %+v", got)
	}
	source.Version = 1
	source.Decision = activities.MailAssessment{Work: "personal", Origin: "human", Fresh: true}
	if got := (&mailRoute{}).assess(t.Context(), source, now); !got.Reused || got.Assessment.Work != "personal" {
		t.Fatal("local evidence replaced a correction")
	}
}

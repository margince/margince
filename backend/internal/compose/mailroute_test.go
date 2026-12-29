// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type mailProvider struct {
	choice, action string
	confidence     float64
	first          string
}

func (p mailProvider) recordedAnswer() decision.Response {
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
	return decision.Response{InputTokens: tokens, Answers: answers}
}

func (p mailProvider) review() model.Response {
	r := recordedRequest()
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
	return r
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
		{"direct", "work", "accepted", 1, 1},
		{"missing_usage", "work", mailFailed, 1, 0},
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
		{"blocked", "work", "blocked", 0, 0},
		{"wrong_key", "work", "malformed", 2, 0},
		{"unpriced", "work", "deferred", 0, 0},
		{"attached", "work", "accepted", 1, 0},
		{"attached_notice", "automation", "incomplete", 1, 0},
		{"attached_request", "request", "accepted", 1, 0},
		{"unavailable", "work", "incomplete", 0, 0},
		{"no_strong", "uncertain", "transport", 1, 1},
		{"notice", "automation", "deterministic", 0, 0},
		{"reuse", "work", "reuse", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := source
			p := &mailProvider{action: mailActionNo, choice: tc.choice, first: tc.name, confidence: 0.99}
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
			r := mailReplay{run: ai.NewMailRun(100000, now, sheet), cheap: mailStage{"gemini_decision", "gemini-decision-2"}, floor: .95, answer: p.recordedAnswer(), reviews: []model.Response{p.review(), recordedRequest()}}
			if tc.name == "blocked" {
				r.cheap.Provider = "unsupported"
			}
			if tc.name == "no_strong" {
				r.reviews = nil
			}
			got := r.assess(s, now)
			spend := r.run.Spend()
			if got.Stop != tc.stop || spend.Calls != tc.cheap+tc.strong || len(r.reviews) != 2-tc.strong && tc.name != "no_strong" {
				t.Fatalf("result %+v, spend %+v", got, spend)
			}
			if s.Evidence.PartialMail() || tc.name == "unclear_actor" || tc.name == "weak_work" {
				if got.Assessment.Suggestions.Requests+got.Assessment.Suggestions.Promises != 0 || (tc.stop == mailAccepted && (got.Assessment.Work != "work" || got.Assessment.Suggestions.Unresolved != 1)) {
					t.Fatalf("unread files: %+v", got)
				}
			} else if tc.stop == mailAccepted && tc.strong > 0 && got.Assessment.Suggestions.Requests != 1 {
				t.Fatal("explicit request lost")
			}
			if (tc.name == "missing_usage" || tc.name == "no_strong") && spend.Unknown != 1 {
				t.Fatal("unknown billed as zero")
			}
			if tc.cheap > 0 {
				r.assess(s, now)
				if r.run.Spend().Calls != spend.Calls {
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

func TestOwnerMailBoundsOnlyTheCurrentMessage(t *testing.T) {
	e := activities.MailEvidence{Subject: "Review /#/book/manage-never-export", Authored: "Please review.\nhttps://example.test/#/book/manage-never-export", Prior: []activities.MailTurn{{Text: "never-export"}}, Tasks: []activities.MailTaskFact{{Subject: "never-export"}}, Quoted: "Earlier https://example.test/#/book/manage-never-export and more context."}
	input := ownerEvidence(e)
	for _, stage := range []maileval.OwnerStage{maileval.DecisionStage, maileval.ContextStage} {
		state, err := input.state(t.Context(), stage)
		if err != nil || strings.Contains(string(state), "never-export") || !strings.Contains(string(state), "Please review.") {
			t.Fatalf("unsafe evidence for %s: %v", stage, err)
		}
	}
	e.Authored = strings.Repeat("<", 2390) + "Sign?"
	if _, err := ownerEvidence(e).state(t.Context(), maileval.DecisionStage); !errors.Is(err, errUnsafeMail) {
		t.Fatal("oversize encoded evidence escaped")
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
	got := localMail(source, now)
	if got.Stop != mailDisabled || got.Assessment.Work != mailUnresolved || got.Assessment.Suggestions != (activities.MailSuggestions{}) {
		t.Fatalf("offline decision finalized an action: %+v", got)
	}
	source.Version = 1
	source.Decision = activities.MailAssessment{Work: "personal", Origin: "human", Fresh: true}
	if got := localMail(source, now); got.Stop != "reuse" || got.Assessment.Work != "personal" {
		t.Fatal("local evidence replaced a correction")
	}
}

// Mail clients render a tel: link in a signature as percent-encoded text. The
// scrub must remove it, or the encoded payload reads as an identifier and the
// whole message is withheld from the models.
func TestASignaturePhoneLinkLeavesTheMessageSendable(t *testing.T) {
	e := activities.MailEvidence{Subject: "Checkout review", Authored: "Could we talk this week?\nMinh\nMobile: 0900 000 111 <+84%20900%20000%20111>"}
	for _, stage := range []maileval.OwnerStage{maileval.DecisionStage, maileval.ContextStage} {
		state, err := ownerEvidence(e).state(t.Context(), stage)
		if err != nil || strings.Contains(string(state), "900") || !strings.Contains(string(state), "Could we talk this week?") {
			t.Fatalf("%s: state %s, err %v", stage, state, err)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"maps"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestMailDecisionsRequireBothBindingsAndMeterTheGroupOnce(t *testing.T) {
	reply := answered("parked", .95)
	reply.resp.ServedModel = geminiDecisionTwo
	reply.resp.ServedProvider = providerGeminiDecision
	reply.resp.Answers["other"] = decision.Answer{Choice: "parked", Confidence: .8}
	client := &scriptedDecider{replies: []decisionReply{reply}}
	f := newDecideFixture(t, client, 0)
	q := decision.Request{Model: geminiDecisionTwo, State: triageQuestion.State, Questions: map[string]decision.Question{
		"kind": triageQuestion.Questions["kind"], "other": triageQuestion.Questions["kind"],
	}}
	subjects := &model.Subjects{Activities: []ids.UUID{ids.NewV7()}}
	ask := func() error {
		_, err := f.router.DecideMail(wsContext(t), TaskMailAssessment, "classification", q, subjects)
		return err
	}
	if !errors.Is(ask(), ErrMailNotAttempted) || len(client.calls) != 0 {
		t.Fatal("allowed an unrelated decisions provider")
	}
	b := f.router.binding()
	b.mailErr = nil
	b.mail = &mailClients{decision: &decisionLane{client: client, meta: routeMeta{provider: providerGeminiDecision, model: geminiDecisionTwo}}}
	if !errors.Is(ask(), ErrMailNotAttempted) || len(client.calls) != 0 {
		t.Fatal("charged before a review model was available")
	}
	b.mail.review = b.clients[TierPremium]
	b.mail.meta = map[Tier]routeMeta{TierCheapCloud: {provider: providerGemini, model: gemini38Flash}}
	if err := ask(); err != nil {
		t.Fatal(err)
	}
	if len(client.calls) != 1 || len(f.store.recorded) != 1 || f.store.recorded[0].TokensIn != 400 {
		t.Fatal("missing or duplicate usage")
	}
	q.State = make([]byte, maxDecisionStateBytes+1)
	if err := ask(); !errors.Is(err, ErrMailNotAttempted) || len(client.calls) != 1 {
		t.Fatalf("refused before dispatch: %v", err)
	}
	q.State = triageQuestion.State
	client.replies[0].err = errors.New("provider disconnected")
	if err := ask(); !errors.Is(err, ErrMailDecisionFailed) || errors.Is(err, ErrMailNotAttempted) || len(client.calls) != 2 {
		t.Fatalf("a failed call must read as a failure, never as no decision: %v", err)
	}
	f.router.restrictionsRequired = true
	if err := ask(); !errors.Is(err, ErrSubjectRestricted) || !errors.Is(err, ErrMailNotAttempted) || len(client.calls) != 2 {
		t.Fatal("dispatched without a live restriction check")
	}
}

func TestMailDecisionRejectsIncompleteEvidence(t *testing.T) {
	q := triageQuestion
	q.Model = geminiDecisionTwo
	reply := answered("parked", .95).resp
	reply.ServedModel = geminiDecisionTwo
	if MailVerdict(q, reply) != DecisionAccepted {
		t.Fatal("valid decision refused")
	}
	if mailDecisionVerdict(providerGeminiDecision, q, reply) != DecisionAccepted {
		t.Fatal("refused the bound decision model")
	}
	reply.ServedModel = geminiDecisionTwo + "-20261101"
	if mailDecisionVerdict(providerGeminiDecision, q, reply) != DecisionAccepted {
		t.Fatal("refused a dated version of the bound decision model")
	}
	reply.ServedModel = "different"
	if mailDecisionVerdict(providerGeminiDecision, q, reply) == DecisionAccepted {
		t.Fatal("accepted the wrong decision model")
	}
	reply.ServedModel = ""
	reply.InputTokens = 0
	if MailVerdict(q, reply) == DecisionAccepted {
		t.Fatal("accepted missing usage")
	}
	reply.InputTokens = 5
	reply.Answers["extra"] = decision.Answer{Choice: "other", Confidence: .99}
	if MailVerdict(q, reply) == DecisionAccepted {
		t.Fatal("accepted extra answer")
	}
}

func TestOnlyRequiredMailAnswersCanRefuseTheGroup(t *testing.T) {
	q := triageQuestion
	q.Questions = maps.Clone(q.Questions)
	q.Questions[LayerMember] = decision.Question{Type: decision.Choice, Criteria: map[string]string{"yes": "Applies.", "none": "Does not."}}
	for name, rule := range map[string]*decision.Answer{
		"usable": {Choice: "yes", Confidence: .9}, "missing": nil, "off-list": {Choice: "maybe", Confidence: .9}, "no confidence": {Choice: "yes"},
	} {
		reply := answered("parked", .95).resp
		reply.Answers = maps.Clone(reply.Answers)
		if rule != nil {
			reply.Answers[LayerMember] = *rule
		}
		if got := MailVerdict(q, reply); got != DecisionAccepted {
			t.Errorf("%s optional answer refused the group: %v", name, got)
		}
		if _, kept := reply.Answers[LayerMember]; kept != (rule != nil) {
			t.Errorf("%s: the verdict changed the caller's answers", name)
		}
		reply.Answers["extra"] = decision.Answer{Choice: "other", Confidence: .99}
		if MailVerdict(q, reply) == DecisionAccepted {
			t.Errorf("%s: accepted an answer nobody asked for", name)
		}
	}
	reply := decision.Response{InputTokens: 5, Answers: map[string]decision.Answer{LayerMember: {Choice: "yes", Confidence: .9}}}
	if MailVerdict(q, reply) == DecisionAccepted {
		t.Error("an optional answer stood in for a required one")
	}
}

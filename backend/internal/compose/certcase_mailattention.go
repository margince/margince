// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// RecordedMailCase lets an evaluator replay saved votes without a transport, credentials or a live binding.
type RecordedMailCase struct {
	Snapshot           activities.MailSnapshot
	At, PriceDate      time.Time
	Provider, Model    string
	Floor              float64
	Choice, Action     string
	ActionConfidence   float64
	Confidence         float64
	InputTokens        int
	Strong             []model.Response
	ExpectedWork       string
	Requests, Promises int
}

// MailGrade separates a wrong answer from an invalid response and its cost.
type MailGrade struct {
	Result, Stop string
	Assessment   activities.MailAssessment
	Spend        ai.MailSpend
}
type recordedMail struct{ caseInput RecordedMailCase }

func (r *recordedMail) Decide(_ context.Context, req decision.Request) (decision.Response, error) {
	return decision.Response{ServedModel: req.Model, InputTokens: r.caseInput.InputTokens, Answers: map[string]decision.Answer{
		mailActionKey:       {Choice: r.caseInput.Action, Confidence: r.caseInput.ActionConfidence},
		decisionQuestionKey: {Choice: r.caseInput.Choice, Confidence: r.caseInput.Confidence},
	}}, nil
}

func (r *recordedMail) Complete(_ context.Context, _ model.Request) (model.Response, error) {
	if len(r.caseInput.Strong) == 0 {
		return model.Response{}, errors.New("missing recorded escalation")
	}
	resp := r.caseInput.Strong[0]
	r.caseInput.Strong = r.caseInput.Strong[1:]
	return resp, nil
}

// GradeRecordedMail evaluates saved answers without credentials or network access.
func GradeRecordedMail(in RecordedMailCase) (MailGrade, error) {
	replay := &recordedMail{caseInput: in}
	if in.PriceDate.IsZero() || in.At.IsZero() || !ai.MailStageSupported(in.Provider, in.Model, mailDecisionStage) {
		return MailGrade{}, errors.New("choose a known decision model, message cutoff and price date")
	}
	route := &mailRoute{
		run: ai.NewMailRun(100000, in.PriceDate, ai.SeedModelRates(in.PriceDate)), cheap: mailStage{in.Provider, in.Model},
		strong: mailStage{"gemini", "gemini-4-hydrogen"}, decide: replay, complete: replay, floor: in.Floor,
		permit: func(_ context.Context, _ mailStage, _ string, digest string) bool {
			return digest != "" && digest == in.Snapshot.Evidence.Digest
		},
	}
	outcome := route.assess(context.Background(), in.Snapshot, in.At)
	d := outcome.Assessment
	grade := aitasks.OutcomeAccepted
	if (outcome.Stop != mailAccepted && outcome.Stop != mailLocal) || d.Suggestions.Unresolved > 0 {
		grade = aitasks.OutcomeInvalid
	} else if d.Work != in.ExpectedWork || d.Suggestions.Requests != in.Requests || d.Suggestions.Promises != in.Promises {
		grade = aitasks.OutcomeWrongAnswer
	}
	return MailGrade{Result: grade, Stop: outcome.Stop, Assessment: d, Spend: route.run.Spend()}, nil
}

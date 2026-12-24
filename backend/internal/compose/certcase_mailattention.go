// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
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
	Guidance           *ai.Guidance
	PreferenceAnswers  map[string]decision.Answer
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

// GradeRecordedMail evaluates saved answers without credentials or network access.
func GradeRecordedMail(in RecordedMailCase) (MailGrade, error) {
	if in.PriceDate.IsZero() || in.At.IsZero() || !ai.MailStageSupported(in.Provider, in.Model, mailDecisionStage) {
		return MailGrade{}, errors.New("choose a known decision model, message cutoff and price date")
	}
	guidance := applicableGuidance(in.Snapshot, in.Guidance)
	preference := ""
	if guidance.Active() {
		asked := decision.Request{Questions: map[string]decision.Question{}}
		addPreferenceQuestions(asked, guidance)
		if preferencesAnswered(asked, decision.Response{Answers: in.PreferenceAnswers}) {
			preference = mailPreference(guidance, in.PreferenceAnswers)
		}
	}
	route := mailReplay{
		preference: preference,
		run:        ai.NewMailRun(100000, in.PriceDate, ai.SeedModelRates(in.PriceDate)), cheap: mailStage{in.Provider, in.Model}, floor: in.Floor, reviews: in.Strong,
		answer: decision.Response{InputTokens: in.InputTokens, Answers: map[string]decision.Answer{
			mailActionKey: {Choice: in.Action, Confidence: in.ActionConfidence}, decisionQuestionKey: {Choice: in.Choice, Confidence: in.Confidence},
		}},
	}
	outcome := route.assess(in.Snapshot, in.At)
	d := outcome.Assessment
	grade := aitasks.OutcomeAccepted
	if (outcome.Stop != mailAccepted && outcome.Stop != mailLocal) || d.Suggestions.Unresolved > 0 {
		grade = aitasks.OutcomeInvalid
	} else if d.Work != in.ExpectedWork || d.Suggestions.Requests != in.Requests || d.Suggestions.Promises != in.Promises {
		grade = aitasks.OutcomeWrongAnswer
	}
	return MailGrade{Result: grade, Stop: outcome.Stop, Assessment: d, Spend: route.run.Spend()}, nil
}

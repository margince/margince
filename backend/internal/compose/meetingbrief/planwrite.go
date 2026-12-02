// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// Running the plan's model lane, and falling back field by field.
//
// A field the reply left out is restored from the deterministic plan. A list
// the model answered is kept as written. Padding it put stock questions under
// specific ones.

import (
	"context"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// WritePlan produces the plan. lane may be nil, which is not an error: it is
// the deployment saying this role runs no model.
func WritePlan(
	ctx context.Context, lane Completer, in Input, floor Plan, lang string,
) (Plan, crmcontracts.WrittenBy) {
	if lane == nil {
		return floor, crmcontracts.WrittenByDeterministic
	}
	written, err := writePlanWithModel(ai.WithFloor(ctx), lane, in, floor, lang)
	if err != nil {
		// The declared degrade posture, not a swallowed error. A model that is
		// unavailable, over budget or answering unparseable JSON must not take
		// the preparation down with it: the reader gets the floor, and
		// generated_by tells them which of the two they are reading.
		return floor, crmcontracts.WrittenByDeterministic
	}
	return withPlanFloor(written, floor), crmcontracts.WrittenByModel
}

func writePlanWithModel(
	ctx context.Context, lane Completer, in Input, floor Plan, lang string,
) (Plan, error) {
	reply, err := ai.Ask(ctx, lane, PlanRequest(in, floor, lang), func(text string) error {
		_, err := ParsePlan(text, in, floor)
		return err
	})
	if err != nil {
		return Plan{}, err
	}
	return ParsePlan(reply.Text, in, floor)
}

// withPlanFloor puts back every field the model did not answer.
func withPlanFloor(written, floor Plan) Plan {
	merged := written
	// The type is the floor's; ParsePlan never reads one from a reply. The arc
	// is not asked for: it is a record of what happened.
	merged.Type = floor.Type
	merged.Arc = floor.Arc
	if merged.Objective == nil {
		merged.Objective = floor.Objective
	}
	if merged.Opening == nil {
		merged.Opening = floor.Opening
	}
	if merged.TopRisk == nil {
		merged.TopRisk = floor.TopRisk
	}
	if merged.Intent == nil {
		merged.Intent = floor.Intent
	}
	if len(merged.LikelyAsks) == 0 {
		merged.LikelyAsks = floor.LikelyAsks
	}
	if len(merged.Questions) == 0 {
		merged.Questions = floor.Questions
	}
	if merged.Intent != nil {
		merged.Questions = withoutIntentQuestion(merged.Questions)
	}
	return merged
}

// withoutIntentQuestion drops "what would make this hour worth your time"
// once a request is stated, so the plan does not ask what it already knows.
func withoutIntentQuestion(questions []Question) []Question {
	out := make([]Question, 0, len(questions))
	for _, question := range questions {
		if !question.asksIntent {
			out = append(out, question)
		}
	}
	return out
}

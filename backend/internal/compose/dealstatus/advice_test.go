// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func adviceRow() crmcontracts.HomeDealRow {
	task := openapi_types.UUID(ids.UUID{5})
	return crmcontracts.HomeDealRow{
		State:  crmcontracts.HomeDealRowStateActNow,
		Source: crmcontracts.HomeDealSource{Kind: crmcontracts.HomeDealSourceKindRequest},
		Action: &crmcontracts.HomeDealAction{Kind: crmcontracts.HomeDealActionKindCall, TaskId: &task},
		Due:    &crmcontracts.HomeDealDue{At: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), Owner: crmcontracts.HomeDealDueOwnerBuyer},
	}
}

var adviceReadiness = []Readiness{{ActivityID: ids.UUID{7}, Kind: "invoice_address_asked"}}

func evidence(readiness []Readiness) Evidence {
	return Evidence{SourceID: ids.UUID{2}, Readiness: readiness}
}

func TestTheSameAdviceKeepsItsNameWhenOnlyItsTimesAndWordsMove(t *testing.T) {
	t.Parallel()
	first := AdviceID(adviceRow(), evidence(adviceReadiness))
	later := adviceRow()
	later.Due.At = later.Due.At.Add(72 * time.Hour)
	later.Sentence.Text = "A different day, the same advice."
	again := AdviceID(later, evidence([]Readiness{adviceReadiness[0]}))
	if first == "" || first != again {
		t.Fatalf("a moved time or a new sentence renamed the advice: %q then %q", first, again)
	}
}

func TestAnyChangeToWhatTheAdviceRestsOnGivesItANewName(t *testing.T) {
	t.Parallel()
	base := AdviceID(adviceRow(), evidence(adviceReadiness))
	otherTask := adviceRow()
	otherTask.Action.TaskId = new(openapi_types.UUID(ids.UUID{6}))
	otherAction := adviceRow()
	otherAction.Action.Kind = crmcontracts.HomeDealActionKindEmail
	otherState := adviceRow()
	otherState.State = crmcontracts.HomeDealRowStateSuggested
	otherTurn := adviceRow()
	otherTurn.Due.Owner = crmcontracts.HomeDealDueOwnerMargince
	cases := map[string]string{
		"a different task":              AdviceID(otherTask, evidence(adviceReadiness)),
		"a changed action kind":         AdviceID(otherAction, evidence(adviceReadiness)),
		"a changed state":               AdviceID(otherState, evidence(adviceReadiness)),
		"a different source":            AdviceID(adviceRow(), Evidence{SourceID: ids.UUID{3}, Readiness: adviceReadiness}),
		"a changed turn":                AdviceID(otherTurn, evidence(adviceReadiness)),
		"a changed readiness kind":      AdviceID(adviceRow(), evidence([]Readiness{{ActivityID: ids.UUID{7}, Kind: "start_date_asked"}})),
		"a further piece of readiness":  AdviceID(adviceRow(), evidence(append([]Readiness{{ActivityID: ids.UUID{8}, Kind: "start_date_asked"}}, adviceReadiness...))),
		"the same piece on another msg": AdviceID(adviceRow(), evidence([]Readiness{{ActivityID: ids.UUID{9}, Kind: "invoice_address_asked"}})),
	}
	for name, got := range cases {
		if got == base {
			t.Errorf("%s kept the name of the advice", name)
		}
	}
	reordered := AdviceID(adviceRow(), evidence([]Readiness{adviceReadiness[0]}))
	if reordered != base {
		t.Error("the same evidence renamed the advice")
	}
}

func TestTheMorningDecisionAlsoChangesWithTheWordsAndTimes(t *testing.T) {
	t.Parallel()
	row := adviceRow()
	base := AdviceDecision(row)
	moved := adviceRow()
	moved.Due.At = moved.Due.At.Add(24 * time.Hour)
	reworded := adviceRow()
	reworded.Sentence.Text = "Due today."
	otherAction := adviceRow()
	otherAction.Action.Kind = crmcontracts.HomeDealActionKindEmail
	for name, other := range map[string]crmcontracts.HomeDealRow{"a moved due": moved, "a new sentence": reworded, "another action": otherAction} {
		if AdviceDecision(other) == base {
			t.Errorf("%s kept the decision", name)
		}
	}
}

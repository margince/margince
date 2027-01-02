// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealverdict

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/deals"
)

func TestAMoveAcrossAnUnconfiguredStageNamesIt(t *testing.T) {
	t.Parallel()
	in := moveInput()
	in.Stage = "Proposal"
	if got, _ := BlockingStage(in, contractID); got != "" {
		t.Fatalf("every stage asks for something, yet %q blocks", got)
	}
	in.ExitCriteria = in.ExitCriteria[:1]
	if got, _ := BlockingStage(in, contractID); got != "Negotiation" {
		t.Fatalf("blocking stage = %q, want the skipped Negotiation", got)
	}
	if got, _ := BlockingStage(in, negotiationID); got != "" {
		t.Fatalf("the next stage needs only the deal's own, yet %q blocks", got)
	}
	in.ExitCriteria = nil
	if got, _ := BlockingStage(in, negotiationID); got != "Proposal" {
		t.Fatalf("blocking stage = %q, want the deal's own Proposal", got)
	}
}

// With no move possible the model is not asked for one: no stages, criteria,
// kind or rule, so the other three changes are all it can propose.
func TestTheQuestionLeavesOutAnImpossibleStageMove(t *testing.T) {
	t.Parallel()
	blocked := map[string]func(*Input){
		"no criteria":      func(in *Input) { in.ExitCriteria = nil },
		"only later stage": func(in *Input) { in.ExitCriteria = in.ExitCriteria[1:] },
		"a manual stage": func(in *Input) {
			in.ExitCriteria[0].Kind = string(deals.CriterionDocumentSigned)
		},
	}
	for name, block := range blocked {
		in := moveInput()
		block(&in)
		req := Request(in, "en")
		asked := req.System + req.Messages[0].Content + string(req.ResponseSchema)
		for _, word := range []string{KindMoveStage, "Later stage:", "Exit criterion of", negotiationID} {
			if strings.Contains(asked, word) {
				t.Errorf("%s: the question still holds %q", name, word)
			}
		}
		for _, kind := range []string{KindSetCloseDate, KindSetAmount, KindSetProbability} {
			if !strings.Contains(asked, kind) {
				t.Errorf("%s: the question lost %s", name, kind)
			}
		}
	}
	if req := Request(moveInput(), "en"); !strings.Contains(req.System, KindMoveStage) {
		t.Fatal("a possible move is no longer asked for")
	}
}

func TestOnlyAStageThatAsksForNothingIsRecordedAsLeftOut(t *testing.T) {
	t.Parallel()
	in := moveInput()
	in.Stage = "Proposal"
	in.ExitCriteria = in.ExitCriteria[1:]
	left := LeftOutMove(in, moveState())
	if left == nil || left.Outcome != DroppedNoExitCriteria || left.Change != nil {
		t.Fatalf("left out = %+v, want a dropped move with no change", left)
	}
	if got, _ := BlockingStage(in, left.Action.StageID); got != "Proposal" {
		t.Fatalf("blocking stage = %q, want Proposal", got)
	}
	off := moveState()
	off.SwitchedOn = map[string]bool{}
	manual := moveInput()
	manual.ExitCriteria[0].Kind = string(deals.CriterionRoleIdentified)
	for name, got := range map[string]*Decision{
		"a possible move": LeftOutMove(moveInput(), moveState()),
		"switched off":    LeftOutMove(in, off),
		"a manual stage":  LeftOutMove(manual, moveState()),
	} {
		if got != nil {
			t.Errorf("%s: recorded %+v, want nothing", name, got)
		}
	}
}

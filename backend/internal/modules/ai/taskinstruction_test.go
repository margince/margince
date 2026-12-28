// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

func TestInstructionCheckedRefusesWhatAMemberCannotSave(t *testing.T) {
	for name, in := range map[string]Instruction{
		"too long":        {Text: strings.Repeat("a", InstructionMaxRunes+1)},
		"control chars":   {Text: "a\x00b"},
		"unknown kind":    {CountAsBusiness: []string{"gossip"}},
		"both sides":      {CountAsBusiness: []string{"cold"}, CountAsNotBusiness: []string{"cold"}},
		"unknown not-biz": {CountAsNotBusiness: []string{"gossip"}},
	} {
		if _, err := in.Checked(); err == nil {
			t.Errorf("%s: saved", name)
		} else if _, ok := err.(*values.ParseError); !ok {
			t.Errorf("%s: %T is not a field refusal", name, err)
		}
	}
}

func TestInstructionCheckedNormalises(t *testing.T) {
	got, err := Instruction{Text: "  flag budgets \n", CountAsBusiness: []string{"cold", "social", "cold"}}.Checked()
	if err != nil || got.Text != "flag budgets" || strings.Join(got.CountAsBusiness, ",") != "cold,social" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if blank, err := (Instruction{Text: "  "}).Checked(); err != nil || !blank.Empty() {
		t.Fatal("blank text is a clear")
	}
}

func TestFingerprintFollowsContentAndOrder(t *testing.T) {
	var none *Guidance
	if none.Fingerprint() != CoreConfiguration || NewGuidance(Layer{Source: LayerMember}).Fingerprint() != CoreConfiguration {
		t.Fatal("no layer is core")
	}
	a := NewGuidance(Layer{Source: LayerMember, Instruction: "one"})
	same := NewGuidance(Layer{Source: LayerMember, Instruction: "one"})
	other := NewGuidance(Layer{Source: LayerMember, Instruction: "two"})
	kinds := NewGuidance(Layer{Source: LayerMember, Instruction: "one", CountAsBusiness: []string{"cold"}})
	if a.Fingerprint() != same.Fingerprint() || a.Fingerprint() == other.Fingerprint() || a.Fingerprint() == kinds.Fingerprint() {
		t.Fatal("fingerprint must change with text and kinds and only with them")
	}
	ws := Layer{Source: LayerWorkspace, Instruction: "w"}
	me := Layer{Source: LayerMember, Instruction: "p"}
	if NewGuidance(ws, me).Fingerprint() == NewGuidance(me, ws).Fingerprint() {
		t.Fatal("layer order is part of the configuration")
	}
	if got := strings.Join(NewGuidance(ws, me).Sources(), ","); got != "core,workspace,member" {
		t.Fatalf("sources %s", got)
	}
}

func TestScrubbedDropsALayerTheScrubEmpties(t *testing.T) {
	g := NewGuidance(Layer{Source: LayerMember, Instruction: "secret"})
	if g.Scrubbed(func(string) string { return "" }) != nil {
		t.Fatal("an emptied layer stays")
	}
	if got := g.Scrubbed(strings.ToUpper); got.Layers[0].Instruction != "SECRET" {
		t.Fatal("scrub not applied")
	}
	var none *Guidance
	if none.Scrubbed(strings.ToUpper) != nil {
		t.Fatal("nil stays nil")
	}
}

func TestOnlyTasksWithTheirOwnPlacementTakePersonalInstructions(t *testing.T) {
	for _, task := range []Task{TaskMailAssessment, TaskDraftReply, TaskRewrite} {
		if err := checkMemberTask(task); err != nil {
			t.Errorf("%s refuses instructions: %v", task, err)
		}
	}
	for _, task := range []Task{TaskOfferDraft, Task("deal_verdict")} {
		if checkMemberTask(task) == nil {
			t.Errorf("%s takes instructions", task)
		}
	}
}

func TestGuidanceReportsLayersAndKinds(t *testing.T) {
	var none *Guidance
	text := NewGuidance(Layer{Source: LayerMember, Instruction: "flag budgets"})
	kinds := NewGuidance(Layer{Source: LayerMember, CountAsBusiness: []string{"cold"}})
	if none.Active() || none.HasKinds() || NewGuidance().Active() {
		t.Fatal("core alone is not guidance")
	}
	if !text.Active() || text.HasKinds() || !kinds.Active() || !kinds.HasKinds() {
		t.Fatal("text is active without kinds; kinds are both")
	}
}

func TestGuidanceKindsLetTheLaterLayerWin(t *testing.T) {
	if b, n := (*Guidance)(nil).Kinds(); b != nil || n != nil {
		t.Fatal("core alone names no kinds")
	}
	g := NewGuidance(
		Layer{Source: LayerWorkspace, CountAsBusiness: []string{"cold", "social"}},
		Layer{Source: LayerMember, CountAsNotBusiness: []string{"cold", "marketing"}},
	)
	b, n := g.Kinds()
	if strings.Join(b, ",") != "social" || strings.Join(n, ",") != "marketing,cold" {
		t.Fatalf("business %v, not business %v", b, n)
	}
}

func TestOnlyMailTakesKinds(t *testing.T) {
	in := Instruction{Text: "short", CountAsBusiness: []string{"cold"}}
	if _, err := in.checkedFor(TaskMailAssessment); err != nil {
		t.Fatal(err)
	}
	for _, task := range []Task{TaskDraftReply, TaskRewrite} {
		if _, err := in.checkedFor(task); err == nil {
			t.Errorf("%s saved kinds of mail", task)
		}
		if got, err := (Instruction{Text: " short "}).checkedFor(task); err != nil || got.Text != "short" {
			t.Errorf("%s: text alone must save: %+v %v", task, got, err)
		}
	}
}

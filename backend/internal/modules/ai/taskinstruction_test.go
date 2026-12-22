// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

func TestInstructionCheckedRefusesWhatAPersonCannotSave(t *testing.T) {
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
	if none.Fingerprint() != CoreConfiguration || NewGuidance(Layer{Source: LayerPerson}).Fingerprint() != CoreConfiguration {
		t.Fatal("no layer is core")
	}
	a := NewGuidance(Layer{Source: LayerPerson, Instruction: "one"})
	same := NewGuidance(Layer{Source: LayerPerson, Instruction: "one"})
	other := NewGuidance(Layer{Source: LayerPerson, Instruction: "two"})
	kinds := NewGuidance(Layer{Source: LayerPerson, Instruction: "one", CountAsBusiness: []string{"cold"}})
	if a.Fingerprint() != same.Fingerprint() || a.Fingerprint() == other.Fingerprint() || a.Fingerprint() == kinds.Fingerprint() {
		t.Fatal("fingerprint must change with text and kinds and only with them")
	}
	ws := Layer{Source: LayerWorkspace, Instruction: "w"}
	me := Layer{Source: LayerPerson, Instruction: "p"}
	if NewGuidance(ws, me).Fingerprint() == NewGuidance(me, ws).Fingerprint() {
		t.Fatal("layer order is part of the configuration")
	}
	if got := strings.Join(NewGuidance(ws, me).Sources(), ","); got != "core,workspace,person" {
		t.Fatalf("sources %s", got)
	}
}

func TestScrubbedDropsALayerTheScrubEmpties(t *testing.T) {
	g := NewGuidance(Layer{Source: LayerPerson, Instruction: "secret"})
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

func TestOnlyMailAssessmentTakesPersonalInstructions(t *testing.T) {
	if checkPersonTask(TaskMailAssessment) != nil || checkPersonTask(Task("deal_verdict")) == nil {
		t.Fatal("task gate")
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

import (
	"errors"
	"testing"
)

const homeReason = "The sales team works quotes first"

func TestHomeValidate(t *testing.T) {
	good := Home{Changes: []HomeChange{
		{Action: HomeHide, Section: HomeSectionLeads, Reason: homeReason},
		{Action: HomeMove, Section: HomeSectionOtherWork, After: HomeSectionMeetings, Reason: homeReason},
		{Action: HomeAdd, After: HomeSectionWorkQueue, Export: "QuotesSection", Object: "ext_x_quote", Reason: homeReason},
	}}
	if err := good.Validate("x"); err != nil {
		t.Fatalf("a well-formed Home was refused: %v", err)
	}
	if err := (Home{Replace: &HomeReplacement{Export: "XHome", Object: "ext_x_quote", Reason: homeReason}}).Validate("x"); err != nil {
		t.Fatalf("a well-formed replacement was refused: %v", err)
	}
	hide := HomeChange{Action: HomeHide, Section: HomeSectionLeads, Reason: homeReason}
	add := HomeChange{Action: HomeAdd, Export: "QuotesSection", Object: "ext_x_quote", Reason: homeReason}
	for name, h := range map[string]Home{
		"nothing declared":               {},
		"changes beside replace":         {Changes: []HomeChange{hide}, Replace: &HomeReplacement{Export: "XHome", Object: "ext_x_a", Reason: homeReason}},
		"no reason":                      {Changes: []HomeChange{{Action: HomeHide, Section: HomeSectionLeads}}},
		"unknown section":                {Changes: []HomeChange{{Action: HomeHide, Section: "banner", Reason: homeReason}}},
		"unknown anchor":                 {Changes: []HomeChange{{Action: HomeMove, Section: HomeSectionWin, After: "banner", Reason: homeReason}}},
		"unknown action":                 {Changes: []HomeChange{{Action: "swap", Section: HomeSectionWin, Reason: homeReason}}},
		"a hidden section placed":        {Changes: []HomeChange{{Action: HomeHide, Section: HomeSectionWin, After: HomeSectionLeads, Reason: homeReason}}},
		"move after itself":              {Changes: []HomeChange{{Action: HomeMove, Section: HomeSectionWin, After: HomeSectionWin, Reason: homeReason}}},
		"export on a hide":               {Changes: []HomeChange{{Action: HomeHide, Section: HomeSectionWin, Export: "A", Reason: homeReason}}},
		"add naming a section":           {Changes: []HomeChange{{Action: HomeAdd, Section: HomeSectionWin, Export: "A", Object: "ext_x_a", Reason: homeReason}}},
		"lower-case export":              {Changes: []HomeChange{{Action: HomeAdd, Export: "quotes", Object: "ext_x_a", Reason: homeReason}}},
		"another unit's object":          {Changes: []HomeChange{{Action: HomeAdd, Export: "Quotes", Object: "ext_y_a", Reason: homeReason}}},
		"one section twice":              {Changes: []HomeChange{hide, hide}},
		"one export twice":               {Changes: []HomeChange{add, add}},
		"replacement with a core object": {Replace: &HomeReplacement{Export: "XHome", Object: "deal", Reason: homeReason}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := h.Validate("x"); !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestCheckHomes(t *testing.T) {
	replace := func(export string) Home {
		return Home{Replace: &HomeReplacement{Export: export, Object: "ext_a_x", Reason: homeReason}}
	}
	hide := func(section HomeSection) Home {
		return Home{Changes: []HomeChange{{Action: HomeHide, Section: section, Reason: homeReason}}}
	}
	add := Home{Changes: []HomeChange{{Action: HomeAdd, Export: "Q", Object: "ext_a_x", Reason: homeReason}}}
	if err := CheckHomes(map[Name]Home{"a": replace("AHome"), "b": hide(HomeSectionWin), "c": hide(HomeSectionLeads), "d": add, "e": add}); err != nil {
		t.Fatalf("one replacement and separate sections were refused: %v", err)
	}
	if err := CheckHomes(map[Name]Home{"a": replace("AHome"), "b": replace("BHome")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("two replacements: err = %v, want ErrInvalid", err)
	}
	if err := CheckHomes(map[Name]Home{"a": hide(HomeSectionWin), "b": hide(HomeSectionWin)}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("one section changed by two units: err = %v, want ErrInvalid", err)
	}
}

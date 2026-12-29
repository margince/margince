// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/pkg/extension"
)

func replacingUnit(name extension.Name) extension.Extension {
	return extension.Extension{Name: name, Version: "0.1.0", Home: &extension.Home{Replace: &extension.HomeReplacement{
		Export: "QuotesHome", Object: "ext_" + string(name) + "_quote", Reason: "The team starts from its open quotes",
	}}}
}

func TestPreflightHomesAdmitsOneReplacementOnAGatedObject(t *testing.T) {
	verbs := []extension.Verb{{Unit: "quotes", RbacObject: "ext_quotes_quote"}}
	if err := preflightHomes([]extension.Extension{replacingUnit("quotes")}, verbs); err != nil {
		t.Fatalf("one replacement was refused: %v", err)
	}
}

func TestPreflightHomesRefusesASecondReplacement(t *testing.T) {
	verbs := []extension.Verb{{Unit: "quotes", RbacObject: "ext_quotes_quote"}, {Unit: "plans", RbacObject: "ext_plans_quote"}}
	err := preflightHomes([]extension.Extension{replacingUnit("quotes"), replacingUnit("plans")}, verbs)
	if err == nil || !strings.Contains(err.Error(), "only one unit may replace it") {
		t.Fatalf("err = %v, want the second-replacement refusal", err)
	}
}

func TestPreflightHomesRefusesAnObjectNoOperationGatesOn(t *testing.T) {
	if err := preflightHomes([]extension.Extension{replacingUnit("quotes")}, nil); err == nil || !strings.Contains(err.Error(), "gates on") {
		t.Fatalf("err = %v, want the ungated-object refusal", err)
	}
}

func TestPreflightHomesRefusesAnAddedSectionOnAnUngatedObject(t *testing.T) {
	unit := extension.Extension{Name: "quotes", Version: "0.1.0", Home: &extension.Home{Changes: []extension.HomeChange{
		{Action: extension.HomeAdd, Export: "QuoteList", Object: "ext_quotes_quote", Reason: "Open quotes belong on the first page"},
	}}}
	if err := preflightHomes([]extension.Extension{unit}, nil); err == nil {
		t.Fatal("an added section on an object no operation gates on was admitted")
	}
	if err := preflightHomes([]extension.Extension{unit}, []extension.Verb{{Unit: "quotes", RbacObject: "ext_quotes_quote"}}); err != nil {
		t.Fatalf("a gated added section was refused: %v", err)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	"encoding/json"
	"strings"
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
)

func TestACompanyWithNoDealsSendsEmptyListsNotNull(t *testing.T) {
	open, won := splitWon(nil)
	wire, err := json.Marshal(companiesapi.Company360Deals{Data: open, Won: &won})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"data":[]`, `"won":[]`} {
		if !strings.Contains(string(wire), want) {
			t.Errorf("deals section = %s, want %s", wire, want)
		}
	}
}

func TestWonDealsGoToTheWonListAndTheRestStayOpen(t *testing.T) {
	open, won := splitWon([]companiesapi.Company360Deal{
		{Name: "Open", Status: "open"},
		{Name: "Won", Status: "won"},
	})
	if len(open) != 1 || open[0].Name != "Open" {
		t.Errorf("open = %+v, want only the open deal", open)
	}
	if len(won) != 1 || won[0].Name != "Won" {
		t.Errorf("won = %+v, want only the won deal", won)
	}
}

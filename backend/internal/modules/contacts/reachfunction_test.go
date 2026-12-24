// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
)

// A department wins over a rank. "Head of IT" names whom a rep is introduced
// to, and a rank alone names no function.
func TestAJobTitleNamesTheFunctionItWorksIn(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]commonapi.LinkedInReachFunction{
		"Head of IT":                   commonapi.LinkedInReachFunctionIt,
		"IT-Leiter":                    commonapi.LinkedInReachFunctionIt,
		"Senior Software Engineer":     commonapi.LinkedInReachFunctionIt,
		"CFO":                          commonapi.LinkedInReachFunctionFinance,
		"Leiterin Finanzbuchhaltung":   commonapi.LinkedInReachFunctionFinance,
		"Key Account Manager":          commonapi.LinkedInReachFunctionSales,
		"Vertriebsleiter DACH":         commonapi.LinkedInReachFunctionSales,
		"Marketing Lead":               commonapi.LinkedInReachFunctionMarketing,
		"Head of HR":                   commonapi.LinkedInReachFunctionHr,
		"Personalleiterin":             commonapi.LinkedInReachFunctionHr,
		"Head of People & Culture":     commonapi.LinkedInReachFunctionHr,
		"Strategic Buyer":              commonapi.LinkedInReachFunctionProcurement,
		"Leiter Einkauf":               commonapi.LinkedInReachFunctionProcurement,
		"Chief Operating Officer":      commonapi.LinkedInReachFunctionOperations,
		"Werkleiter":                   commonapi.LinkedInReachFunctionOperations,
		"Managing Director":            commonapi.LinkedInReachFunctionManagement,
		"Geschäftsführerin":            commonapi.LinkedInReachFunctionManagement,
		"Co-Founder & CEO":             commonapi.LinkedInReachFunctionManagement,
		"CEO and Head of Sales":        commonapi.LinkedInReachFunctionSales,
		"Personal Assistant to the MD": "",
		"Director":                     "",
		"Head of":                      "",
		"":                             "",
	} {
		got, ok := reachFunctionOf(title)
		if want == "" {
			if ok {
				t.Errorf("%q names %s, want no function", title, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("%q names %q (found %v), want %s", title, got, ok, want)
		}
	}
}

func TestAFunctionHeldByOneConnectionIsLeftOut(t *testing.T) {
	t.Parallel()
	got := reachFunctionCounts(map[commonapi.LinkedInReachFunction]int{
		commonapi.LinkedInReachFunctionIt:      3,
		commonapi.LinkedInReachFunctionFinance: 2,
		commonapi.LinkedInReachFunctionSales:   2,
		commonapi.LinkedInReachFunctionHr:      1,
	})
	want := []contactsapi.LinkedInReachFunctionCount{
		{Function: commonapi.LinkedInReachFunctionIt, Connections: 3},
		{Function: commonapi.LinkedInReachFunctionFinance, Connections: 2},
		{Function: commonapi.LinkedInReachFunctionSales, Connections: 2},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestATallyCountsEveryConnectionAndOnlyMatchedTitlesAsFunctions(t *testing.T) {
	t.Parallel()
	tally := reachTally{functions: map[commonapi.LinkedInReachFunction]int{}}
	for _, title := range []string{"CIO", "IT Manager", "Director", ""} {
		tally.add(title)
	}
	if tally.connections != 4 {
		t.Errorf("counted %d connections, want 4: a title no function matches is still a connection", tally.connections)
	}
	if tally.functions[commonapi.LinkedInReachFunctionIt] != 2 || len(tally.functions) != 1 {
		t.Errorf("functions are %v, want it: 2 and nothing else", tally.functions)
	}
}

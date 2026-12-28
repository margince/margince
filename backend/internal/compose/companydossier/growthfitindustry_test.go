// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func missingCodes(t *testing.T, in Input) []companiesapi.GrowthFitInput {
	t.Helper()
	got := Completeness(in, assessedAt)
	if got.Missing == nil {
		t.Fatal("missing is nil")
	}
	return *got.Missing
}

// A company that shows an industry is never listed as missing it.
// A column has no age and a site-read row does.
func TestAnIndustryTheCompanyShowsIsNeverListedAsMissing(t *testing.T) {
	fresh := assessedAt.Add(-24 * time.Hour)
	stale := assessedAt.Add(-90 * 24 * time.Hour)
	cases := map[string]struct {
		column       string
		sidecar      []companiesapi.CompanyProfileField
		wantMissing  bool
		wantNoExpiry bool
	}{
		"column only":                  {column: "healthcare", wantNoExpiry: true},
		"sidecar fresh only":           {sidecar: []companiesapi.CompanyProfileField{machineField("industry", "Medical devices", fresh)}},
		"sidecar stale only":           {sidecar: []companiesapi.CompanyProfileField{machineField("industry", "Medical devices", stale)}, wantMissing: true},
		"neither":                      {wantMissing: true},
		"column set and sidecar stale": {column: "healthcare", sidecar: []companiesapi.CompanyProfileField{machineField("industry", "x", stale)}, wantNoExpiry: true},
		"blank column":                 {column: "   ", wantMissing: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := Input{Industry: tc.column, ProfileFields: tc.sidecar}
			counted, staleAt := completenessAt(in, assessedAt)
			missing := slices.Contains(*counted.Missing, companiesapi.GrowthFitInputIndustry)
			if missing != tc.wantMissing {
				t.Errorf("industry missing = %v, want %v (missing: %v)", missing, tc.wantMissing, *counted.Missing)
			}
			if tc.wantNoExpiry && !staleAt.IsZero() {
				t.Errorf("the column gave an expiry %v, want none", staleAt)
			}
		})
	}
}

// A size band the company shows counts as its employees, as its industry
// column counts as its industry. A site-read range still counts without one.
func TestASizeBandTheCompanyShowsIsNeverListedAsMissing(t *testing.T) {
	fresh := assessedAt.Add(-24 * time.Hour)
	stale := assessedAt.Add(-90 * 24 * time.Hour)
	cases := map[string]struct {
		band        string
		facts       []companiesapi.CompanyFact
		wantMissing bool
	}{
		"band only":               {band: "51-200"},
		"fact fresh only":         {facts: []companiesapi.CompanyFact{machineFact("employee_range", "51-200", fresh)}},
		"fact stale only":         {facts: []companiesapi.CompanyFact{machineFact("employee_range", "51-200", stale)}, wantMissing: true},
		"band set and fact stale": {band: "11-50", facts: []companiesapi.CompanyFact{machineFact("employee_range", "x", stale)}},
		"neither":                 {wantMissing: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			counted, _ := completenessAt(Input{SizeBand: tc.band, Facts: tc.facts}, assessedAt)
			missing := slices.Contains(*counted.Missing, companiesapi.GrowthFitInputEmployeeRange)
			if missing != tc.wantMissing {
				t.Errorf("employees missing = %v, want %v (missing: %v)", missing, tc.wantMissing, *counted.Missing)
			}
		})
	}
}

// The wire carries the seven codes in table order.
// A code the client has no wording for is then a contract change, not a drift.
func TestAMissingInputIsSentAsItsCodeAndNotAsEnglish(t *testing.T) {
	got := missingCodes(t, Input{})
	want := []companiesapi.GrowthFitInput{
		companiesapi.GrowthFitInputOfferSummary, companiesapi.GrowthFitInputIcp, companiesapi.GrowthFitInputIndustry,
		companiesapi.GrowthFitInputBuyingCenter, companiesapi.GrowthFitInputBuyingIntents,
		companiesapi.GrowthFitInputEmployeeRange, companiesapi.GrowthFitInputTechnology,
	}
	if !slices.Equal(got, want) {
		t.Errorf("missing = %v, want %v", got, want)
	}
	for _, code := range got {
		if !code.Valid() {
			t.Errorf("%q is no code of the contract", code)
		}
	}
}

func TestEachNextStepIsACode(t *testing.T) {
	below := Assess(Input{}, companiesapi.GrowthFitBandStrong, true, AbstainedNoWriter, assessedAt)
	if below.NextStep != companiesapi.GrowthFitNextStepGatherInputs {
		t.Errorf("below the floor next step = %q, want gather_inputs", below.NextStep)
	}
	unconfirmed := Assess(fourOfSeven(), companiesapi.GrowthFitBandStrong, false, AbstainedNoWriter, assessedAt)
	if unconfirmed.NextStep != companiesapi.GrowthFitNextStepConfirmOffering {
		t.Errorf("unconfirmed next step = %q, want confirm_offering", unconfirmed.NextStep)
	}
	noWriter := Assess(sevenOfSeven(), companiesapi.GrowthFitBandUnknown, true, AbstainedNoWriter, assessedAt)
	if noWriter.NextStep != companiesapi.GrowthFitNextStepConfigureModel {
		t.Errorf("no writer next step = %q, want configure_model", noWriter.NextStep)
	}
	failed := Assess(sevenOfSeven(), companiesapi.GrowthFitBandUnknown, true, AbstainedLaneFailed, assessedAt)
	if failed.NextStep != companiesapi.GrowthFitNextStepRetryLater {
		t.Errorf("failed lane next step = %q, want retry_later", failed.NextStep)
	}
	if got := gatherNextStep(companiesapi.DataCompleteness{}); got != companiesapi.GrowthFitNextStepRecordProfile {
		t.Errorf("nothing named next step = %q, want record_profile", got)
	}
}

func TestTheModelReadsTheColumnIndustryWordedInThePromptLanguage(t *testing.T) {
	in := Input{Industry: "healthcare"}
	for lang, want := range map[textlang.Lang]string{
		textlang.English: "Healthcare", textlang.German: "Gesundheitswesen", textlang.Vietnamese: "Y tế",
	} {
		var sent modelInput
		if err := json.Unmarshal([]byte(encodeInput(in, string(lang))), &sent); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got := sentColumns(sent).Industry; got != want {
			t.Errorf("%s: industry = %q, want %q", lang, got, want)
		}
	}
	var unrepaired modelInput
	if err := json.Unmarshal([]byte(encodeInput(Input{Industry: "Medical devices"}, "en")), &unrepaired); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := sentColumns(unrepaired).Industry; got != "Medical devices" {
		t.Errorf("a value that is no code was sent as %q, want it as stored", got)
	}
	if strings.Contains(encodeInput(Input{}, "en"), `"industry"`) {
		t.Error("an empty industry reached the model input")
	}
}

func TestChangingTheColumnIndustryMovesBothFingerprints(t *testing.T) {
	without := fourOfSeven()
	with := fourOfSeven()
	with.CompanyID = without.CompanyID
	with.Industry = "healthcare"
	offering := Offering{Confirmed: true, Fingerprint: "o"}
	lang := string(textlang.English)

	a, err := growthFitFingerprint(without, "r", offering, lang)
	if err != nil {
		t.Fatal(err)
	}
	b, err := growthFitFingerprint(with, "r", offering, lang)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Error("the growth-fit fingerprint ignored the industry column")
	}
	c, err := Fingerprint(without, "r", lang)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Fingerprint(with, "r", lang)
	if err != nil {
		t.Fatal(err)
	}
	if c == d {
		t.Error("the dossier fingerprint ignored the industry column")
	}
	if encoded, _ := json.Marshal(without); strings.Contains(string(encoded), `"industry":`) {
		t.Errorf("a company without the column hashes an industry key, so its fingerprint moved: %s", encoded)
	}
}

func TestAStoredAssessmentOfTheEnglishSentenceShapeIsNotUsable(t *testing.T) {
	old := storedGrowthFit{Version: 2, Fingerprint: "abc"}
	if old.usable("abc", assessedAt) {
		t.Error("a version 2 payload, holding English labels, was served")
	}
	if old.mayStandIn(true, "abc", assessedAt) {
		t.Error("a version 2 payload stood in for a failed lane")
	}
}

func TestBuildInputCarriesTheCompanyColumnIndustry(t *testing.T) {
	facts := stubFacts{in: Input{Name: "Acme", Industry: " healthcare ", SizeBand: "51-200"}}
	in, err := BuildInput(context.Background(), facts, ids.New[ids.CompanyKind]())
	if err != nil {
		t.Fatalf("BuildInput: %v", err)
	}
	if in.Industry != "healthcare" {
		t.Errorf("industry = %q, want the trimmed column value", in.Industry)
	}
	if in.SizeBand != "51-200" {
		t.Errorf("size band = %q, want the column value", in.SizeBand)
	}
	var sent modelInput
	if err := json.Unmarshal([]byte(encodeInput(in, "en")), &sent); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := sentColumns(sent).SizeBand; got != "51-200" {
		t.Errorf("the model read size band %q, want the column value", got)
	}
}

// sentColumns is the company record the model read, or none.
func sentColumns(sent modelInput) companyColumns {
	if sent.Company == nil {
		return companyColumns{}
	}
	return *sent.Company
}

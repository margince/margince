// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"reflect"
	"slices"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	searchapi "github.com/margince/margince/backend/internal/contracts/search"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The contract says every hit this surface returns carries `authoritative`,
// and a client author reading that writes code with no branch for the other
// three. The field is nullable and null means UNKNOWN — a weaker statement
// than the one the sentence makes — so a hit that arrived without a title, a
// snippet or a tag count must still carry the tier: those are the shapes a
// conditional tag would have missed, and they are the ordinary ones.
func TestEveryHitCarriesTheAuthoritativeTier(t *testing.T) {
	t.Parallel()
	carried := 7
	hits := []Hit{
		{Type: "contact", ID: ids.NewV7(), Title: "Anna Schuster", Snippet: "…", Score: 0.9},
		{Type: "company", ID: ids.NewV7()},
		{Type: "tag", ID: ids.NewV7(), Title: "prospect", CarriedBy: &carried},
		{Type: "activity", ID: ids.NewV7(), EmailSummary: &commonapi.EmailSummary{}},
	}

	for at, result := range wireHits(hits) {
		if result.TrustTier == nil {
			t.Errorf("hit %d (%s) carries no trust tier; null means UNKNOWN, which is not what the contract promises about a native hit",
				at, hits[at].Type)
			continue
		}
		if want := searchapi.SearchResultTrustTierSearchResultTrustTierAuthoritative; *result.TrustTier != want {
			t.Errorf("hit %d (%s) carries tier %q, want %q", at, hits[at].Type, *result.TrustTier, want)
		}
	}
}

// An empty page is a page, and a client reads its `data` as a list rather than
// as a null. The contract declares `data` required, so a nil slice would put
// `"data": null` on the wire against it.
func TestAnEmptyPageRendersAnEmptyListRatherThanNull(t *testing.T) {
	t.Parallel()
	if got := wireHits(nil); got == nil {
		t.Error("an empty page rendered a nil slice, which marshals as null against a required array")
	} else if len(got) != 0 {
		t.Errorf("an empty page rendered %d result(s)", len(got))
	}
}

// The optional members are optional: a hit that has none must not put an empty
// string or a zero where the contract says the member is simply absent.
func TestAHitWithoutOptionalMembersOmitsThem(t *testing.T) {
	t.Parallel()
	results := wireHits([]Hit{{Type: "company", ID: ids.NewV7()}})
	if len(results) != 1 {
		t.Fatalf("one hit rendered %d results", len(results))
	}
	bare := results[0]
	if bare.Title != nil {
		t.Errorf("a hit with no title rendered %q", *bare.Title)
	}
	if bare.Snippet != nil {
		t.Errorf("a hit with no snippet rendered %q", *bare.Snippet)
	}
	if bare.CarriedBy != nil {
		t.Errorf("a non-tag hit rendered a carried-by count of %d", *bare.CarriedBy)
	}
	if bare.EmailSummary != nil {
		t.Error("a non-email hit rendered an email summary")
	}
	if bare.Activity != nil {
		t.Errorf("a company hit rendered activity context %+v", *bare.Activity)
	}
	if bare.IsPartner != nil {
		t.Errorf("a company hit nobody marked rendered is_partner %v, which says the account was "+
			"checked", *bare.IsPartner)
	}
	if bare.WorksAt != nil || bare.LogoUrl != nil {
		t.Errorf("a bare hit rendered works_at %v and logo_url %v", bare.WorksAt, bare.LogoUrl)
	}
}

// The employer a contact was found through, and a company's logo, reach the
// wire as the store found them.
func TestAHitRendersItsEmployerAndLogo(t *testing.T) {
	t.Parallel()
	employer := Employer{CompanyID: ids.NewV7(), CompanyName: "Acme GmbH"}
	logo := "/v1/companies/x/logo?v=1"
	results := wireHits([]Hit{
		{Type: "contact", ID: ids.NewV7(), WorksAt: &employer},
		{Type: "company", ID: ids.NewV7(), LogoURL: &logo},
	})
	if got := results[0].WorksAt; got == nil || ids.UUID(got.CompanyId) != employer.CompanyID || got.CompanyName != employer.CompanyName {
		t.Errorf("the employee rendered works_at %+v, want %+v", got, employer)
	}
	if got := results[1].LogoUrl; got == nil || *got != logo {
		t.Errorf("the company rendered logo_url %v, want %s", got, logo)
	}
}

// An activity hit's kind, date and linked record reach the wire as the store
// found them.
func TestAnActivityHitRendersItsContext(t *testing.T) {
	t.Parallel()
	due, hasTime, done := time.Date(2026, 12, 3, 22, 59, 59, 0, time.UTC), false, false
	want := searchapi.SearchHitActivity{
		Kind:              searchapi.SearchHitActivityKindTask,
		OccurredAt:        time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC),
		OccurredPrecision: commonapi.OccurredPrecisionOccurredPrecisionDay,
		DueAt:             &due, DueHasTime: &hasTime, IsDone: &done,
		DueIntent: &commonapi.IntentTime{WallClock: "2026-12-03T23:59:59", Timezone: "Europe/Berlin"},
		Linked: &searchapi.SearchHitLinkedRecord{
			EntityType: "company", Id: openapi_types.UUID(ids.NewV7()), Name: "Brandt Automotive GmbH",
		},
	}
	results := wireHits([]Hit{{Type: "activity", ID: ids.NewV7(), Activity: &want}})
	if got := results[0].Activity; got == nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("the activity rendered %+v, want %+v", got, want)
	}
}

// The marker is tri-state on the wire, so a literal `false` has to survive the
// render: a company checked and found to carry no programme is a different
// answer from one nobody checked, and omitting the false collapses the two.
func TestACompanyHitRendersTheLiteralPartnerMarker(t *testing.T) {
	t.Parallel()
	partner, notPartner := true, false
	results := wireHits([]Hit{
		{Type: "company", ID: ids.NewV7(), IsPartner: &partner},
		{Type: "company", ID: ids.NewV7(), IsPartner: &notPartner},
	})
	if len(results) != 2 {
		t.Fatalf("two hits rendered %d results", len(results))
	}
	if results[0].IsPartner == nil || !*results[0].IsPartner {
		t.Errorf("a partner account rendered %v", results[0].IsPartner)
	}
	if results[1].IsPartner == nil || *results[1].IsPartner {
		t.Errorf("a checked non-partner rendered %v, want a literal false", results[1].IsPartner)
	}
}

// A grouped page always says which types it cut, even when it cut none; a
// ranked page never does. Absent and empty are different answers, and the
// contract promises the difference.
func TestTypesWithMoreIsPresentOnAGroupedPageAlone(t *testing.T) {
	t.Parallel()
	if ranked := wirePage(Page{Hits: []Hit{{Type: "contact", ID: ids.NewV7()}}}); ranked.TypesWithMore != nil {
		t.Errorf("a ranked page carries types_with_more = %v; it was never grouped", *ranked.TypesWithMore)
	}
	whole := wirePage(Page{TypesWithMore: []string{}})
	if whole.TypesWithMore == nil || len(*whole.TypesWithMore) != 0 {
		t.Errorf("a grouped page with nothing cut rendered %v, want a present, empty list", whole.TypesWithMore)
	}
	cut := wirePage(Page{TypesWithMore: []string{"activity"}})
	if cut.TypesWithMore == nil || len(*cut.TypesWithMore) != 1 ||
		(*cut.TypesWithMore)[0] != "activity" {
		t.Errorf("a grouped page that cut activities rendered %v", cut.TypesWithMore)
	}
}

func TestTypesTimedOutIsPresentOnAGroupedPageAlone(t *testing.T) {
	t.Parallel()
	if ranked := wirePage(Page{}); ranked.TypesTimedOut != nil {
		t.Errorf("a ranked page carries types_timed_out = %v", *ranked.TypesTimedOut)
	}
	if whole := wirePage(Page{TypesTimedOut: []string{}}); whole.TypesTimedOut == nil || len(*whole.TypesTimedOut) != 0 {
		t.Errorf("a grouped page where every type answered rendered %v, want a present, empty list", whole.TypesTimedOut)
	}
	if cut := wirePage(Page{TypesTimedOut: []string{"activity"}}); cut.TypesTimedOut == nil || !slices.Equal(*cut.TypesTimedOut, []string{"activity"}) {
		t.Errorf("a grouped page that lost activities rendered %v", cut.TypesTimedOut)
	}
}

func TestIdentifierEvidenceDoesNotComeFromTheScore(t *testing.T) {
	t.Parallel()
	for _, match := range []*searchapi.SearchResultIdentifierMatch{nil, new(searchapi.SearchResultIdentifierMatchExact), new(searchapi.SearchResultIdentifierMatchPrefix)} {
		for _, score := range []float64{-1, 0, 4, 8, 16, 100} {
			got := wireHits([]Hit{{Type: "contact", ID: ids.NewV7(), Score: score, IdentifierMatch: match}})[0].IdentifierMatch
			if (got == nil) != (match == nil) || (got != nil && *got != *match) {
				t.Fatalf("score %v changed evidence %v to %v", score, match, got)
			}
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// partner_company_id and partner_attribution are one fact stored in two columns,
// and the schema's deal_partner_attribution_pairing CHECK rejects either half
// alone. These tests hold the store to that rule BEFORE the database sees the
// row, because a caller deserves "you left out the partner" rather than a
// constraint violation.

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// attributionMigration declares the pair, read here so the vocabulary this
// package enforces is checked against the vocabulary the table actually admits
// rather than against a second copy of the list. core opens with one baseline
// file holding every table.
const attributionMigration = "../../../migrations/core/0001_baseline.up.sql"

func TestMigrationAdmitsExactlyTheAttributionsTheStoreAccepts(t *testing.T) {
	raw, err := os.ReadFile(attributionMigration)
	if err != nil {
		t.Fatalf("reading the attribution migration: %v", err)
	}
	sql := string(raw)
	for _, v := range []string{attributionSourced, attributionInfluenced} {
		if !strings.Contains(sql, "'"+v+"'") {
			t.Errorf("the store accepts %q but the migration's CHECK does not admit it", v)
		}
	}
	if err := validPartnerAttribution("partner_of"); err == nil {
		t.Error("a value outside the two-word vocabulary was accepted; the CHECK would reject the row")
	}
}

// unreachablePartnerCheck is the seam for a path that must not reach it: every
// case below is refused, or leaves the pair alone, BEFORE the partner is
// resolved. A call here means the refusal moved after the database read it was
// meant to happen instead of.
func unreachablePartnerCheck(t *testing.T) EnsurePartner {
	t.Helper()
	return func(context.Context, pgx.Tx, ids.CompanyID) error {
		t.Error("the partner check ran on a path that never names a valid partner")
		return nil
	}
}

// companyIDPtr builds the id argument a caller supplies when naming a partner.
func companyIDPtr(t *testing.T) *ids.CompanyID {
	t.Helper()
	id := ids.New[ids.CompanyKind]()
	return &id
}

// dealNamingPartner is a stored deal that already carries both halves of the
// pair — the pre-image an update patches against.
func dealNamingPartner(attribution string) commonapi.Deal {
	partner := openapi_types.UUID(ids.New[ids.CompanyKind]().UUID)
	claim := commonapi.DealPartnerAttribution(attribution)
	return commonapi.Deal{PartnerCompanyId: &partner, PartnerAttribution: &claim}
}

// samePartnerRestated is an update that names the partner the deal already
// carries — a no-op on the link, which must not be read as a change of partner.
func samePartnerRestated(attribution string) struct {
	current commonapi.Deal
	in      UpdateDealInput
} {
	current := dealNamingPartner(attribution)
	same := ids.From[ids.CompanyKind](ids.UUID(*current.PartnerCompanyId))
	return struct {
		current commonapi.Deal
		in      UpdateDealInput
	}{current: current, in: UpdateDealInput{PartnerCompanyID: &same}}
}

// What a deal claims about the partner it names, for each way a caller can
// leave the claim unsaid. The link itself goes through auth.EnsureLinkTarget,
// which needs a real transaction — the integration lane covers that half; this
// covers the decision it feeds.
func TestWhatADealClaimsAboutThePartnerItNames(t *testing.T) {
	influenced := attributionInfluenced
	keptPartner := samePartnerRestated(attributionInfluenced)
	for name, tc := range map[string]struct {
		current commonapi.Deal
		in      UpdateDealInput
		want    string
	}{
		"a bare partner link is the sourced motion": {
			current: commonapi.Deal{},
			in:      UpdateDealInput{PartnerCompanyID: companyIDPtr(t)},
			want:    attributionSourced,
		},
		"an explicit claim wins over the default": {
			current: commonapi.Deal{},
			in:      UpdateDealInput{PartnerCompanyID: companyIDPtr(t), PartnerAttribution: &influenced},
			want:    attributionInfluenced,
		},
		// An attribution describes a PARTNER, so it does not follow the deal to
		// whoever is named next: inheriting "influenced" would decide that the
		// new partner earns nothing on the strength of a claim about somebody
		// else.
		"pointing at a DIFFERENT partner starts the claim over": {
			current: dealNamingPartner(attributionInfluenced),
			in:      UpdateDealInput{PartnerCompanyID: companyIDPtr(t)},
			want:    attributionSourced,
		},
		"naming the partner the deal already has keeps its claim": {
			current: keptPartner.current,
			in:      keptPartner.in,
			want:    attributionInfluenced,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := resolvedAttribution(tc.current, tc.in); got != tc.want {
				t.Errorf("attribution = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAttributionWithoutAPartnerIsRefused(t *testing.T) {
	p := storekit.NewPatch()
	sourced := attributionSourced
	in := UpdateDealInput{PartnerAttribution: &sourced}

	err := applyPartnerAttributionPatch(t.Context(), nil, commonapi.Deal{}, in, p, false, unreachablePartnerCheck(t))

	var unpaired *PartnerAttributionUnpairedError
	if !errors.As(err, &unpaired) {
		t.Fatalf("error = %v, want PartnerAttributionUnpairedError — there is no partner to attribute this to", err)
	}
	field, code, _ := unpaired.FieldFault()
	if field != partnerAttributionField || code != "partner_attribution_unpaired" {
		t.Errorf("fault = (%s, %s), want (%s, partner_attribution_unpaired)", field, code, partnerAttributionField)
	}
	if _, set := p.After()[partnerAttributionField]; set {
		t.Error("a refused attribution still reached the patch")
	}
}

func TestAnUnknownAttributionIsRefusedBeforeTheDatabaseSeesIt(t *testing.T) {
	p := storekit.NewPatch()
	bogus := "co_sold"
	// The vocabulary is checked before the link is resolved, so this refusal
	// does not depend on a transaction being present.
	in := UpdateDealInput{PartnerAttribution: &bogus}

	err := applyPartnerAttributionPatch(t.Context(), nil, dealNamingPartner(attributionSourced), in, p, false, unreachablePartnerCheck(t))

	var invalid *PartnerAttributionValueError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want PartnerAttributionValueError", err)
	}
	if _, code, _ := invalid.FieldFault(); code != "partner_attribution_invalid" {
		t.Errorf("code = %s, want partner_attribution_invalid", code)
	}
	if _, set := p.After()[partnerAttributionField]; set {
		t.Error("a refused attribution still reached the patch")
	}
}

func TestTouchingNeitherHalfLeavesThePairAlone(t *testing.T) {
	p := storekit.NewPatch()

	if err := applyPartnerAttributionPatch(t.Context(), nil, dealNamingPartner(attributionSourced), UpdateDealInput{}, p, false, unreachablePartnerCheck(t)); err != nil {
		t.Fatalf("an update naming neither half: %v", err)
	}
	if len(p.After()) != 0 {
		t.Errorf("patch wrote %v; an update that mentions no partner field must not touch the pair", p.After())
	}
}

// A deal can name its partner at birth. The rules are the update path's, minus
// the pre-image: there is no earlier claim for a newborn deal to keep.
func TestWhatANewbornDealClaimsAboutThePartnerItNames(t *testing.T) {
	influenced := attributionInfluenced
	for name, tc := range map[string]struct {
		in   CreateDealInput
		want *string
	}{
		"a bare partner link is the sourced motion": {
			in:   CreateDealInput{Source: "manual", PartnerCompanyID: companyIDPtr(t)},
			want: &[]string{attributionSourced}[0],
		},
		"an explicit claim wins over the default": {
			in:   CreateDealInput{Source: "manual", PartnerCompanyID: companyIDPtr(t), PartnerAttribution: &influenced},
			want: &influenced,
		},
		// The pairing CHECK admits both columns populated or neither, so a deal
		// born without a partner must carry no attribution at all.
		"no partner leaves both halves empty": {
			in:   CreateDealInput{},
			want: nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := birthAttribution(tc.in)
			if err != nil {
				t.Fatalf("birthAttribution: %v", err)
			}
			switch {
			case tc.want == nil && got != nil:
				t.Errorf("attribution = %q, want none — the pair must be empty together", *got)
			case tc.want != nil && got == nil:
				t.Errorf("attribution = none, want %q", *tc.want)
			case tc.want != nil && *got != *tc.want:
				t.Errorf("attribution = %q, want %q", *got, *tc.want)
			}
		})
	}
}

func TestANewbornDealsAttributionWithoutAPartnerIsRefused(t *testing.T) {
	sourced := attributionSourced

	_, err := birthAttribution(CreateDealInput{Source: "manual", PartnerAttribution: &sourced})

	var unpaired *PartnerAttributionUnpairedError
	if !errors.As(err, &unpaired) {
		t.Fatalf("error = %v, want PartnerAttributionUnpairedError — there is no partner to attribute this to", err)
	}
	if field, code, _ := unpaired.FieldFault(); field != partnerAttributionField || code != "partner_attribution_unpaired" {
		t.Errorf("fault = (%s, %s), want (%s, partner_attribution_unpaired)", field, code, partnerAttributionField)
	}
}

func TestANewbornDealsUnknownAttributionIsRefusedBeforeTheDatabaseSeesIt(t *testing.T) {
	bogus := "co_sold"

	_, err := birthAttribution(CreateDealInput{Source: "manual", PartnerCompanyID: companyIDPtr(t), PartnerAttribution: &bogus})

	var invalid *PartnerAttributionValueError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want PartnerAttributionValueError", err)
	}
	if _, code, _ := invalid.FieldFault(); code != "partner_attribution_invalid" {
		t.Errorf("code = %s, want partner_attribution_invalid", code)
	}
}

// The create body's partner fields must reach the store input. They were once
// absent from CreateDealRequest entirely, and because the schema admits extra
// top-level keys the request was accepted with 201 while both fields were
// dropped — a caller told its write had succeeded when the partner was gone.
func TestACreateBodyCarriesItsPartnerThroughToTheStore(t *testing.T) {
	partner := openapi_types.UUID(ids.New[ids.CompanyKind]().UUID)
	claim := dealsapi.CreateDealRequestPartnerAttribution(attributionInfluenced)

	in, err := DealCreationInput(dealsapi.CreateDealRequest{
		Name:               "Northgate rollout",
		PipelineId:         openapi_types.UUID(ids.New[ids.PipelineKind]().UUID),
		StageId:            openapi_types.UUID(ids.New[ids.StageKind]().UUID),
		Source:             "manual",
		PartnerCompanyId:   &partner,
		PartnerAttribution: &claim,
	})
	if err != nil {
		t.Fatalf("dealCreateInput: %v", err)
	}
	if in.PartnerCompanyID == nil {
		t.Fatal("the partner named in the body never reached the store input")
	}
	if ids.UUID(partner) != in.PartnerCompanyID.UUID {
		t.Errorf("partner = %v, want %v", in.PartnerCompanyID.UUID, ids.UUID(partner))
	}
	if in.PartnerAttribution == nil || *in.PartnerAttribution != attributionInfluenced {
		t.Errorf("attribution = %v, want %q", in.PartnerAttribution, attributionInfluenced)
	}
	// The declared fields are consumed by name, so they must not ALSO arrive as
	// custom fields — that is the path that silently dropped them.
	for _, key := range []string{"partner_company_id", partnerAttributionField} {
		if _, stray := in.CustomFields[key]; stray {
			t.Errorf("%s reached CustomFields; a declared field must not fall through to the catalog", key)
		}
	}
}

// A withheld partner takes its attribution with it AND names it: "sourced"
// beside a null partner discloses that some partner sourced the deal, and a
// null nothing names reads as a deal no partner sourced at all.
func TestAWithheldPartnerTakesItsAttributionWithIt(t *testing.T) {
	d := dealNamingPartner(attributionSourced)

	names := auth.MaskedFields(dealSeatMasking(filterPartnerCompanyID), maskObject, false)

	if !slices.Contains(names, partnerAttributionField) {
		t.Errorf("a mask on the partner withholds %v, want the attribution among them", names)
	}
	for _, field := range names {
		withhold, known := dealWithholders[field]
		if !known {
			t.Fatalf("%s is withheld and this module cannot null it", field)
		}
		withhold(&d)
	}
	if d.PartnerAttribution != nil {
		t.Errorf("attribution = %q survived a withheld partner — it discloses that SOME partner sourced the deal", *d.PartnerAttribution)
	}
	if d.PartnerCompanyId != nil {
		t.Error("the partner link survived its own mask")
	}
}

// The clear surface names the pair once. A deal edited back to having no
// partner writes both columns in the same patch, because the CHECK admits no
// row where one half survived the other.
func TestForgettingThePartnerForgetsWhatTheyDid(t *testing.T) {
	p := storekit.NewPatch()
	current := dealNamingPartner(attributionSourced)

	if err := applyPartnerAttributionPatch(t.Context(), nil, current, UpdateDealInput{}, p, true, unreachablePartnerCheck(t)); err != nil {
		t.Fatalf("clearing the partner: %v", err)
	}
	for _, column := range []string{filterPartnerCompanyID, partnerAttributionField} {
		value, set := p.After()[column]
		if !set {
			t.Errorf("%s never reached the patch; the pairing CHECK rejects a row where only one half was forgotten", column)
			continue
		}
		if value != nil {
			t.Errorf("%s = %v, want nil", column, value)
		}
	}
	// The audit image is the only record of what was forgotten once the write
	// lands, so it carries what the row held rather than the nil it now holds.
	if p.Before()[partnerAttributionField] != current.PartnerAttribution {
		t.Errorf("before[%s] = %v, want the claim the row carried", partnerAttributionField, p.Before()[partnerAttributionField])
	}
}

func TestForgettingThePartnerWhileNamingItsClaimIsRefused(t *testing.T) {
	p := storekit.NewPatch()
	sourced := attributionSourced
	in := UpdateDealInput{PartnerAttribution: &sourced}

	err := applyPartnerAttributionPatch(t.Context(), nil, dealNamingPartner(attributionInfluenced), in, p, true, unreachablePartnerCheck(t))

	if _, ok := errors.AsType[*PartnerAttributionUnpairedError](err); !ok {
		t.Fatalf("error = %v, want PartnerAttributionUnpairedError — the request forgets the partner the claim describes", err)
	}
	if len(p.After()) != 0 {
		t.Errorf("patch wrote %v; a refused request must leave the pair alone", p.After())
	}
}

// splitDealClears is what keeps the pair off the single-column path. A list that
// still carried partner_company_id into ApplyClears would set one column and earn a
// constraint violation from the database rather than a decision from the store.
func TestThePairedClearLeavesTheSingleColumnPath(t *testing.T) {
	p := storekit.NewPatch()
	current := dealNamingPartner(attributionSourced)

	rest, partner := splitDealClears(p,
		[]string{"wait_until", filterPartnerCompanyID, filterCompanyID}, current)

	if !partner {
		t.Error("the partner clear was not recognised")
	}
	if len(rest) != 2 || rest[0] != "wait_until" || rest[1] != filterCompanyID {
		t.Errorf("rest = %v, want the two plain columns in order", rest)
	}
	for _, column := range []string{filterPartnerCompanyID, partnerAttributionField} {
		if _, stillGeneric := clearableDealColumns(current)[column]; stillGeneric {
			t.Errorf("%s is in the single-column map; ApplyClears would set one half of the pair", column)
		}
	}
}

// Either name reaches the whole fact. The pairing CHECK admits no row where one
// half survived, so there is no state for one name to mean on its own — and a
// restore reverting a partner-add names both halves as null.
func TestEitherHalfsNameForgetsTheWholePair(t *testing.T) {
	for _, named := range []string{filterPartnerCompanyID, partnerAttributionField} {
		t.Run(named, func(t *testing.T) {
			p := storekit.NewPatch()

			if _, partner := splitDealClears(p, []string{named}, dealNamingPartner(attributionSourced)); !partner {
				t.Fatalf("clearing %s was not recognised as forgetting the partner", named)
			}
			for _, column := range []string{filterPartnerCompanyID, partnerAttributionField} {
				value, set := p.After()[column]
				if !set || value != nil {
					t.Errorf("after[%s] = %v (set=%v), want nil", column, value, set)
				}
			}
		})
	}
}

// A deal without a company is an ordinary deal — the column is nullable and a
// deal is created without one — so the contract's nullable company_id must
// actually be reachable.
func TestADealsCompanyCanBeForgotten(t *testing.T) {
	if _, clearable := clearableDealColumns(commonapi.Deal{})[filterCompanyID]; !clearable {
		t.Error("company_id cannot be cleared; the edit form offers unsetting the company and would earn a 422")
	}
}

// Blanking the recurring figure is not a statement about the partner.
//
// dealClearPairs holds the ARR clear beside the partner pair, and the flag
// splitDealClears returns was raised by ANY pair. It travels to the partner
// writer, which clears both partner columns unconditionally — so a request that
// only asked to unset the ARR destroyed the attribution a commission accrues
// on, silently, on a deal whose partner the caller never mentioned.
func TestClearingTheRecurringFigureLeavesThePartnerAlone(t *testing.T) {
	p := storekit.NewPatch()
	current := dealNamingPartner(attributionSourced)

	rest, partner := splitDealClears(p, []string{"expected_arr_minor"}, current)

	if partner {
		t.Error("clearing the ARR was read as forgetting the partner")
	}
	if len(rest) != 0 {
		t.Errorf("rest = %v, want none — the ARR clear is paired and handled here", rest)
	}
	for _, column := range []string{filterPartnerCompanyID, partnerAttributionField} {
		if value, set := p.After()[column]; set {
			t.Errorf("after[%s] = %v — an ARR clear wrote a partner column", column, value)
		}
	}
	// It still does its own job: the figure goes, and the currency with it,
	// because this deal carries no one-off amount to denominate.
	if value, set := p.After()["expected_arr_minor"]; !set || value != nil {
		t.Errorf("after[expected_arr_minor] = %v (set=%v), want nil", value, set)
	}
}

// The two clears in one request stay independent: naming both forgets the
// partner AND the figure, which is the only reading under which the flag means
// what its name says.
func TestClearingBothTheFigureAndThePartnerDoesEach(t *testing.T) {
	p := storekit.NewPatch()
	current := dealNamingPartner(attributionSourced)

	_, partner := splitDealClears(p, []string{"expected_arr_minor", filterPartnerCompanyID}, current)

	if !partner {
		t.Fatal("naming the partner did not raise the flag")
	}
	for _, column := range []string{filterPartnerCompanyID, partnerAttributionField, "expected_arr_minor"} {
		if value, set := p.After()[column]; !set || value != nil {
			t.Errorf("after[%s] = %v (set=%v), want nil", column, value, set)
		}
	}
}

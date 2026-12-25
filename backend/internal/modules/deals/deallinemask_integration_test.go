// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// maskedSeller may change the deal but not read its amount.
func (e *reviewEnv) maskedSeller() context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.admin.String(), UserID: e.admin,
		Permissions: principal.Permissions{
			RoleKeys: []string{"sales"}, RowScope: principal.RowScopeOwn,
			Objects: map[string]principal.ObjectGrant{
				"deal": {Read: true, Update: true}, "product": {Read: true}, "offer": {Read: true},
			},
			FieldMasks: []principal.FieldMask{{Object: "deal", Field: dealAmountField, Condition: principal.MaskAlways}},
		},
	})
}

// A reader the amount is masked from reads the lines without a single number:
// a quantity beside a catalogue price would rebuild the amount. The products
// read and the line writes hold the same mask.
func TestAMaskedReaderGetsNoNumberOfTheLines(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	bananas := seedPricedProduct(t, e, "Bananas", 200, "EUR")
	addProductLine(t, e, dealID, 0, bananas, "100")
	months, count := 1, 12
	if _, err := e.store.AddDealLine(e.productCtx(), dealID, AddDealLineInput{
		ExpectedRevision: 1, Description: new("Cold storage"), Quantity: new("1"), UnitPriceMinor: new(int64(5_000)),
		BillingModel: new(BillingRecurring), IntervalMonths: &months, IntervalCount: &count,
	}); err != nil {
		t.Fatalf("adding the recurring line: %v", err)
	}

	state, err := e.store.GetDealLines(e.maskedSeller(), dealID)
	if err != nil {
		t.Fatalf("the masked read: %v", err)
	}
	if !state.MoneyWithheld || state.CommittedNetMinor != nil || state.KnownCommittedNetMinor != nil || state.Writable {
		t.Fatalf("the masked state is %+v, want every figure withheld and no write", state)
	}
	for _, line := range state.Lines {
		if line.Quantity != nil || line.UnitPriceMinor != nil || line.DiscountPct != nil || line.TaxRate != nil ||
			line.IntervalCount != nil || line.BillingIntervalMonths != nil || line.LineNetMinor != nil || line.CommittedNetMinor != nil {
			t.Fatalf("a masked line carries a number: %+v", line)
		}
	}
	products, err := e.store.ListDealProducts(e.maskedSeller(), dealID)
	if err != nil {
		t.Fatalf("the masked products read: %v", err)
	}
	if products[0].AmountMinor != nil || products[0].KnownAmountMinor != nil {
		t.Fatalf("a masked product row carries its value: %+v", products[0])
	}
	if _, err := e.store.AddDealLine(e.maskedSeller(), dealID, AddDealLineInput{ExpectedRevision: 2, ProductID: &bananas, Quantity: new("1")}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a masked seller's line write answered %v, want permission denied", err)
	}
}

// Only a reader who may read the amount is told what it means. The comparison
// with an accepted offer's gross would disclose the amount to anyone else.
func TestAMaskedReaderIsNotToldTheAmountBasis(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	if _, err := e.store.UpdateDeal(e.productCtx(), dealID, UpdateDealInput{AmountMinor: new(int64(100_000)), Currency: new("EUR")}); err != nil {
		t.Fatalf("typing an estimate: %v", err)
	}
	open, err := e.store.GetDealLines(e.productCtx(), dealID)
	if err != nil || open.AmountBasis == nil {
		t.Fatalf("the reader of the amount got basis %v (%v), want one", open.AmountBasis, err)
	}
	masked, err := e.store.GetDealLines(e.maskedSeller(), dealID)
	if err != nil {
		t.Fatalf("the masked read: %v", err)
	}
	if masked.AmountBasis != nil {
		t.Fatalf("the masked reader was told basis %s", *masked.AmountBasis)
	}
}

// Every flow that patches the deal row meets the same refusal on a deal
// priced from lines; only the lines' own writer passes it.
func TestNoPatchWritesTheMoneyOfALinesDeal(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	bananas := seedPricedProduct(t, e, "Bananas", 200, "EUR")
	addProductLine(t, e, dealID, 0, bananas, "100")

	err := e.store.Tx(e.productCtx(), func(tx pgx.Tx) error {
		lock, err := storekit.LockRow(e.productCtx(), tx, dealTable, dealID.UUID, storekit.LiveOnly)
		if err != nil {
			return err
		}
		p := storekit.NewPatch()
		p.Set(amountField, int64(20_000), int64(1))
		return applyDealPatchLocked(e.productCtx(), tx, p, lock)
	})
	if _, ok := errors.AsType[*LineOwnedValueError](err); !ok {
		t.Fatalf("a locked patch of the amount answered %v, want deal_has_lines", err)
	}
	wantDealAmount(t, e, dealID, 20_000)
}

// The nightly verdict does not reprice a deal its lines price: the amount
// correction is dropped, not applied and not failed.
func TestAnAmountVerdictLeavesALinesDealAlone(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	bananas := seedPricedProduct(t, e, "Bananas", 200, "EUR")
	addProductLine(t, e, dealID, 0, bananas, "100")
	amount, currency := int64(20_000), "EUR"
	result, err := e.store.ApplyVerdict(e.productCtx(), VerdictInput{
		DealID: dealID, Owner: e.admin,
		Seen:    VerdictValues{AmountMinor: &amount, Currency: &currency},
		Changes: []VerdictChange{{Correction: VerdictAmountCorrection, AmountMinor: 99_000, NewestCitedAt: clocktest.Now(t).Add(time.Hour)}},
		// The owner is the seeded admin, so its authority is the admin's grants.
		AsOwner:       func(context.Context, pgx.Tx) (context.Context, error) { return e.productCtx(), nil },
		Allowed:       func(context.Context, pgx.Tx, string) (bool, error) { return true, nil },
		EvidenceHolds: func(context.Context, pgx.Tx) (bool, error) { return true, nil },
		Record:        func(context.Context, pgx.Tx, []VerdictChange) (ids.UUID, error) { return ids.Nil, nil },
	})
	if err != nil {
		t.Fatalf("applying the verdict: %v", err)
	}
	if len(result.Outcomes) != 1 || result.Outcomes[0] != VerdictDroppedLines {
		t.Fatalf("the amount verdict came out %v, want %s", result.Outcomes, VerdictDroppedLines)
	}
	wantDealAmount(t, e, dealID, 20_000)
}

// An offer made from the deal states the deal's amount, line by line. A reader
// masked from the amount reads its header only, through the single read and
// through the deal's offer list.
func TestAMaskedReaderGetsNoNumberOfAnOffer(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	bananas := seedPricedProduct(t, e, "Bananas", 200, "EUR")
	addProductLine(t, e, dealID, 0, bananas, "100")
	offer, err := e.store.CreateOffer(e.productCtx(), dealID, CreateOfferInput{Currency: "EUR", Source: "manual", FromDealRevision: new(int64(1))})
	if err != nil {
		t.Fatalf("creating the offer from the deal: %v", err)
	}
	single, err := e.store.GetOffer(e.maskedSeller(), ids.From[ids.OfferKind](ids.UUID(offer.Id)), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("the masked single read: %v", err)
	}
	listed, _, err := e.store.ListDealOffers(e.maskedSeller(), dealID, ListDealOffersInput{})
	if err != nil || len(listed) != 1 {
		t.Fatalf("the masked list read %d offers (%v)", len(listed), err)
	}
	for name, read := range map[string]offersapi.Offer{"single": single, "list": listed[0]} {
		if read.MoneyWithheld == nil || !*read.MoneyWithheld || *read.NetMinor != 0 || *read.GrossMinor != 0 ||
			*read.TaxMinor != 0 || read.ArrMinor != nil || read.NetTcvMinor != nil || len(*read.LineItems) != 0 {
			t.Fatalf("the masked %s read carries money: %+v", name, read)
		}
	}
	open, err := e.store.GetOffer(e.productCtx(), ids.From[ids.OfferKind](ids.UUID(offer.Id)), storekit.LiveOnly)
	if err != nil || open.NetMinor == nil || *open.NetMinor != 20_000 || open.MoneyWithheld != nil {
		t.Fatalf("a reader of the amount lost the offer's money: %+v (%v)", open, err)
	}
}

// maskedCurrencySeller reads the amounts and not the currency they are in.
func (e *reviewEnv) maskedCurrencySeller() context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.admin.String(), UserID: e.admin,
		Permissions: principal.Permissions{
			RoleKeys: []string{"sales"}, RowScope: principal.RowScopeOwn,
			Objects: map[string]principal.ObjectGrant{
				"deal": {Read: true, Update: true}, "product": {Read: true}, "offer": {Read: true},
			},
			FieldMasks: []principal.FieldMask{{Object: "deal", Field: "currency", Condition: principal.MaskAlways}},
		},
	})
}

// A mask on the currency alone leaves the figures readable and withholds the
// code on every read of them: the lines and the products.
func TestACurrencyMaskWithholdsTheCodeFromTheLinesAndProducts(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	bananas := seedPricedProduct(t, e, "Bananas", 200, "EUR")
	addProductLine(t, e, dealID, 0, bananas, "100")

	open, err := e.store.GetDealLines(e.productCtx(), dealID)
	if err != nil || open.Currency == nil || *open.Currency != "EUR" || open.Lines[0].Currency != "EUR" {
		t.Fatalf("the unmasked reader: %+v, %v; want the currency on the state and its line", open, err)
	}
	state, err := e.store.GetDealLines(e.maskedCurrencySeller(), dealID)
	if err != nil {
		t.Fatalf("the masked read: %v", err)
	}
	if state.MoneyWithheld || state.Currency != nil || state.Lines[0].Currency != "" || state.Lines[0].LineNetMinor == nil {
		t.Fatalf("the masked state is %+v, want the figures kept and no currency", state)
	}
	products, err := e.store.ListDealProducts(e.maskedCurrencySeller(), dealID)
	if err != nil {
		t.Fatalf("the masked products read: %v", err)
	}
	if products[0].Currency != nil || products[0].AmountMinor == nil {
		t.Fatalf("a product row is %+v, want its amount kept and no currency", products[0])
	}
}

// A correction receipt shows the currency of the amount it moved only to a
// reader who may read the currency. The rest keep the receipt itself.
func TestACurrencyMaskWithholdsTheCodeFromACorrectionReceipt(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	if _, err := e.store.UpdateDeal(e.productCtx(), dealID, UpdateDealInput{AmountMinor: new(int64(100_000)), Currency: new("EUR")}); err != nil {
		t.Fatalf("typing an estimate: %v", err)
	}
	amount, currency := int64(100_000), "EUR"
	applied, err := e.store.ApplyVerdict(e.productCtx(), VerdictInput{
		DealID: dealID, Owner: e.admin,
		Seen:          VerdictValues{AmountMinor: &amount, Currency: &currency},
		Changes:       []VerdictChange{{Correction: VerdictAmountCorrection, AmountMinor: 120_000, NewestCitedAt: clocktest.Now(t).Add(time.Hour)}},
		AsOwner:       func(context.Context, pgx.Tx) (context.Context, error) { return e.productCtx(), nil },
		Allowed:       func(context.Context, pgx.Tx, string) (bool, error) { return true, nil },
		EvidenceHolds: func(context.Context, pgx.Tx) (bool, error) { return true, nil },
		Record: func(ctx context.Context, tx pgx.Tx, _ []VerdictChange) (ids.UUID, error) {
			note := ids.NewV7()
			_, err := tx.Exec(ctx, `INSERT INTO activity (id, kind, subject, body, source, captured_by)
				VALUES ($1, 'note', 'Margince changed the deal', 'a correction', 'manual', 'human:test')`, note)
			return note, err
		},
	})
	if err != nil || len(applied.Outcomes) != 1 || applied.Outcomes[0] != VerdictApplied {
		t.Fatalf("applying the verdict: %+v, %v", applied, err)
	}

	since := clocktest.Now(t).Add(-24 * time.Hour)
	open, err := e.store.RecentCorrectionsOwnedBy(e.productCtx(), since, 20)
	if err != nil || len(open) != 1 || open[0].Currency == nil || *open[0].Currency != "EUR" {
		t.Fatalf("the unmasked owner: %+v, %v; want one receipt in EUR", open, err)
	}
	masked, err := e.store.RecentCorrectionsOwnedBy(e.maskedCurrencySeller(), since, 20)
	if err != nil || len(masked) != 1 || masked[0].Currency != nil || masked[0].AfterAmount == nil {
		t.Fatalf("the currency-masked owner: %+v, %v; want the receipt with its amount and no currency", masked, err)
	}
}

// Replacing a deal's products answers under the same mask as reading them.
func TestReplacingProductsAnswersUnderTheMoneyMask(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	dealID, _, _ := twoStagePipeline(t, e.configEnv)
	bananas := seedPricedProduct(t, e, "Bananas", 200, "EUR")
	// An allocation stores its amount only on a deal that has a currency.
	if _, err := e.owner.Exec(t.Context(), `UPDATE deal SET amount_minor = 500000, currency = 'EUR' WHERE id = $1`, dealID); err != nil {
		t.Fatal(err)
	}
	amount := int64(100)
	set := []dealsapi.DealProductInput{{ProductId: openapi_types.UUID(bananas.UUID), AmountMinor: &amount}}
	replace := func(ctx context.Context) dealsapi.DealProduct {
		t.Helper()
		ctx = principal.WithCorrelationID(ctx, ids.NewV7())
		held, err := e.store.ListDealProducts(ctx, dealID)
		if err != nil {
			t.Fatalf("reading the set: %v", err)
		}
		out, err := e.store.ReplaceDealProducts(ctx, dealID, ProductSetTag(held), set)
		if err != nil || len(out) != 1 {
			t.Fatalf("replacing the set answered %+v, %v", out, err)
		}
		return out[0]
	}

	if got := replace(e.productCtx()); got.AmountMinor == nil || *got.AmountMinor != amount {
		t.Fatalf("an unmasked writer was answered %+v, want the amount", got)
	}
	if got := replace(e.maskedSeller()); got.AmountMinor != nil || got.KnownAmountMinor != nil {
		t.Fatalf("a masked writer was answered %+v, want no amount", got)
	}
	if got := replace(e.maskedCurrencySeller()); got.Currency != nil {
		t.Fatalf("a currency-masked writer was answered %+v, want no currency", got)
	}
}

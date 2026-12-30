// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

func TestHomeQuotesRequireTheExactOfferAndDeal(t *testing.T) {
	t.Parallel()
	e := setupSeamEnv(t)
	_, stage, _ := twoStagePipeline(t, e.configEnv)
	ctx := e.passport()
	_, pipeline, err := e.provider.StageSemantic(ctx, stage.UUID)
	if err != nil {
		t.Fatal(err)
	}
	deal := e.create(t, datasource.EntityDeal, `{"name":"Annual renewal","pipeline_id":"`+pipeline.String()+`","stage_id":"`+stage.String()+`"}`)
	store := e.provider.store
	offer, err := store.CreateOffer(ctx, ids.From[ids.DealKind](deal.ID), CreateOfferInput{Currency: "EUR", Source: "manual", LineItems: []OfferLineInputRow{{Description: new("Annual seat"), Quantity: "25", UnitPriceMinor: new(int64(38000)), TaxRate: new("0")}}})
	if err != nil {
		t.Fatal(err)
	}
	if offer.Revision == nil {
		t.Fatal("missing offer version")
	}
	ref := HomeQuoteRef{ID: ids.UUID(offer.Id), Revision: *offer.Revision}
	read := func(id ids.UUID, ref HomeQuoteRef) map[ids.UUID]HomeQuote {
		t.Helper()
		var quotes map[ids.UUID]HomeQuote
		if err := store.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			quotes, err = store.HomeQuotesTx(ctx, tx, map[ids.UUID]HomeQuoteRef{id: ref})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return quotes
	}
	if got := read(deal.ID, ref)[deal.ID]; got.Minor != 950000 || got.Currency != "EUR" || got.Status != "draft" || got.ID != ref.ID {
		t.Fatalf("quote: %+v", got)
	}
	if got := read(ids.NewV7(), ref); len(got) != 0 {
		t.Fatal("unrelated offer exposed")
	}
	ref.Revision++
	if got := read(deal.ID, ref); len(got) != 0 {
		t.Fatal("stale offer exposed")
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// An accepted offer's figures reaching the deal it prices.
//
// Its own file because it is the one place an OFFER writes DEAL money: the
// accept path decides that the offer is final, and this decides what that means
// for the deal's amount, currency and — when the deal is already closed — the
// conversion frozen on it.

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// dealWrite is the deal columns an accept wrote, as they stood before and after.
type dealWrite struct {
	before, after map[string]any
}

// syncDealAmountFromOffer writes the accepted offer's net, the figure without
// tax, onto the deal: a deal's value never carries tax.
// A still-open deal takes the amount as-is.
// A deal that already closed carries the re-freeze freezeBaseRate states.
// That is the invariant applyMoneyInvariants enforces on direct deal edits.
// Re-pricing a deal is one rule whichever door the price arrives through.
//
// The write goes through the deal patch seam rather than its own UPDATE, so the
// deal's forecast move is recorded with it. Pricing a deal from its accepted
// offer changes no stage, which is exactly the move deal_stage_history cannot
// carry.
//
// It writes the money only where the deal does not already hold it. An accept
// that prices the deal at what it was already priced at moved no forecast, and a
// history row saying otherwise is a move a reconstruction would have to explain.
//
// It returns the deal columns the sync wrote, with what each held before, and
// nothing when it wrote nothing. The caller audits the deal's own change from
// that, and its paired deal.updated reports the complete delta. On a closed deal
// that includes the re-frozen fx_rate_to_base and fx_rate_date.
func (s *Store) syncDealAmountFromOffer(ctx context.Context, tx pgx.Tx,
	dealID ids.DealID, offer offersapi.Offer,
) (dealWrite, error) {
	if offer.NetMinor == nil {
		// The totals engine derives a net for every line and send refuses an
		// offer with none, so a sent offer always carries one. Refusing rather
		// than writing NULL keeps that reasoning falsifiable: a null amount
		// beside the currency below would trip deal_amount_currency_pair, and
		// the row would fail with nothing naming the offer that did it.
		return dealWrite{}, fmt.Errorf("accepted offer %s carries no net to price deal %s with", offer.Id, dealID)
	}
	// The row lock makes the status read and the amount write below one
	// race-free unit. IncludeArchived preserves the read below, which
	// follows the deal row regardless of archived state.
	lock, err := storekit.LockRow(ctx, tx, dealTable, dealID.UUID, storekit.IncludeArchived)
	if err != nil {
		return dealWrite{}, fmt.Errorf("lock deal for amount sync: %w", err)
	}
	var status string
	var closedAt *time.Time
	var amountBefore *int64
	var arrBefore *int64
	var currencyBefore *string
	var mode string
	if err := tx.QueryRow(ctx,
		`SELECT status, closed_at, amount_minor, expected_arr_minor, currency, commercial_mode
		   FROM deal WHERE id = $1`,
		dealID).Scan(&status, &closedAt, &amountBefore, &arrBefore, &currencyBefore, &mode); err != nil {
		return dealWrite{}, fmt.Errorf("read deal for amount sync: %w", err)
	}
	if mode == modeLines {
		// The deal's lines state its value; accepting an offer records the
		// acceptance and leaves the deal's figures to its lines.
		return dealWrite{after: map[string]any{}}, nil
	}

	// What the offer says about recurring value, if anything.
	//
	// A CLASSIFIED offer states the deal's recurring figure outright: its
	// lines say what repeats and how often, so the ARR it derives is the
	// answer and replaces whatever a human had typed. An offer whose lines are
	// all one-off states that there is none, which is why zero is written
	// rather than the figure being left alone — an offer of purely one-off
	// work does not leave last quarter's subscription standing.
	//
	// An UNCLASSIFIED offer states nothing. Every offer written before this
	// classification existed is unclassified, so this is the ordinary case for
	// historical documents, and for those the older rule still holds: the
	// deal's ARR is a human's figure, and an offer in another currency cannot
	// re-denominate it.
	offeredARR, offersARR, err := acceptedOfferARR(ctx, tx, ids.From[ids.OfferKind](ids.UUID(offer.Id)))
	if err != nil {
		return dealWrite{}, err
	}
	if !offersARR && arrBefore != nil && currencyBefore != nil && *currencyBefore != offer.Currency {
		return dealWrite{}, &ArrCurrencyConflictError{From: *currencyBefore, To: offer.Currency}
	}

	// The columns are nullable and the offer's figures are not, so each half is
	// compared on its own terms. An unpriced deal and a priced one are different
	// forecasts; so are two different prices; and re-pricing at the figure the
	// deal already carries is neither.
	// An offer's lines are non-negative, so its net is too. Asked anyway, so
	// this writer shares the sign rule with the others.
	if err := amountSetError(offer.NetMinor); err != nil {
		return dealWrite{}, err
	}
	p := storekit.NewPatch()
	if amountBefore == nil || *amountBefore != *offer.NetMinor {
		p.Set(amountField, amountBefore, *offer.NetMinor)
	}
	if currencyBefore == nil || *currencyBefore != offer.Currency {
		p.Set(currencyField, currencyBefore, offer.Currency)
	}
	if offersARR {
		// The provenance travels WITH the figure, in the same patch, so a deal
		// can never hold an offer-derived ARR without naming the offer it came
		// from — which is what the manual-edit lock reads to decide whether the
		// figure is a human's to change.
		if arrBefore == nil || *arrBefore != offeredARR {
			p.Set(arrField, arrBefore, offeredARR)
		}
		p.Set(arrSourceField, nil, offer.Id)
	}
	if p.Empty() {
		// The deal already holds this offer's figures: no write, so no history
		// row, and an empty delta for the caller's paired event to find nothing in.
		return dealWrite{before: p.Before(), after: p.After()}, nil
	}
	if DealStatus(status) != DealOpen {
		// deal_closed_at guarantees closedAt on a non-open row.
		if err := s.freezeBaseRate(ctx, tx, p, openapi_types.UUID(dealID.UUID), offer.Currency,
			*offer.NetMinor, *closedAt); err != nil {
			return dealWrite{}, fmt.Errorf("re-freeze fx for closed deal on accept: %w", err)
		}
	}
	if err := applyDealPatchLocked(ctx, tx, p, lock); err != nil {
		return dealWrite{}, fmt.Errorf("sync deal amount from offer: %w", err)
	}
	return dealWrite{before: p.Before(), after: p.After()}, nil
}

// arrSourceField names the column recording which accepted offer stated a
// deal's recurring figure.
const arrSourceField = "arr_source_offer_id"

// acceptedOfferARR derives what an offer says about recurring value, and
// whether it says anything at all.
//
// It reads the LINES rather than trusting a wire struct, because the accept
// path loads the offer row under a lock and never asks for its lines — a check
// against the struct there would find an empty list and read every offer as
// unclassified.
//
// An offer is classified when at least one accepted line carries a billing
// model. That is a deliberately low bar: a document mixing a classified
// subscription line with an unclassified one still states a recurring figure
// for the part it classified, and demanding every line be classified would let
// one un-updated line silence the whole offer.
//
// A fully unclassified offer says nothing, which is what every offer written
// before this classification existed says.
func acceptedOfferARR(ctx context.Context, tx pgx.Tx, offerID ids.OfferID) (int64, bool, error) {
	rows, err := tx.Query(ctx,
		`SELECT quantity::text, unit_price_minor, discount_pct::text, tax_rate::text,
		        billing_model, billing_interval_months, interval_count
		   FROM offer_line_item
		  WHERE offer_id = $1 AND proposal_state = 'accepted'`, offerID)
	if err != nil {
		return 0, false, fmt.Errorf("read offer lines for recurring value: %w", err)
	}
	defer rows.Close()

	var inputs []RecurringLineInput
	classified := false
	for rows.Next() {
		var in RecurringLineInput
		var model *string
		if err := rows.Scan(&in.Line.Quantity, &in.Line.UnitPriceMinor,
			&in.Line.DiscountPct, &in.Line.TaxRate,
			&model, &in.IntervalMonths, &in.IntervalCount); err != nil {
			return 0, false, err
		}
		if model != nil {
			in.BillingModel = *model
			classified = true
		}
		inputs = append(inputs, in)
	}
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	if !classified {
		return 0, false, nil
	}
	figures, err := OfferRecurringTotals(inputs)
	if err != nil {
		return 0, false, err
	}
	return figures.ArrMinor, true, nil
}

// auditDealRepricing records the deal's own change, so its History reads the old
// and the new value as it does for a manual edit. It announces deal.updated under
// that row, with every deal column and product the accept wrote, so a subscriber
// never retains stale state. The offer it came from rides the evidence, which
// keeps the images to the deal's columns. An accept that changed nothing on the
// deal writes and announces nothing.
func auditDealRepricing(ctx context.Context, tx pgx.Tx, dealID ids.DealID, offerID ids.OfferID,
	before, changed map[string]any,
) error {
	if len(changed) == 0 {
		return nil
	}
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "update", "deal", dealID.UUID, before, changed,
		map[string]any{"offer_id": offerID.UUID})
	if err != nil {
		return fmt.Errorf("audit deal repricing from accepted offer: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, dealID.UUID, eventsapi.PublicEventDealUpdated{
		ChangedFields: changed,
	}); err != nil {
		return fmt.Errorf("emit paired deal.updated: %w", err)
	}
	return nil
}

// withProducts adds the products a deal held to its before-image.
func withProducts(before map[string]any, products []dealsapi.DealProduct) map[string]any {
	image := maps.Clone(before)
	if image == nil {
		image = map[string]any{}
	}
	image[productsField] = allocationImage(products)
	return image
}

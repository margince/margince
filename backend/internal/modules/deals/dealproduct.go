// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// syncDealProductsFromOffer rewrites the deal's `offer` allocations from the
// accepted offer's lines that name a product, one row per product with the
// lines' net value. A `manual` set stays, because it is the human's answer,
// and so does every row of a deal priced from its lines.
// It runs under the deal row lock the amount sync took, so a manual set
// cannot land between the check and the writes. It answers the rows it
// held before and the rows it wrote, both nil when the manual set stood.
func syncDealProductsFromOffer(ctx context.Context, tx pgx.Tx, dealID ids.DealID, offer offersapi.Offer) (before, after []dealsapi.DealProduct, err error) {
	head, err := readDealCommercialHead(ctx, tx, dealID)
	if err != nil {
		return nil, nil, err
	}
	var manual bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deal_product WHERE deal_id = $1 AND source = 'manual')`, dealID).Scan(&manual); err != nil {
		return nil, nil, fmt.Errorf("read manual deal products: %w", err)
	}
	if manual || head.Mode == modeLines {
		return nil, nil, nil
	}
	lines, err := readOfferLines(ctx, tx, ids.From[ids.OfferKind](ids.UUID(offer.Id)))
	if err != nil {
		return nil, nil, err
	}
	before, err = readDealProducts(ctx, tx, dealID)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM deal_product WHERE deal_id = $1 AND source = 'offer'`, dealID); err != nil {
		return nil, nil, fmt.Errorf("clear offer deal products: %w", err)
	}
	netByProduct := map[openapi_types.UUID]int64{}
	var order []openapi_types.UUID
	for _, line := range lines {
		if line.ProductId == nil || line.LineNetMinor == nil {
			continue
		}
		if _, seen := netByProduct[*line.ProductId]; !seen {
			order = append(order, *line.ProductId)
		}
		netByProduct[*line.ProductId] += *line.LineNetMinor
	}
	for _, productID := range order {
		if _, err := tx.Exec(ctx, `INSERT INTO deal_product (deal_id, product_id, source, amount_minor, currency, component_kind)
			 SELECT $1, $2, 'offer', $3, $4, p.component_kind FROM product p WHERE p.id = $2`,
			dealID, productID, netByProduct[productID], offer.Currency); err != nil {
			return nil, nil, fmt.Errorf("write offer deal product: %w", err)
		}
	}
	after, err = readDealProducts(ctx, tx, dealID)
	return before, after, err
}

// ReplaceDealProducts sets the deal's products by hand. The rows replace
// every allocation the deal had, offer-derived ones included, and the next
// accepted offer leaves them alone. An empty set removes the hand-set rows
// and derives the products from the accepted offer again, if there is one.
// expectedTag is the ProductSetTag of the set the caller read; a set written
// since answers a version skew. The deal row's version does not move.
func (s *Store) ReplaceDealProducts(ctx context.Context, dealID ids.DealID, expectedTag string, in []dealsapi.DealProductInput) ([]dealsapi.DealProduct, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "product", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := validateProductSet(expectedTag, in); err != nil {
		return nil, err
	}
	var out []dealsapi.DealProduct
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureWritableLive(ctx, tx, dealTable, dealID.UUID); err != nil {
			return err
		}
		before, err := lockProductSetForReplace(ctx, tx, dealID, expectedTag)
		if err != nil {
			return err
		}
		currency, dealAmount, err := dealAllocationBound(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if err := refuseOverAllocation(in, dealAmount); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM deal_product WHERE deal_id = $1`, dealID); err != nil {
			return fmt.Errorf("clear deal products: %w", err)
		}
		if len(in) == 0 {
			if err := rederiveDealProducts(ctx, tx, dealID); err != nil {
				return err
			}
		}
		if err := writeManualDealProducts(ctx, tx, dealID, currency, in); err != nil {
			return err
		}
		out, err = readDealProducts(ctx, tx, dealID)
		if err != nil {
			return err
		}
		auditID, err := storekit.Audit(ctx, tx, "update", "deal", dealID.UUID,
			map[string]any{productsField: allocationImage(before)}, map[string]any{productsField: allocationImage(out)})
		if err != nil {
			return fmt.Errorf("audit deal products: %w", err)
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, dealID.UUID, eventsapi.PublicEventDealUpdated{ChangedFields: map[string]any{productsField: allocationImage(out)}}); err != nil {
			return err
		}
		// Last, so the trail and the event above keep the amounts.
		return maskDealProducts(ctx, tx, dealID, out)
	})
	return out, err
}

// lockProductSetForReplace locks the deal and returns the set a hand-set save
// replaces, refusing a deal its lines price and a save from a stale read.
func lockProductSetForReplace(ctx context.Context, tx pgx.Tx, dealID ids.DealID, expectedTag string) ([]dealsapi.DealProduct, error) {
	// The lock orders this set against an offer accept on the same deal, so
	// the two never leave a mixed manual and offer set behind.
	if _, err := storekit.LockRow(ctx, tx, dealTable, dealID.UUID, storekit.LiveOnly); err != nil {
		return nil, fmt.Errorf("lock deal for product set: %w", err)
	}
	head, err := readDealCommercialHead(ctx, tx, dealID)
	if err != nil {
		return nil, err
	}
	if head.Mode == modeLines {
		return nil, &LineOwnedValueError{Field: productsField}
	}
	before, err := readDealProducts(ctx, tx, dealID)
	if err != nil {
		return nil, err
	}
	if ProductSetTag(before) != expectedTag {
		return nil, &apperrors.VersionSkewError{Message: "The deal's products changed since you read them. Reload them and apply your change again."}
	}
	return before, nil
}

func writeManualDealProducts(ctx context.Context, tx pgx.Tx, dealID ids.DealID, currency *string, in []dealsapi.DealProductInput) error {
	for _, row := range in {
		amount, amountCurrency := row.AmountMinor, currency
		if amount == nil || amountCurrency == nil {
			amount, amountCurrency = nil, nil
		}
		tag, err := tx.Exec(ctx, `INSERT INTO deal_product (deal_id, product_id, source, amount_minor, currency, component_kind)
			 SELECT $1, $2, 'manual', $3, $4, p.component_kind FROM product p WHERE p.id = $2 AND p.archived_at IS NULL`,
			dealID, row.ProductId, amount, amountCurrency)
		if err != nil {
			return fmt.Errorf("write manual deal product: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return httperr.Validation(productsField, "unknown", "choose a live product")
		}
	}
	return nil
}

// validateProductSet refuses what no deal state could accept, before the lock.
func validateProductSet(expectedTag string, in []dealsapi.DealProductInput) error {
	if expectedTag == "" {
		return httperr.Validation("expected_tag", "required", "read the deal's products first and send the tag they came with")
	}
	if len(in) > 50 {
		return httperr.Validation(productsField, "out_of_range", "name at most fifty products on one deal")
	}
	seen := map[openapi_types.UUID]bool{}
	for _, row := range in {
		if seen[row.ProductId] {
			return httperr.Validation(productsField, "duplicate", "name each product once")
		}
		seen[row.ProductId] = true
		if row.AmountMinor != nil && *row.AmountMinor < 0 {
			return httperr.Validation(productsField, "invalid", "an allocated amount is zero or more")
		}
	}
	return nil
}

// dealAllocationBound reads the deal's currency and the amount that bounds a
// set, under the field mask. A caller the amount is masked from sets products
// that no amount bounds.
func dealAllocationBound(ctx context.Context, tx pgx.Tx, dealID ids.DealID) (*string, *int64, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, nil, err
	}
	args := []any{dealID}
	amount, err := auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "deal", "deal.amount_minor", func(value any) int {
		args = append(args, value)
		return len(args)
	})
	if err != nil {
		return nil, nil, err
	}
	var currency *string
	var dealAmount *int64
	if err := tx.QueryRow(ctx, `SELECT deal.currency, `+amount+` FROM deal WHERE deal.id = $1`, args...).Scan(&currency, &dealAmount); err != nil {
		return nil, nil, fmt.Errorf("read deal currency: %w", err)
	}
	return currency, dealAmount, nil
}

// refuseOverAllocation keeps the allocations inside the deal's own amount, so
// product bookings can never add up to more than the deal was won for. An
// unpriced deal bounds nothing yet.
func refuseOverAllocation(in []dealsapi.DealProductInput, dealAmount *int64) error {
	if dealAmount == nil {
		return nil
	}
	var total int64
	for _, row := range in {
		if row.AmountMinor != nil {
			total += *row.AmountMinor
		}
	}
	if total > *dealAmount {
		return httperr.Validation(productsField, "exceeds_deal", "the allocated amounts add up to more than the deal's amount")
	}
	return nil
}

// rederiveDealProducts writes the allocations the latest accepted offer
// names, after a hand-set list was cleared.
func rederiveDealProducts(ctx context.Context, tx pgx.Tx, dealID ids.DealID) error {
	var offerID *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM offer WHERE deal_id = $1 AND status = 'accepted' AND archived_at IS NULL ORDER BY accepted_at DESC NULLS LAST LIMIT 1`, dealID).Scan(&offerID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("find the accepted offer: %w", err)
	}
	if offerID == nil {
		return nil
	}
	offer, err := readOfferWithLines(ctx, tx, ids.From[ids.OfferKind](*offerID), storekit.LiveOnly)
	if err != nil {
		return err
	}
	_, _, err = syncDealProductsFromOffer(ctx, tx, dealID, offer)
	return err
}

// ListDealProducts reads a deal's allocations under the reader's row scope.
func (s *Store) ListDealProducts(ctx context.Context, dealID ids.DealID) ([]dealsapi.DealProduct, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "product", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []dealsapi.DealProduct
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleExisting(ctx, tx, dealTable, dealID.UUID); err != nil {
			return err
		}
		var err error
		if out, err = readDealProducts(ctx, tx, dealID); err != nil {
			return err
		}
		return maskDealProducts(ctx, tx, dealID, out)
	})
	return out, err
}

// maskDealProducts withholds what the caller's mask hides on the deal. The
// allocations add up to its amount, so its mask covers them.
func maskDealProducts(ctx context.Context, tx pgx.Tx, dealID ids.DealID, products []dealsapi.DealProduct) error {
	readable, err := dealAmountReadable(ctx, tx, dealID)
	if err != nil {
		return err
	}
	currencyReadable, err := dealCurrencyReadable(ctx, tx, dealID)
	if err != nil {
		return err
	}
	for i := range products {
		if !readable {
			products[i].AmountMinor, products[i].KnownAmountMinor = nil, nil
		}
		if !currencyReadable {
			products[i].Currency = nil
		}
	}
	return nil
}

func readDealProducts(ctx context.Context, tx pgx.Tx, dealID ids.DealID) ([]dealsapi.DealProduct, error) {
	rows, err := tx.Query(ctx, `SELECT dp.product_id, p.name, dp.source, dp.amount_minor, dp.known_amount_minor, dp.currency, dp.component_kind, dp.updated_at
		 FROM deal_product dp JOIN product p ON p.id = dp.product_id WHERE dp.deal_id = $1 ORDER BY p.name, dp.product_id`, dealID)
	if err != nil {
		return nil, fmt.Errorf("read deal products: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dealsapi.DealProduct, error) {
		var product dealsapi.DealProduct
		var source, kind *string
		err := row.Scan(&product.ProductId, &product.ProductName, &source, &product.AmountMinor, &product.KnownAmountMinor, &product.Currency, &kind, &product.UpdatedAt)
		if source != nil {
			product.Source = dealsapi.DealProductSource(*source)
		}
		if kind != nil {
			value := dealsapi.DealProductComponentKind(*kind)
			product.ComponentKind = &value
		}
		return product, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan deal products: %w", err)
	}
	if out == nil {
		out = []dealsapi.DealProduct{}
	}
	return out, nil
}

// ProductSetTag names one state of a deal's allocations. Every writer deletes
// and inserts its rows, so a write gives each row a new updated_at and the set
// a new tag. It hashes no amount, so a reader the amount is masked from learns
// nothing from it. It sorts by product, so a renamed product keeps the tag.
func ProductSetTag(products []dealsapi.DealProduct) string {
	keys := make([]string, 0, len(products))
	for _, product := range products {
		keys = append(keys, fmt.Sprintf("%s|%s|%d", product.ProductId, product.Source, product.UpdatedAt.UnixMicro()))
	}
	slices.Sort(keys)
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	return hex.EncodeToString(sum[:16])
}

// allocationImage is what an audit row and a deal.updated event say about the
// allocations: each product with its amount, currency and kind. So a changed
// amount under the same product is a change the trail shows.
func allocationImage(products []dealsapi.DealProduct) []map[string]any {
	out := make([]map[string]any, 0, len(products))
	for _, product := range products {
		out = append(out, map[string]any{productIDColumn: product.ProductId.String(), sourceColumn: product.Source, amountField: product.AmountMinor, currencyField: product.Currency, componentKindColumn: product.ComponentKind})
	}
	return out
}

// noteAllocations adds the allocations an accept wrote to the deal's changed
// fields, so the accept's audit image and event carry them.
func noteAllocations(dealChanged map[string]any, allocated []dealsapi.DealProduct) map[string]any {
	if allocated == nil {
		return dealChanged
	}
	if dealChanged == nil {
		dealChanged = map[string]any{}
	}
	dealChanged[productsField] = allocationImage(allocated)
	return dealChanged
}

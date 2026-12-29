// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The deal's commercial modes, as the commercial_mode column spells them.
const (
	modeEstimate = "estimate"
	modeLines    = "lines"
	modeLegacy   = "legacy"
)

// dealLineRow is one deal_line_item row. Quantity, price and the typed tax
// rate are exact decimal strings or minor units, nil where nobody knows them.
type dealLineRow struct {
	ID             ids.UUID
	Position       int
	ProductID      *ids.UUID
	CatalogName    *string
	SKU            *string
	Description    string
	Unit           string
	Quantity       *string
	UnitPriceMinor *int64
	Currency       string
	DiscountPct    string
	TaxRate        *string
	TaxCategory    *string
	BillingModel   *string
	IntervalMonths *int
	IntervalCount  *int
	BillsInMonth   *int
	ComponentKind  *string
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// dealCommercialHead is what a line write reads off the deal row before it
// decides anything, under the deal's row lock.
type dealCommercialHead struct {
	Mode             string
	Revision         int64
	Status           string
	Currency         *string
	AmountMinor      *int64
	ArrMinor         *int64
	ArrSourceOfferID *ids.UUID
}

func readDealCommercialHead(ctx context.Context, tx pgx.Tx, dealID ids.DealID) (dealCommercialHead, error) {
	var h dealCommercialHead
	err := tx.QueryRow(ctx,
		`SELECT commercial_mode, commercial_revision, status, currency, amount_minor, expected_arr_minor, arr_source_offer_id
		   FROM deal WHERE id = $1`, dealID).
		Scan(&h.Mode, &h.Revision, &h.Status, &h.Currency, &h.AmountMinor, &h.ArrMinor, &h.ArrSourceOfferID)
	if errors.Is(err, pgx.ErrNoRows) {
		return dealCommercialHead{}, apperrors.ErrNotFound
	}
	if err != nil {
		return dealCommercialHead{}, fmt.Errorf("read the deal's commercial state: %w", err)
	}
	return h, nil
}

const dealLineColumns = `id, position, product_id, catalog_name, sku, description, unit, quantity::text,
	unit_price_minor, currency, discount_pct::text, tax_rate::text, tax_category, billing_model,
	billing_interval_months, interval_count, bills_in_month, component_kind, version, created_at, updated_at`

func scanDealLine(row pgx.Row) (dealLineRow, error) {
	var l dealLineRow
	err := row.Scan(l.scanTargets()...)
	return l, err
}

func (l *dealLineRow) scanTargets() []any {
	return []any{
		&l.ID, &l.Position, &l.ProductID, &l.CatalogName, &l.SKU, &l.Description, &l.Unit, &l.Quantity,
		&l.UnitPriceMinor, &l.Currency, &l.DiscountPct, &l.TaxRate, &l.TaxCategory, &l.BillingModel,
		&l.IntervalMonths, &l.IntervalCount, &l.BillsInMonth, &l.ComponentKind, &l.Version, &l.CreatedAt, &l.UpdatedAt,
	}
}

func readDealLineRows(ctx context.Context, tx pgx.Tx, dealID ids.DealID) ([]dealLineRow, error) {
	rows, err := tx.Query(ctx, `SELECT `+dealLineColumns+` FROM deal_line_item WHERE deal_id = $1 ORDER BY position, id`, dealID)
	if err != nil {
		return nil, fmt.Errorf("read deal lines: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dealLineRow, error) { return scanDealLine(row) })
	if err != nil {
		return nil, fmt.Errorf("scan deal lines: %w", err)
	}
	return out, nil
}

// dealLineFigures derives the lines' figures. A deal names no legal entity,
// so a category line reads today's rate for the default issuer. A rate the
// sheet lacks leaves the tax unknown.
func (s *Store) dealLineFigures(ctx context.Context, tx pgx.Tx, lines []dealLineRow) ([]DealLineInput, DealCommercialFigures, error) {
	inputs, err := s.dealLineInputs(ctx, tx, lines)
	if err != nil {
		return nil, DealCommercialFigures{}, err
	}
	figures, err := DealCommercialTotals(inputs)
	return inputs, figures, err
}

func (s *Store) dealLineInputs(ctx context.Context, tx pgx.Tx, lines []dealLineRow) ([]DealLineInput, error) {
	resolved := map[string]*string{}
	basis := s.draftTaxBasis(ctx, tx, nil)
	inputs := make([]DealLineInput, 0, len(lines))
	for _, line := range lines {
		in := DealLineInput{
			Quantity: line.Quantity, UnitPriceMinor: line.UnitPriceMinor, DiscountPct: line.DiscountPct,
			TaxRate: line.TaxRate, BillingModel: line.BillingModel, IntervalMonths: line.IntervalMonths,
			IntervalCount: line.IntervalCount, BillsInMonth: line.BillsInMonth,
		}
		if line.TaxCategory != nil {
			rate, known := resolved[*line.TaxCategory]
			if !known {
				value, err := sheetTaxRate(ctx, tx, basis, *line.TaxCategory)
				var missing *TaxRateMissingError
				if err != nil && !errors.As(err, &missing) {
					return nil, err
				}
				if err == nil {
					rate = &value
				}
				resolved[*line.TaxCategory] = rate
			}
			in.TaxRate = rate
		}
		inputs = append(inputs, in)
	}
	return inputs, nil
}

// GetDealLines reads a deal's lines and the value they add up to.
func (s *Store) GetDealLines(ctx context.Context, dealID ids.DealID) (dealsapi.DealCommercial, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return dealsapi.DealCommercial{}, err
	}
	var out dealsapi.DealCommercial
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisible(ctx, tx, dealTable, dealID.UUID); err != nil {
			return err
		}
		var err error
		out, err = s.dealCommercialForCaller(ctx, tx, dealID)
		return err
	})
	return out, err
}

// dealAmountReadable answers whether the caller may read this deal's amount.
// Every price and figure of its lines reconstructs that amount, so the same
// mask withholds them.
func dealAmountReadable(ctx context.Context, tx pgx.Tx, dealID ids.DealID) (bool, error) {
	return dealFieldReadable(ctx, tx, dealID, fieldmask.DealAmountMinor)
}

// dealCurrencyReadable answers whether the caller may read this deal's currency.
// A mask on the amount withholds the currency with it. One on the currency
// alone withholds only the code. The money's own readers ask this beside
// dealAmountReadable.
func dealCurrencyReadable(ctx context.Context, tx pgx.Tx, dealID ids.DealID) (bool, error) {
	return dealFieldReadable(ctx, tx, dealID, fieldmask.DealCurrency)
}

func dealFieldReadable(ctx context.Context, tx pgx.Tx, dealID ids.DealID, field string) (bool, error) {
	args := []any{dealID}
	clause, masked, err := auth.MaskExcludedClause(ctx, tx, "deal", field, "deal", func(value any) int {
		args = append(args, value)
		return len(args)
	})
	if err != nil || !masked {
		return !masked, err
	}
	var readable bool
	if err := tx.QueryRow(ctx, `SELECT `+clause+` FROM deal WHERE deal.id = $1`, args...).Scan(&readable); err != nil {
		return false, fmt.Errorf("read the deal's %s mask: %w", field, err)
	}
	return readable, nil
}

// dealCommercialForCaller is the commercial state as this caller may read it.
func (s *Store) dealCommercialForCaller(ctx context.Context, tx pgx.Tx, dealID ids.DealID) (dealsapi.DealCommercial, error) {
	head, err := readDealCommercialHead(ctx, tx, dealID)
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	lines, err := readDealLineRows(ctx, tx, dealID)
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	inputs, figures, err := s.dealLineFigures(ctx, tx, lines)
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	readable, err := dealAmountReadable(ctx, tx, dealID)
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	currencyReadable, err := dealCurrencyReadable(ctx, tx, dealID)
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	writable, err := auth.WritableSubset(ctx, tx, dealTable, []ids.UUID{dealID.UUID})
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	basis, stated, err := dealAmountBasis(ctx, tx, dealID, head, readable)
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	out := dealsapi.DealCommercial{
		DealId:             openapi_types.UUID(dealID.UUID),
		Mode:               dealsapi.DealCommercialMode(head.Mode),
		CommercialRevision: head.Revision,
		Currency:           commercialCurrency(head, lines),
		Complete:           len(figures.Missing) == 0,
		Missing:            commercialMissing(figures.Missing),
		MoneyWithheld:      !readable,
		Writable:           writable[dealID.UUID] && head.Status == string(DealOpen) && readable,
	}
	if out.Writable && currencyReadable && head.AmountMinor != nil && head.Currency != nil && len(lines) == 0 && auth.Require(ctx, "product", principal.ActionRead) == nil {
		products, err := readDealProducts(ctx, tx, dealID)
		if err != nil {
			return dealsapi.DealCommercial{}, err
		}
		if len(products) > 0 {
			// Ambiguous splits remain editable so the seller can enter the missing amounts.
			if rest, _, err := allocationRemainder(*head.AmountMinor, *head.Currency, products); err == nil {
				out.UnallocatedMinor = &rest
			}
		}
	}
	if stated {
		out.AmountBasis = &basis
	}
	out.Lines, err = dealLinesWire(lines, inputs, figures, readable)
	if err != nil {
		return dealsapi.DealCommercial{}, err
	}
	if !currencyReadable {
		out.Currency = nil
		withholdLineCurrencies(out.Lines)
	}
	if readable && head.Mode == modeLines {
		out.CommittedNetMinor, out.ArrMinor = figures.CommittedNetMinor, figures.ArrMinor
		out.TaxMinor, out.GrossMinor = figures.TaxMinor, figures.GrossMinor
		out.KnownCommittedNetMinor = &figures.KnownCommittedNetMinor
	}
	return out, nil
}

// commercialMissing is the wire form of the reasons the figures are incomplete.
func commercialMissing(reasons []string) []dealsapi.DealCommercialMissing {
	out := make([]dealsapi.DealCommercialMissing, 0, len(reasons))
	for _, reason := range reasons {
		out = append(out, dealsapi.DealCommercialMissing(reason))
	}
	return out
}

// dealLinesWire renders the lines with their money shown only where the
// caller may read the amount.
func dealLinesWire(lines []dealLineRow, inputs []DealLineInput, figures DealCommercialFigures, readable bool) ([]dealsapi.DealLine, error) {
	out := make([]dealsapi.DealLine, 0, len(lines))
	for i, line := range lines {
		line.TaxRate = inputs[i].TaxRate
		wire, err := dealLineWire(line, figures.Lines[i], readable)
		if err != nil {
			return nil, err
		}
		out = append(out, wire)
	}
	return out, nil
}

// withholdLineCurrencies blanks each line's currency for a caller the deal's
// currency is masked from.
func withholdLineCurrencies(lines []dealsapi.DealLine) {
	for i := range lines {
		lines[i].Currency = ""
	}
}

// commercialCurrency is the currency the lines are priced in, else the deal's.
func commercialCurrency(head dealCommercialHead, lines []dealLineRow) *string {
	if len(lines) > 0 {
		return &lines[0].Currency
	}
	return head.Currency
}

// dealAmountBasis says what the deal's amount means.
// A legacy amount equal to an accepted offer's net came from its figure without tax.
// One equal to its gross predates that rule, and the repair task has not
// corrected it yet. Any other legacy amount was typed by somebody whose basis
// nobody recorded.
// A reader the amount is masked from learns only what the mode says.
// Comparing the amount to an offer's figures would tell them the amount.
// It reports false when the reader is told no basis at all.
func dealAmountBasis(ctx context.Context, tx pgx.Tx, dealID ids.DealID, head dealCommercialHead, readable bool) (dealsapi.DealCommercialAmountBasis, bool, error) {
	switch {
	case head.Mode == modeLines:
		return dealsapi.DealCommercialAmountBasisLinesNetCommitted, true, nil
	case !readable || head.AmountMinor == nil:
		return "", false, nil
	case head.Mode == modeEstimate:
		return dealsapi.DealCommercialAmountBasisEstimate, true, nil
	}
	var fromNet, fromGross bool
	if err := tx.QueryRow(ctx,
		`SELECT coalesce(bool_or(net_minor = $2), false), coalesce(bool_or(gross_minor = $2), false)
		   FROM offer WHERE deal_id = $1 AND status = 'accepted' AND archived_at IS NULL AND currency = $3`,
		dealID, *head.AmountMinor, head.Currency).Scan(&fromNet, &fromGross); err != nil {
		return "", false, fmt.Errorf("read the deal's amount basis: %w", err)
	}
	switch {
	case fromNet:
		return dealsapi.DealCommercialAmountBasisOfferNet, true, nil
	case fromGross:
		return dealsapi.DealCommercialAmountBasisOfferGross, true, nil
	}
	return dealsapi.DealCommercialAmountBasisUnknown, true, nil
}

// dealLineWire renders one line, with the tax rate it is figured at. A reader
// the amount is masked from gets the words and whether the price repeats. They
// get no number, because a quantity beside a catalogue price rebuilds the amount.
func dealLineWire(line dealLineRow, figures DealLineFigures, readable bool) (dealsapi.DealLine, error) {
	out := dealsapi.DealLine{
		Id: openapi_types.UUID(line.ID), Position: line.Position, ProductId: (*openapi_types.UUID)(line.ProductID),
		CatalogName: line.CatalogName, Sku: line.SKU, Description: line.Description, Unit: line.Unit,
		Currency: line.Currency, Version: &line.Version, CreatedAt: line.CreatedAt, UpdatedAt: line.UpdatedAt,
		Missing: make([]dealsapi.DealLineMissing, 0, len(figures.Missing)),
	}
	for _, reason := range figures.Missing {
		out.Missing = append(out.Missing, dealsapi.DealLineMissing(reason))
	}
	if line.BillingModel != nil {
		out.BillingModel = new(dealsapi.DealLineBillingModel(*line.BillingModel))
	}
	if line.TaxCategory != nil {
		out.TaxCategory = new(dealsapi.DealLineTaxCategory(*line.TaxCategory))
	}
	if line.ComponentKind != nil {
		out.ComponentKind = new(dealsapi.DealLineComponentKind(*line.ComponentKind))
	}
	if !readable {
		return out, nil
	}
	return withLineNumbers(out, line, figures)
}

// withLineNumbers adds every number of a line, for a reader who may see them.
func withLineNumbers(out dealsapi.DealLine, line dealLineRow, figures DealLineFigures) (dealsapi.DealLine, error) {
	var err error
	if line.Quantity != nil {
		if out.Quantity, err = wireFloat("quantity", *line.Quantity); err != nil {
			return dealsapi.DealLine{}, err
		}
	}
	if line.IntervalMonths != nil {
		out.BillingIntervalMonths = new(dealsapi.DealLineBillingIntervalMonths(*line.IntervalMonths))
	}
	out.IntervalCount = line.IntervalCount
	out.BillsInMonth = line.BillsInMonth
	out.UnitPriceMinor = line.UnitPriceMinor
	out.LineNetMinor, out.CommittedNetMinor, out.ArrMinor = figures.NetMinor, figures.CommittedNetMinor, figures.ArrMinor
	if out.DiscountPct, err = wireFloat("discount_pct", line.DiscountPct); err != nil {
		return dealsapi.DealLine{}, err
	}
	if line.TaxRate != nil {
		if out.TaxRate, err = wireFloat("tax_rate", *line.TaxRate); err != nil {
			return dealsapi.DealLine{}, err
		}
	}
	return out, nil
}

func wireFloat(field, value string) (*float64, error) {
	v, err := parseWireDecimal(field, value)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

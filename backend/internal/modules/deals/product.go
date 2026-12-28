// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The optional rate-card (B-E03.16, data-model §12.6): products are
// priced DATA an offer line snapshots from — no bundles, options or
// pricing rules (ADR-0037), and a price change here never re-prices an
// existing line. Products carry no owner_id: like pipeline config they
// are workspace-shared, governed by the `product` object grants alone.

package deals

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

type CreateProductInput struct {
	Name           string
	SKU            *string
	Description    *string
	Unit           *string
	UnitPriceMinor int64
	Currency       string
	DefaultTaxRate *float64
	Active         *bool
	// BillingModel and BillingIntervalMonths travel together: a model without
	// its cadence, or a cadence without its model, is half a classification and
	// product_billing_shape refuses it.
	BillingModel          *string
	BillingIntervalMonths *int
	// TaxCategory is standard, reduced or exempt. Nil means unclassified.
	TaxCategory *string
	// ComponentKind says what kind of value the product is: software,
	// implementation or other. Nil means nobody has classified it.
	ComponentKind *string
	Source        string
}

type UpdateProductInput struct {
	Name           *string
	SKU            *string
	Description    *string
	Unit           *string
	UnitPriceMinor *int64
	Currency       *string
	DefaultTaxRate *float64
	Active         *bool
	// Classified says the caller addressed the classification at all, which the
	// pair's own nils cannot: "not specified" is a real answer here, and
	// without this flag it is indistinguishable from leaving the field alone —
	// so a product could be classified but never un-classified.
	Classified            bool
	BillingModel          *string
	BillingIntervalMonths *int
	ComponentKind         *string
	TaxCategory           *string
	// Clear are the fields the caller sent as an explicit null.
	Clear     []string
	IfVersion *int64
}

// UpdateProduct patches a live catalogue product, honouring the optional If-Match version.
func (s *Store) UpdateProduct(ctx context.Context, id ids.ProductID, in UpdateProductInput) (offersapi.Product, error) {
	if err := auth.Require(ctx, "product", principal.ActionUpdate); err != nil {
		return offersapi.Product{}, err
	}
	var out offersapi.Product
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.RefuseArchived(ctx, tx, "product", id.UUID); err != nil {
			return err
		}
		current, err := readProduct(ctx, tx, id, storekit.LiveOnly)
		if err != nil {
			return err
		}
		p, err := buildProductPatch(current, in)
		if err != nil {
			return err
		}
		if p.Empty() {
			if err := storekit.EnsureIfMatch(ctx, tx, "product", id.UUID, in.IfVersion); err != nil {
				return err
			}
			out = current
			return nil
		}
		if err := p.ApplyGuarded(ctx, tx, "product", id.UUID, in.IfVersion); err != nil {
			if storekit.IsUniqueViolation(err) {
				return fmt.Errorf("sku already in use by a live product: %w", apperrors.ErrConflict)
			}
			return fmt.Errorf("apply product patch: %w", err)
		}
		if _, err := storekit.Audit(ctx, tx, "update", "product", id.UUID, p.Before(), p.After()); err != nil {
			return fmt.Errorf("audit product update: %w", err)
		}
		if out, err = readProduct(ctx, tx, id, storekit.LiveOnly); err != nil {
			return fmt.Errorf("read updated product: %w", err)
		}
		return nil
	})
	return out, err
}

// descriptionColumn and billingIntervalColumn are named because more than one
// writer spells each.
const (
	descriptionColumn     = "description"
	billingIntervalColumn = "billing_interval_months"
)

// clearableProductColumns are the product's independently nullable columns.
//
// The billing classification is absent, because product_billing_shape ties
// billing_model to billing_interval_months.
//
// Clearing one of them alone names a state the CHECK refuses. `not_specified`
// moves the pair together and stays the way to say nobody has classified it.
func clearableProductColumns(current offersapi.Product) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		productSkuColumn:    {Column: productSkuColumn, Current: current.Sku},
		descriptionColumn:   {Column: descriptionColumn, Current: current.Description},
		componentKindColumn: {Column: componentKindColumn, Current: current.ComponentKind},
		taxCategoryField:    {Column: taxCategoryField, Current: current.TaxCategory},
	}
}

// buildProductPatch folds the caller's sparse product edit into a patch. Every
// set field carries its before/after image for the audit trail.
func buildProductPatch(current offersapi.Product, in UpdateProductInput) (*storekit.Patch, error) {
	p := storekit.NewPatch()
	if err := storekit.ApplyClears(p, in.Clear, clearableProductColumns(current)); err != nil {
		return nil, err
	}
	if err := setProductWords(p, current, in); err != nil {
		return nil, err
	}
	if err := setProductPrice(p, current, in); err != nil {
		return nil, err
	}
	if in.Active != nil {
		p.Set("active", current.Active, *in.Active)
	}
	if in.ComponentKind != nil {
		if !slices.Contains(componentKinds, *in.ComponentKind) {
			return nil, httperr.Validation(componentKindColumn, "invalid", "choose software, implementation or other")
		}
		p.Set(componentKindColumn, current.ComponentKind, *in.ComponentKind)
	}
	if in.TaxCategory != nil {
		if err := checkTaxCategory(*in.TaxCategory); err != nil {
			return nil, err
		}
		p.Set(taxCategoryField, current.TaxCategory, *in.TaxCategory)
	}
	// The classification is one fact in two columns, so it is patched as one.
	// A model without its cadence leaves a recurring product with no period, and
	// product_billing_shape would refuse that with a schema name, not a decision.
	// A caller who addresses the classification restates both halves, null included.
	// That is how a product goes back to saying nothing about whether its price repeats.
	if err := setProductBilling(p, current, in); err != nil {
		return nil, err
	}
	return p, nil
}

// setProductWords sets the supplied name, SKU, description and unit. A name
// or unit may not be blank, and the unit is stored in its canonical spelling.
func setProductWords(p *storekit.Patch, current offersapi.Product, in UpdateProductInput) error {
	if in.Name != nil {
		name, err := httperr.RequireNonBlank("name", *in.Name)
		if err != nil {
			return err
		}
		p.Set("name", current.Name, name)
	}
	if in.SKU != nil {
		p.Set(productSkuColumn, current.Sku, *in.SKU)
	}
	if in.Description != nil {
		p.Set("description", current.Description, *in.Description)
	}
	if in.Unit != nil {
		unit, err := httperr.RequireNonBlank("unit", *in.Unit)
		if err != nil {
			return err
		}
		p.Set("unit", current.Unit, canonicalUnit(unit))
	}
	return nil
}

// setProductPrice sets the supplied unit price, currency and default tax rate,
// each checked against the range or list it must fall in.
func setProductPrice(p *storekit.Patch, current offersapi.Product, in UpdateProductInput) error {
	if in.UnitPriceMinor != nil {
		if err := checkPrice(*in.UnitPriceMinor); err != nil {
			return err
		}
		p.Set("unit_price_minor", current.UnitPriceMinor, *in.UnitPriceMinor)
	}
	if in.Currency != nil {
		// Only a change is judged, so an edit resending a stored legacy code passes.
		if *in.Currency != current.Currency {
			if err := checkCurrency(*in.Currency); err != nil {
				return err
			}
		}
		p.Set("currency", current.Currency, *in.Currency)
	}
	if in.DefaultTaxRate != nil {
		if err := checkFigure(defaultTaxLimit, wireDecimal(*in.DefaultTaxRate)); err != nil {
			return err
		}
		// The column is numeric(…, 2) but reads back as a float. So both sides are
		// compared as the two-decimal text the write binds.
		if sent := formatPct(*in.DefaultTaxRate); sent != formatPct(current.DefaultTaxRate) {
			p.Set("default_tax_rate", current.DefaultTaxRate, sent)
		}
	}
	return nil
}

// setProductBilling sets both halves of the billing classification when the
// caller addressed it, after checking they form a shape the product may hold.
func setProductBilling(p *storekit.Patch, current offersapi.Product, in UpdateProductInput) error {
	if !in.Classified {
		return nil
	}
	var currentModel *string
	if current.BillingModel != nil {
		stored := string(*current.BillingModel)
		currentModel = &stored
	}
	var currentMonths *int
	if current.BillingIntervalMonths != nil {
		stored := int(*current.BillingIntervalMonths)
		currentMonths = &stored
	}
	if err := validBillingShape(in.BillingModel, in.BillingIntervalMonths); err != nil {
		return err
	}
	p.Set("billing_model", currentModel, in.BillingModel)
	p.Set(billingIntervalColumn, currentMonths, in.BillingIntervalMonths)
	return nil
}

// ArchiveProduct retires a product with no version check and no guards.
func (s *Store) ArchiveProduct(ctx context.Context, id ids.ProductID) (offersapi.Product, error) {
	return s.ArchiveProductAt(ctx, id, nil)
}

// ArchiveProductAt keeps a stale review from retiring a changed product. A guard
// refuses the archive when a colleague acted on the product since the import
// landed it, asked under the row lock the archive holds.
func (s *Store) ArchiveProductAt(ctx context.Context, id ids.ProductID, ifVersion *int64, guards ...storekit.ArchiveGuard) (offersapi.Product, error) {
	if err := auth.Require(ctx, "product", principal.ActionDelete); err != nil {
		return offersapi.Product{}, err
	}
	var out offersapi.Product
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		// Locked first, so a retry that waited here reads the archive it waited for.
		if _, err := storekit.LockRow(ctx, tx, "product", id.UUID, storekit.IncludeArchived); err != nil {
			return err
		}
		if archived, err := auth.ArchivedAlready(ctx, tx, "product", id.UUID); err != nil || archived {
			if err == nil {
				out, err = readProduct(ctx, tx, id, storekit.IncludeArchived)
			}
			return err
		}
		if _, err := readProduct(ctx, tx, id, storekit.LiveOnly); err != nil {
			return err
		}
		// The row lock first: a colleague's edit then lands wholly before the
		// guard's question or after this archive commits.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM product WHERE id = $1 FOR UPDATE`, id); err != nil {
			return fmt.Errorf("lock product: %w", err)
		}
		if err := storekit.RefuseIfHumanActedSince(ctx, tx, "product", id.UUID, guards...); err != nil {
			return err
		}
		patch := storekit.NewPatch()
		patch.Set("archived_at", nil, time.Now().UTC())
		if err := patch.ApplyGuarded(ctx, tx, "product", id.UUID, ifVersion); err != nil {
			return fmt.Errorf("archive product: %w", err)
		}
		if _, err := storekit.Audit(ctx, tx, "archive", "product", id.UUID, nil, nil); err != nil {
			return fmt.Errorf("audit product archive: %w", err)
		}
		var err error
		if out, err = readProduct(ctx, tx, id, storekit.IncludeArchived); err != nil {
			return fmt.Errorf("read archived product: %w", err)
		}
		return nil
	})
	return out, err
}

// GetProduct reads one catalogue product.
func (s *Store) GetProduct(ctx context.Context, id ids.ProductID, archived storekit.ArchivedFilter) (offersapi.Product, error) {
	if err := auth.Require(ctx, "product", principal.ActionRead); err != nil {
		return offersapi.Product{}, err
	}
	var out offersapi.Product
	err := s.Tx(ctx, func(tx pgx.Tx) (err error) {
		out, err = readProduct(ctx, tx, id, archived)
		return err
	})
	return out, err
}

type ListProductsInput struct {
	Cursor *string
	Limit  *int
	Query  *string
	Active *bool
	// TaxCategory narrows to one category, or to the unclassified products.
	TaxCategory     *string
	IncludeArchived bool
	// Sort is the contract's sort spec, validated against the vocabulary
	// below — the catalogue is read by price and by name at least as often
	// as by when a row was added.
	Sort *string
}

// productListFields is the product list's sortable vocabulary: every
// column the catalogue shows, so a header the reader can click is a
// header the server can answer.
// The product columns the catalogue orders by.
const (
	productNameColumn  = "name"
	productSkuColumn   = "sku"
	productPriceColumn = "unit_price_minor"
	productActiveField = "active"
)

var productListFields = map[string]storekit.SortField{
	listCreatedAtColumn: storekit.Column(storekit.KindTimestamp),
	listUpdatedAtColumn: storekit.Column(storekit.KindTimestamp),
	productNameColumn:   storekit.Column(fieldcatalog.TypeText),
	productSkuColumn:    storekit.Column(fieldcatalog.TypeText),
	// Minor units of two currencies are not one scale, so the price orders
	// by currency first. The amount is padded to the 16 digits of the largest
	// exact price, and "C" keeps the comparison byte order.
	productPriceColumn: {Kind: fieldcatalog.TypeText, CursorField: "unit_price_by_currency", Expr: func(context.Context, func(any) int) (string, error) {
		return `(currency || lpad(unit_price_minor::text, 16, '0')) COLLATE "C"`, nil
	}},
	productActiveField: storekit.Column(fieldcatalog.TypeBoolean),
}

// ListProducts pages the catalogue, live products only unless the input includes archived ones.
func (s *Store) ListProducts(ctx context.Context, in ListProductsInput) ([]offersapi.Product, storekit.Page, error) {
	if err := auth.Require(ctx, "product", principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	// The catalogue carries no custom columns, so the vocabulary is the
	// fixed one and there is nothing to append to the select.
	pre, err := storekit.BuildListPrelude(ctx, "", "products", productListFields, nil,
		in.Sort, in.Limit, in.Cursor, nil)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	where := pre.Where()
	if !in.IncludeArchived {
		where = append(where, "archived_at IS NULL")
	}
	if in.Active != nil {
		where = append(where, storekit.SQLf(productActiveField+" = $%d", pre.Arg(*in.Active)))
	}
	if in.TaxCategory != nil {
		where = append(where, taxCategoryFilter(*in.TaxCategory, pre.Arg))
	}
	if in.Query != nil && *in.Query != "" {
		pos := pre.Arg("%" + storekit.EscapeLike(*in.Query) + "%")
		where = append(where, storekit.SQLf("(name ILIKE $%d OR sku ILIKE $%d)", pos, pos))
	}

	return storekit.RunListPage(ctx, s, pre, "product", productColumns, nil, where, scanProductPage,
		func(p offersapi.Product) (time.Time, ids.UUID) { return p.CreatedAt, ids.UUID(p.Id) })
}

// scanProductPage drains one list query's rows: each product plus, under
// a non-default sort, the row's trailing __cursor_key.
func scanProductPage(rows pgx.Rows, _ []fieldcatalog.Column, sorted *storekit.ListSort) ([]offersapi.Product, []*string, error) {
	var products []offersapi.Product
	var cursorKeys []*string
	for rows.Next() {
		var key *string
		extra := []any{}
		if sorted != nil {
			extra = append(extra, &key)
		}
		p, err := scanProduct(rows, extra...)
		if err != nil {
			return nil, nil, err
		}
		products = append(products, p)
		cursorKeys = append(cursorKeys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return products, cursorKeys, nil
}

const productColumns = `id, name, sku, description, unit, unit_price_minor,
	currency, default_tax_rate::text, active, billing_model, billing_interval_months,
	source, captured_by, version, created_at, updated_at, archived_at, component_kind, tax_category`

// componentKinds are the values product.component_kind admits.
var componentKinds = []string{"software", "implementation", "other"}

func readProduct(ctx context.Context, tx pgx.Tx, id ids.ProductID, archived storekit.ArchivedFilter) (offersapi.Product, error) {
	q := `SELECT ` + productColumns + ` FROM product WHERE id = $1`
	if archived == storekit.LiveOnly {
		q += ` AND archived_at IS NULL`
	}
	p, err := scanProduct(tx.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return offersapi.Product{}, apperrors.ErrNotFound
	}
	return p, err
}

func scanProduct(row pgx.Row, extra ...any) (offersapi.Product, error) {
	var p offersapi.Product
	var id ids.UUID
	var taxRate string
	var capturedBy string
	var version int64
	var billingModel *string
	var componentKind, taxCategory *string

	dests := []any{
		&id, &p.Name, &p.Sku, &p.Description, &p.Unit, &p.UnitPriceMinor,
		&p.Currency, &taxRate, &p.Active, &billingModel, &p.BillingIntervalMonths,
		&p.Source, &capturedBy, &version, &p.CreatedAt, &p.UpdatedAt, &p.ArchivedAt,
		&componentKind, &taxCategory,
	}
	err := row.Scan(append(dests, extra...)...)
	if err != nil {
		return p, err
	}
	rate, err := strconv.ParseFloat(taxRate, 64)
	if err != nil {
		return p, fmt.Errorf("default_tax_rate is not numeric: %w", err)
	}
	if billingModel != nil {
		model := offersapi.ProductBillingModel(*billingModel)
		p.BillingModel = &model
	}
	if componentKind != nil {
		kind := offersapi.ProductComponentKind(*componentKind)
		p.ComponentKind = &kind
	}
	if taxCategory != nil {
		category := offersapi.ProductTaxCategory(*taxCategory)
		p.TaxCategory = &category
	}
	p.Id = openapi_types.UUID(id)
	p.DefaultTaxRate = rate
	p.CapturedBy = &capturedBy
	p.Version = &version
	return p, nil
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The offer read paths: single-row get (with nested lines + derived
// line figures), the per-deal keyset list, and the one column list +
// scanner every offer read shares. Line net/tax/total are never stored —
// they are re-derived by the totals engine at read time, so the wire
// always shows exactly what the engine computes.

package deals

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// GetOffer reads one offer with its lines, after the deal row-scope check.
func (s *Store) GetOffer(ctx context.Context, id ids.OfferID, archived storekit.ArchivedFilter) (offersapi.Offer, error) {
	if err := auth.Require(ctx, "offer", principal.ActionRead); err != nil {
		return offersapi.Offer{}, err
	}
	var out offersapi.Offer
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := visibleOffer(ctx, tx, id, archived); err != nil {
			return err
		}
		var err error
		out, err = readOfferWithLines(ctx, tx, id, archived)
		return err
	})
	return out, err
}

type ListDealOffersInput struct {
	Cursor *string
	Limit  *int
	Status *string
}

// ListDealOffers pages the live offers of one deal the caller can see.
func (s *Store) ListDealOffers(ctx context.Context, dealID ids.DealID, in ListDealOffersInput) ([]offersapi.Offer, storekit.Page, error) {
	if err := auth.Require(ctx, "offer", principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	limit := storekit.ClampLimit(in.Limit)

	var offers []offersapi.Offer
	var page storekit.Page
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		// The deal is the offer's visibility anchor. Out of the caller's row
		// scope, the whole listing answers 404, never an empty page that
		// discloses the deal exists. The scope is auth.DealChildScopeClause's, as a
		// probe that leaves out the deal grant (see visibleOffer). An archived deal still lists its offers,
		// as the single-offer read serves them. Reading them links nothing to
		// the deal.
		if err := auth.EnsureVisibleExisting(ctx, tx, dealTable, dealID.UUID); err != nil {
			return err
		}

		where := []string{"deal_id = $1", "archived_at IS NULL"}
		args := []any{dealID}
		arg := func(v any) int { args = append(args, v); return len(args) }
		extra, err := dealOffersFilters(in, arg)
		if err != nil {
			return err
		}
		where = append(where, extra...)

		rows, err := tx.Query(ctx,
			`SELECT `+offerColumns+` FROM offer WHERE `+strings.Join(where, " AND ")+
				storekit.SQLf(` ORDER BY created_at DESC, id DESC LIMIT %d`, limit+1),
			args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		if offers, err = scanOffers(rows); err != nil {
			return err
		}
		if len(offers) > limit {
			offers = offers[:limit]
			last := offers[len(offers)-1]
			next, err := storekit.EncodeCursor("offers", last.CreatedAt, ids.UUID(last.Id))
			if err != nil {
				return err
			}
			page = storekit.Page{HasMore: true, NextCursor: next}
		}
		// After the page is trimmed, so the extra row a cursor is computed
		// from is not probed for a response it never reaches.
		if err := withholdUnreadableBuyer(ctx, tx, offers); err != nil {
			return err
		}
		if err := attachOfferLines(ctx, tx, offers); err != nil {
			return err
		}
		return withholdOfferMoney(ctx, tx, offers)
	})
	if offers == nil {
		offers = []offersapi.Offer{}
	}
	return offers, page, err
}

// dealOffersFilters renders the status/cursor list filters, binding each
// value through arg.
func dealOffersFilters(in ListDealOffersInput, arg func(any) int) ([]string, error) {
	var where []string
	if in.Status != nil && *in.Status != "" {
		where = append(where, storekit.SQLf("status = $%d", arg(*in.Status)))
	}
	if in.Cursor != nil && *in.Cursor != "" {
		c, err := storekit.DecodeCursor("offers", *in.Cursor)
		if err != nil {
			return nil, err
		}
		where = append(where, storekit.SQLf("(created_at, id) < ($%d, $%d)", arg(c.CreatedAt), arg(c.ID)))
	}
	return where, nil
}

// scanOffers drains an offer result set into rows (line items attached
// separately).
func scanOffers(rows pgx.Rows) ([]offersapi.Offer, error) {
	var offers []offersapi.Offer
	for rows.Next() {
		o, err := scanOffer(rows)
		if err != nil {
			return nil, err
		}
		offers = append(offers, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return offers, nil
}

// attachOfferLines loads and nests each offer's derived line items.
func attachOfferLines(ctx context.Context, tx pgx.Tx, offers []offersapi.Offer) error {
	for i := range offers {
		lines, err := readOfferLines(ctx, tx, ids.From[ids.OfferKind](ids.UUID(offers[i].Id)))
		if err != nil {
			return err
		}
		offers[i].LineItems = &lines
	}
	return nil
}

const offerColumns = `id, deal_id, offer_number, revision, status, currency,
	buyer_company_id, buyer_snapshot, issuer_snapshot, valid_until, intro_text, terms_text,
	net_minor, tax_minor, gross_minor, fx_rate_to_base::text, fx_rate_date, pdf_asset_ref,
	template_id, accepted_at, source, captured_by, version, created_at, updated_at, archived_at, legal_entity_id, language, source_commercial_revision`

// withholdUnreadableBuyer removes an offer's buyer company from the
// response when the caller could not open that company.
//
// An offer is anchored on its DEAL, and every seat of the workspace reads
// every deal — a deal is customer identity. The company it points at is
// not: capture privacy makes a company private to the colleague who
// captured it. So an offer read hands back a reference the reader's own
// company read would refuse, which is the existence oracle
// unreadableReferences closes on the deal itself.
//
// THREE fields go together. buyer_company_id is an id. buyer_snapshot is the
// buyer's legal block frozen at send time — display name, and where the record
// carries one, legal name. pdf_asset_ref names the stored rendering, printed once
// for every reader and silent on whether its renderer could open the buyer.
// Leaving either of the last two beside a withheld id hands back the name of a
// company whose id was judged too much to disclose. A new buyer retires the
// rendering (retireRenderingOnBuyerChange), so the buyer judged here is its own.
//
// The write path has enforced this rule for the explicit case all along:
// resolveBuyerCompany gates a client-supplied buyer_company_id with
// auth.EnsureLinkTarget. What it does not gate is the INHERITED one — an offer
// created without a buyer takes the deal's company, which is how an
// unreadable reference gets onto an offer in the first place.
//
// ONE statement for the whole page, never a probe per row.
func withholdUnreadableBuyer(ctx context.Context, tx pgx.Tx, offers []offersapi.Offer) error {
	companyIDs := make([]ids.UUID, 0, len(offers))
	for _, o := range offers {
		if o.BuyerCompanyId != nil {
			companyIDs = append(companyIDs, ids.UUID(*o.BuyerCompanyId))
		}
	}
	// VisibleSubset answers an empty list without a round trip, so a page of
	// offers that names no company pays for nothing.
	visible, err := auth.VisibleSubset(ctx, tx, "company", companyIDs)
	if err != nil {
		return err
	}
	for i := range offers {
		if offers[i].BuyerCompanyId == nil || visible[ids.UUID(*offers[i].BuyerCompanyId)] {
			continue
		}
		offers[i].BuyerCompanyId = nil
		offers[i].BuyerSnapshot = nil
		offers[i].PdfAssetRef = nil
	}
	return nil
}

// withholdUnreadableBuyerOn is the single-offer spelling, and it exists so the
// two callers cannot get the read-back wrong: a slice literal copies the offer,
// so withholding against `[]Offer{offer}` mutates the copy and leaves the
// caller's own value carrying the reference. That failure is silent — the read
// path keeps working and the buyer is still there.
func withholdUnreadableBuyerOn(ctx context.Context, tx pgx.Tx, offer *offersapi.Offer) error {
	single := []offersapi.Offer{*offer}
	if err := withholdUnreadableBuyer(ctx, tx, single); err != nil {
		return err
	}
	*offer = single[0]
	return nil
}

// BuyerNotReadableError refuses a render or a send of an offer whose buyer
// company the caller cannot read. A copy without the buyer block would be a
// contract that names nobody. A missing buyer, a row-scope miss and a missing
// object grant all answer this one error, so the refusal tells them apart
// to no one.
type BuyerNotReadableError struct{}

func (e *BuyerNotReadableError) Error() string {
	code, message := e.MessageFault()
	return code + ": " + message
}

// Unwrap keeps the refusal on the 403 row of the sentinel table.
func (e *BuyerNotReadableError) Unwrap() error { return apperrors.ErrPermissionDenied }

// MessageFault says what to do without naming the company.
func (e *BuyerNotReadableError) MessageFault() (code, message string) {
	return "permission_denied", "The buyer company of this offer is not readable for you, so it cannot be " +
		"rendered or sent by you. Ask the company's owner to share it with you, or ask an administrator " +
		"to grant you company read."
}

// readReadableBuyer reads the buyer company's names under the caller's company
// grant and row scope, in the one statement that returns them. A scope miss and
// a read are one answer, so a revoke between a check and a read cannot let a
// name out. Render and send both take the block from here. It is nil, with no
// error, for an offer that names no company.
//
// A missing grant, a row-scope miss and a missing row all answer
// BuyerNotReadableError. An archived company stays readable, as it is for the
// company read with include_archived.
func readReadableBuyer(ctx context.Context, tx pgx.Tx, offer offersapi.Offer) (map[string]any, error) {
	if offer.BuyerCompanyId == nil {
		return nil, nil //nolint:nilnil // a nil block is an offer that names no buyer, which renders and sends without one
	}
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil, &BuyerNotReadableError{}
		}
		return nil, err
	}
	args := []any{ids.UUID(*offer.BuyerCompanyId)}
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, "company", "", arg)
	if err != nil {
		return nil, err
	}
	query := `SELECT display_name, legal_name FROM company WHERE id = $1`
	if scope != "" {
		query += ` AND ` + scope
	}
	var displayName string
	var legalName *string
	switch err := tx.QueryRow(ctx, query, args...).Scan(&displayName, &legalName); {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, &BuyerNotReadableError{}
	case err != nil:
		return nil, fmt.Errorf("read buyer company: %w", err)
	}
	block := map[string]any{filterCompanyID: offer.BuyerCompanyId.String(), "display_name": displayName}
	if legalName != nil {
		block["legal_name"] = *legalName
	}
	return block, nil
}

func readOffer(ctx context.Context, tx pgx.Tx, id ids.OfferID, archived storekit.ArchivedFilter) (offersapi.Offer, error) {
	q := `SELECT ` + offerColumns + ` FROM offer WHERE id = $1`
	if archived == storekit.LiveOnly {
		q += ` AND archived_at IS NULL`
	}
	o, err := scanOffer(tx.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return offersapi.Offer{}, apperrors.ErrNotFound
	}
	return o, err
}

// readOfferWithLines is readOffer plus the nested line items — the shape
// every offer response returns, and therefore where the buyer reference is
// withheld.
//
// NOT in readOffer, deliberately. That one is also the read the WRITE paths
// take their current state from: sendSnapshots freezes the buyer's legal block
// from the offer it is handed, so an offer withheld before the freeze would
// record a blank legal buyer — destroying the evidence rather than protecting
// it. The rule is about what leaves the server, so it is applied where things
// leave.
func readOfferWithLines(ctx context.Context, tx pgx.Tx, id ids.OfferID, archived storekit.ArchivedFilter) (offersapi.Offer, error) {
	offer, err := readOffer(ctx, tx, id, archived)
	if err != nil {
		return offersapi.Offer{}, err
	}
	if err := withholdUnreadableBuyerOn(ctx, tx, &offer); err != nil {
		return offersapi.Offer{}, err
	}
	lines, err := readOfferLines(ctx, tx, id)
	if err != nil {
		return offersapi.Offer{}, err
	}
	offer.LineItems = &lines
	// The two recurring figures are DERIVED at read, never stored. Storing them
	// would make a third copy of the same arithmetic that could disagree with
	// the line list a reader is looking at, and the line list is what the buyer
	// signed.
	recurring, err := OfferRecurringTotals(recurringInputsOf(lines))
	if err != nil {
		return offersapi.Offer{}, fmt.Errorf("derive recurring totals: %w", err)
	}
	offer.ArrMinor = &recurring.ArrMinor
	offer.NetTcvMinor = &recurring.NetTcvMinor
	one := []offersapi.Offer{offer}
	if err := withholdOfferMoney(ctx, tx, one); err != nil {
		return offersapi.Offer{}, err
	}
	return one[0], nil
}

// recurringInputsOf turns the read lines back into what the recurring engine
// consumes. It reads the WIRE line rather than the row a second time, so the
// figures are derived from exactly what the caller is being shown.
func recurringInputsOf(lines []offersapi.OfferLineItem) []RecurringLineInput {
	out := make([]RecurringLineInput, 0, len(lines))
	for _, l := range lines {
		in := RecurringLineInput{
			Line: OfferLineInput{
				Quantity:       formatQuantity(l.Quantity),
				UnitPriceMinor: l.UnitPriceMinor,
				DiscountPct:    formatPct(l.DiscountPct),
				TaxRate:        formatPct(l.TaxRate),
			},
			IntervalCount: l.IntervalCount,
		}
		if l.BillingModel != nil {
			in.BillingModel = string(*l.BillingModel)
		}
		if l.BillingIntervalMonths != nil {
			// The contract generates the cadence as its own named integer
			// type, because the schema enumerates the four values it admits.
			months := int(*l.BillingIntervalMonths)
			in.IntervalMonths = &months
		}
		out = append(out, in)
	}
	return out
}

func scanOffer(row pgx.Row) (offersapi.Offer, error) {
	var o offersapi.Offer
	var id, dealID ids.UUID
	var buyerCompanyID, templateID, legalEntityID *ids.UUID
	var offerNumber string
	var revision int
	var status string
	var buyerSnapshot, issuerSnapshot *map[string]any
	var validUntil, fxRateDate *time.Time
	var netMinor, taxMinor, grossMinor int64
	var capturedBy string
	var version int64

	err := row.Scan(&id, &dealID, &offerNumber, &revision, &status, &o.Currency,
		&buyerCompanyID, &buyerSnapshot, &issuerSnapshot, &validUntil, &o.IntroText, &o.TermsText,
		&netMinor, &taxMinor, &grossMinor, &o.FxRateToBase, &fxRateDate, &o.PdfAssetRef,
		&templateID, &o.AcceptedAt, &o.Source, &capturedBy, &version, &o.CreatedAt, &o.UpdatedAt, &o.ArchivedAt, &legalEntityID, &o.Language, &o.SourceCommercialRevision)
	if err != nil {
		return o, err
	}

	o.Id = openapi_types.UUID(id)
	o.DealId = openapi_types.UUID(dealID)
	o.BuyerCompanyId = (*openapi_types.UUID)(buyerCompanyID)
	o.TemplateId = (*openapi_types.UUID)(templateID)
	o.LegalEntityId = (*openapi_types.UUID)(legalEntityID)
	o.OfferNumber = &offerNumber
	o.Revision = &revision
	o.Status = offersapi.OfferStatus(status)
	o.BuyerSnapshot = buyerSnapshot
	o.IssuerSnapshot = issuerSnapshot
	if validUntil != nil {
		o.ValidUntil = &openapi_types.Date{Time: *validUntil}
	}
	if fxRateDate != nil {
		o.FxRateDate = &openapi_types.Date{Time: *fxRateDate}
	}
	o.NetMinor = &netMinor
	o.TaxMinor = &taxMinor
	o.GrossMinor = &grossMinor
	o.CapturedBy = &capturedBy
	o.Version = &version
	return o, nil
}

func readOfferLines(ctx context.Context, tx pgx.Tx, offerID ids.OfferID) ([]offersapi.OfferLineItem, error) {
	rows, err := tx.Query(ctx,
		`SELECT id, position, product_id, description, unit, quantity::text, unit_price_minor,
		        discount_pct::text, tax_rate::text, evidence, price_grounded, version, created_at, updated_at,
		        billing_model, billing_interval_months, interval_count, tax_category, source_deal_line_id
		 FROM offer_line_item WHERE offer_id = $1 ORDER BY position, id`, offerID)
	if err != nil {
		return nil, fmt.Errorf("read offer lines: %w", err)
	}
	defer rows.Close()

	lines := []offersapi.OfferLineItem{}
	for rows.Next() {
		var l offersapi.OfferLineItem
		var id ids.UUID
		var productID *ids.UUID
		var quantity, discount, taxRate string
		var evidence *map[string]any
		var priceGrounded bool
		var version int64
		var billingModel, taxCategory *string
		if err := rows.Scan(&id, &l.Position, &productID, &l.Description, &l.Unit, &quantity,
			&l.UnitPriceMinor, &discount, &taxRate, &evidence, &priceGrounded, &version, &l.CreatedAt, &l.UpdatedAt,
			&billingModel, &l.BillingIntervalMonths, &l.IntervalCount, &taxCategory, &l.SourceDealLineId); err != nil {
			return nil, err
		}
		if billingModel != nil {
			model := offersapi.OfferLineItemBillingModel(*billingModel)
			l.BillingModel = &model
		}
		if taxCategory != nil {
			category := offersapi.OfferLineItemTaxCategory(*taxCategory)
			l.TaxCategory = &category
		}
		fig, err := LineTotals(OfferLineInput{
			Quantity: quantity, UnitPriceMinor: l.UnitPriceMinor, DiscountPct: discount, TaxRate: taxRate,
		})
		if err != nil {
			return nil, fmt.Errorf("derive line totals: %w", err)
		}
		l.Id = openapi_types.UUID(id)
		l.ProductId = (*openapi_types.UUID)(productID)
		l.Evidence = evidence
		l.PriceGrounded = &priceGrounded
		l.Version = &version
		l.LineNetMinor = &fig.NetMinor
		l.LineTaxMinor = &fig.TaxMinor
		l.LineTotalMinor = &fig.TotalMinor
		if l.Quantity, err = parseWireDecimal("quantity", quantity); err != nil {
			return nil, err
		}
		if l.DiscountPct, err = parseWireDecimal("discount_pct", discount); err != nil {
			return nil, err
		}
		if l.TaxRate, err = parseWireDecimal("tax_rate", taxRate); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

// parseWireDecimal renders a DB numeric (exact ::text) as the contract's
// float64. The scale is ≤3 decimal places over ≤14 digits, well inside
// float64's exact round-trip range — the engine itself never consumes
// the float, only the wire does.
func parseWireDecimal(field, value string) (float64, error) {
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("%s is not numeric: %w", field, err)
	}
	return v, nil
}

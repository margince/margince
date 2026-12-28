// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const billingMonthsField = "billing_months"

func winBillingLine(total int64, months int, model string) (AddDealLineInput, int64, error) {
	if total < 0 {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: amountField, Reason: "Enter the total for the whole contract."}
	}
	if model == BillingOneTime && months > 1 {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: billingMonthsField, Reason: "One-time billing has no contract length. Remove the number of months."}
	}
	if months < 1 || months > 1200 {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: billingMonthsField, Reason: "Choose a contract length from 1 to 1200 months."}
	}
	line := AddDealLineInput{Description: new("Contract"), Quantity: new("1"), UnitPriceMinor: &total, BillingModel: &model, TaxRate: new("0")}
	switch model {
	case BillingOneTime:
	case BillingRecurring:
		rounded, err := minorFromBig(roundHalfUp(new(big.Rat).SetFrac(big.NewInt(total), big.NewInt(int64(months)))), "unit_price_minor", amountField, billingMonthsField)
		if err != nil {
			return AddDealLineInput{}, 0, err
		}
		line.UnitPriceMinor, line.IntervalMonths, line.IntervalCount = &rounded, new(1), &months
	default:
		return AddDealLineInput{}, 0, &BillingShapeError{Field: missingBillingModel, Reason: "Choose one-time or monthly billing."}
	}
	figures, err := DealLineTotals(DealLineInput{Quantity: line.Quantity, UnitPriceMinor: line.UnitPriceMinor, DiscountPct: zeroPct, TaxRate: line.TaxRate, BillingModel: line.BillingModel, IntervalMonths: line.IntervalMonths, IntervalCount: line.IntervalCount})
	if err != nil {
		return AddDealLineInput{}, 0, err
	}
	return line, *figures.CommittedNetMinor, nil
}

// BillingPreviewInput describes the proposed contract total and billing schedule.
type BillingPreviewInput struct {
	SingleLine  bool
	Months      int
	Model       string
	AmountMinor *int64
	Currency    *string
}

// PreviewWinBilling calculates rounded billing without changing the deal.
func (s *Store) PreviewWinBilling(ctx context.Context, id ids.DealID, in BillingPreviewInput) (dealsapi.WinBillingPreview, error) {
	var out dealsapi.WinBillingPreview
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return out, err
	}
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisible(ctx, tx, dealTable, id.UUID); err != nil {
			return err
		}
		readable, err := dealAmountReadable(ctx, tx, id)
		if err != nil {
			return err
		}
		currencyReadable, err := dealCurrencyReadable(ctx, tx, id)
		if err != nil {
			return err
		}
		if !readable || !currencyReadable {
			return apperrors.ErrPermissionDenied
		}
		head, err := readDealCommercialHead(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.AmountMinor != nil {
			head.AmountMinor = in.AmountMinor
		}
		if in.Currency != nil {
			head.Currency = in.Currency
		}
		if head.AmountMinor == nil || head.Currency == nil {
			return &BillingShapeError{Field: amountField, Reason: "Enter a contract total and currency first."}
		}
		answer := commercialBillingInput{BillingMonths: &in.Months, BillingModel: &in.Model}
		var plan billingPlan
		if in.SingleLine {
			plan, err = allocateBilling(*head.AmountMinor, *head.Currency, nil, answer)
		} else {
			plan, err = planWinBilling(ctx, tx, id, head, answer)
		}
		if err != nil {
			return err
		}
		out = dealsapi.WinBillingPreview{UnitPriceMinor: plan.unit, ContractTotalMinor: plan.total, DifferenceMinor: plan.total - *head.AmountMinor, Currency: *head.Currency}
		return nil
	})
	return out, err
}

type commercialBillingInput struct {
	BillingMonths              *int
	BillingModel               *string
	ConfirmedBillingTotalMinor *int64
	IfVersion                  *int64
}

func billingFromAdvance(in AdvanceDealInput) commercialBillingInput {
	return commercialBillingInput{BillingMonths: in.BillingMonths, BillingModel: in.BillingModel, ConfirmedBillingTotalMinor: in.ConfirmedBillingTotalMinor, IfVersion: in.IfVersion}
}

func (s *Store) prepareWinCommercial(ctx context.Context, tx pgx.Tx, id ids.DealID, current *commonapi.Deal, in *commercialBillingInput) error {
	if in.BillingMonths == nil && in.BillingModel == nil {
		return nil
	}
	if err := requireBillingReadable(ctx, tx, id); err != nil {
		return err
	}
	head, err := readDealCommercialHead(ctx, tx, id)
	if err != nil {
		return err
	}
	lines, err := readDealLineRows(ctx, tx, id)
	if err != nil {
		return err
	}
	if len(lines) > 0 {
		return &BillingShapeError{Field: missingBillingModel, Reason: "Change billing on the existing product lines."}
	}
	plan, err := confirmedWinBilling(ctx, tx, id, head, *in)
	if err != nil {
		return err
	}
	if err := storekit.EnsureIfMatch(ctx, tx, dealTable, id.UUID, in.IfVersion); err != nil {
		return err
	}
	open, err := openWinDealLines(ctx, tx, id, head.Revision)
	if err != nil {
		return err
	}
	changes := make([]lineChange, 0, len(plan.lines))
	position := nextDealLinePosition(open.Lines)
	for _, input := range plan.lines {
		if input.ProductID == nil {
			input.Description = &current.Name
		}
		line, err := s.resolveNewDealLine(ctx, tx, *head.Currency, input)
		if err != nil {
			return err
		}
		line.Position = position
		position++
		if err := insertDealLine(ctx, tx, id, line); err != nil {
			return err
		}
		changes = append(changes, lineChange{Kind: "added", After: &line})
	}
	if err := s.settleDealLines(ctx, tx, open, changes...); err != nil {
		return err
	}
	*current, err = readDeal(ctx, tx, id, storekit.LiveOnly, nil)
	// The original version was checked under this row lock before the line writer advanced it.
	in.IfVersion = nil
	return err
}

type billingPlan struct {
	lines       []AddDealLineInput
	unit, total int64
}

func confirmedWinBilling(ctx context.Context, tx pgx.Tx, id ids.DealID, head dealCommercialHead, in commercialBillingInput) (billingPlan, error) {
	plan, err := planWinBilling(ctx, tx, id, head, in)
	if err != nil {
		return billingPlan{}, err
	}
	if plan.total != *head.AmountMinor && (in.ConfirmedBillingTotalMinor == nil || *in.ConfirmedBillingTotalMinor != plan.total) {
		return billingPlan{}, &BillingShapeError{Field: "confirmed_billing_total_minor", Reason: "Preview and confirm the rounded contract total before saving."}
	}
	return plan, nil
}

func planWinBilling(ctx context.Context, tx pgx.Tx, id ids.DealID, head dealCommercialHead, in commercialBillingInput) (billingPlan, error) {
	if head.AmountMinor == nil || head.Currency == nil {
		return billingPlan{}, &BillingShapeError{Field: amountField, Reason: "Enter a contract total and currency first."}
	}
	products, err := readDealProducts(ctx, tx, id)
	if err != nil {
		return billingPlan{}, err
	}
	if len(products) > 0 {
		if err := auth.Require(ctx, "product", principal.ActionRead); err != nil {
			return billingPlan{}, err
		}
	}
	return allocateBilling(*head.AmountMinor, *head.Currency, products, in)
}

func allocateBilling(amount int64, currency string, products []dealsapi.DealProduct, in commercialBillingInput) (billingPlan, error) {
	if in.BillingModel == nil || (in.BillingMonths == nil && *in.BillingModel != BillingOneTime) {
		return billingPlan{}, &BillingShapeError{Field: billingMonthsField, Reason: "Choose the contract length and billing."}
	}
	months := 1
	if in.BillingMonths != nil {
		months = *in.BillingMonths
	}
	remaining, missing, err := allocationRemainder(amount, currency, products)
	if err != nil {
		return billingPlan{}, err
	}
	plan := billingPlan{}
	total, unit := new(big.Int), new(big.Int)
	count := len(products)
	if missing < 0 && (remaining != 0 || count == 0) {
		count++
	}
	for i := 0; i < count; i++ {
		share := remaining
		if i < len(products) && i != missing {
			share = *products[i].AmountMinor
		}
		line, rounded, err := winBillingLine(share, months, *in.BillingModel)
		if err != nil {
			return billingPlan{}, err
		}
		if i < len(products) {
			line.Description = &products[i].ProductName
			line.ProductID = new(ids.From[ids.ProductKind](ids.UUID(products[i].ProductId)))
			line.fromAllocation = true
		}
		plan.lines = append(plan.lines, line)
		total.Add(total, big.NewInt(rounded))
		unit.Add(unit, big.NewInt(*line.UnitPriceMinor))
	}
	plan.total, err = minorFromBig(total, "contract_total_minor", amountField, billingMonthsField)
	if err != nil {
		return billingPlan{}, err
	}
	plan.unit, err = minorFromBig(unit, "unit_price_minor", amountField, billingMonthsField)
	return plan, err
}

func previewWinCommercial(ctx context.Context, tx pgx.Tx, id ids.DealID, current *commonapi.Deal, in AdvanceDealInput) (bool, error) {
	if in.BillingMonths == nil && in.BillingModel == nil {
		return false, nil
	}
	if err := requireBillingReadable(ctx, tx, id); err != nil {
		return false, err
	}
	lines, err := readDealLineRows(ctx, tx, id)
	if err != nil {
		return false, err
	}
	if len(lines) > 0 {
		return false, &BillingShapeError{Field: missingBillingModel, Reason: "Change billing on the existing product lines."}
	}
	head, err := readDealCommercialHead(ctx, tx, id)
	if err != nil {
		return false, err
	}
	plan, err := confirmedWinBilling(ctx, tx, id, head, billingFromAdvance(in))
	if err != nil {
		return false, err
	}
	current.AmountMinor = &plan.total
	return true, nil
}

func (s *Store) prepareStageCommercial(ctx context.Context, tx pgx.Tx, id ids.DealID, current *commonapi.Deal, in *AdvanceDealInput) error {
	if err := ensureWorkStartReadable(ctx, tx, id, in.WorkStartsOn != nil); err != nil {
		return err
	}
	if in.closedAt != nil {
		return nil
	}
	billing := billingFromAdvance(*in)
	if err := s.prepareWinCommercial(ctx, tx, id, current, &billing); err != nil {
		return err
	}
	in.IfVersion = billing.IfVersion
	return nil
}

func setDealWorkStart(p *storekit.Patch, current commonapi.Deal, start *time.Time) {
	if start != nil {
		p.SetDate("work_starts_on", storekit.PlainDate(current.WorkStartsOn), start)
	}
}

func ensureWorkStartReadable(ctx context.Context, tx pgx.Tx, id ids.DealID, writing bool) error {
	if !writing {
		return nil
	}
	readable, err := dealFieldReadable(ctx, tx, id, "work_starts_on")
	if err != nil {
		return err
	}
	if !readable {
		return apperrors.ErrPermissionDenied
	}
	return nil
}

func requireBillingReadable(ctx context.Context, tx pgx.Tx, id ids.DealID) error {
	amount, err := dealAmountReadable(ctx, tx, id)
	if err != nil {
		return err
	}
	currency, err := dealCurrencyReadable(ctx, tx, id)
	if err != nil {
		return err
	}
	if !amount || !currency {
		return apperrors.ErrPermissionDenied
	}
	return nil
}

func allocationRemainder(amount int64, currency string, products []dealsapi.DealProduct) (int64, int, error) {
	remaining := amount
	missing := -1
	for i, product := range products {
		if product.AmountMinor == nil {
			if missing >= 0 {
				return 0, -1, &BillingShapeError{Field: amountField, Reason: "Enter the amounts for the products before choosing billing."}
			}
			missing = i
			continue
		}
		if *product.AmountMinor < 0 || *product.AmountMinor > remaining || (product.Currency != nil && *product.Currency != currency) {
			return 0, -1, &BillingShapeError{Field: amountField, Reason: "Check the product amounts and currency against the contract total."}
		}
		remaining -= *product.AmountMinor
	}

	return remaining, missing, nil
}

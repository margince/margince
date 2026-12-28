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

func winBillingLine(total int64, months int, model string) (AddDealLineInput, int64, error) {
	if total < 0 {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: amountField, Reason: "Enter the total for the whole contract."}
	}
	if months < 1 || months > 1200 {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: "billing_months", Reason: "Choose a contract length from 1 to 1200 months."}
	}
	line := AddDealLineInput{Description: new("Contract"), Quantity: new("1"), UnitPriceMinor: &total, BillingModel: &model, TaxRate: new("0")}
	switch model {
	case BillingOneTime:
	case BillingRecurring:
		rounded, err := minorFromBig(roundHalfUp(new(big.Rat).SetFrac(big.NewInt(total), big.NewInt(int64(months)))), "unit_price_minor", amountField, "billing_months")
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
		line, total, err := winBillingLine(*head.AmountMinor, in.Months, in.Model)
		if err != nil {
			return err
		}
		out = dealsapi.WinBillingPreview{UnitPriceMinor: *line.UnitPriceMinor, ContractTotalMinor: total, DifferenceMinor: total - *head.AmountMinor, Currency: *head.Currency}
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
	input, _, err := plannedWinLine(head, *in)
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
	input.Description = &current.Name
	line, err := s.resolveNewDealLine(ctx, tx, *head.Currency, input)
	if err != nil {
		return err
	}
	line.Position = nextDealLinePosition(open.Lines)
	if err := insertDealLine(ctx, tx, id, line); err != nil {
		return err
	}
	if err := s.settleDealLines(ctx, tx, open, lineChange{Kind: "added", After: &line}); err != nil {
		return err
	}
	*current, err = readDeal(ctx, tx, id, storekit.LiveOnly, nil)
	// The original version was checked under this row lock before the line writer advanced it.
	in.IfVersion = nil
	return err
}

func plannedWinLine(head dealCommercialHead, in commercialBillingInput) (AddDealLineInput, int64, error) {
	if in.BillingMonths == nil || in.BillingModel == nil {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: "billing_months", Reason: "Choose the contract length and billing."}
	}
	if head.AmountMinor == nil || head.Currency == nil {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: amountField, Reason: "Enter a contract total and currency first."}
	}
	input, total, err := winBillingLine(*head.AmountMinor, *in.BillingMonths, *in.BillingModel)
	if err != nil {
		return AddDealLineInput{}, 0, err
	}
	if total != *head.AmountMinor && (in.ConfirmedBillingTotalMinor == nil || *in.ConfirmedBillingTotalMinor != total) {
		return AddDealLineInput{}, 0, &BillingShapeError{Field: "confirmed_billing_total_minor", Reason: "Preview and confirm the rounded contract total before saving."}
	}
	return input, total, nil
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
	_, total, err := plannedWinLine(head, billingFromAdvance(in))
	if err != nil {
		return false, err
	}
	current.AmountMinor = &total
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

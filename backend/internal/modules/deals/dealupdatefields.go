// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// setDealName sets a supplied name, refusing a blank or over-long one.
func setDealName(p *storekit.Patch, current commonapi.Deal, supplied *string) error {
	if supplied == nil {
		return nil
	}
	name, err := httperr.RequireNonBlank("name", *supplied)
	if err != nil {
		return err
	}
	if err := dealNameWithin(name); err != nil {
		return err
	}
	p.Set(dealNameColumn, current.Name, name)
	return nil
}

// setDealDescription sets a supplied description, refusing an over-long one.
func setDealDescription(p *storekit.Patch, current commonapi.Deal, supplied *string) error {
	if supplied == nil {
		return nil
	}
	if err := dealDescriptionWithin(supplied); err != nil {
		return err
	}
	p.Set("description", current.Description, *supplied)
	return nil
}

// setHumanWinProbability records a person's win probability. A closed deal's
// chance is settled, so it refuses one there.
func setHumanWinProbability(p *storekit.Patch, current commonapi.Deal, supplied *int) error {
	if supplied == nil {
		return nil
	}
	if string(current.Status) != string(DealOpen) {
		return &ProbabilityFixedWhenClosedError{}
	}
	stored, storedBy := storedWinProbability(current)
	setWinProbability(p, stored, storedBy, supplied, SourceHuman)
	return nil
}

// setMovedForecastFields sets the amount, currency and ARR only where the
// request moves them, because a forecast is read from these three.
func setMovedForecastFields(p *storekit.Patch, current commonapi.Deal, in UpdateDealInput) {
	if moved(current.AmountMinor, in.AmountMinor) {
		p.Set(amountField, current.AmountMinor, *in.AmountMinor)
	}
	if moved(current.Currency, in.Currency) {
		p.Set(currencyField, current.Currency, *in.Currency)
	}
	if moved(current.ExpectedArrMinor, in.ExpectedArrMinor) {
		p.Set(arrField, current.ExpectedArrMinor, *in.ExpectedArrMinor)
	}
}

// setExpectedClose sets a supplied close date. An open deal never claims a
// past one (INV-CLOSE-PAST); a closed deal keeps its historical date editable.
//
// A person sending the date confirms it, so the provisional flag clears and
// Commit stops leaving the deal out. Re-sending the date unchanged confirms it too.
func (s *Store) setExpectedClose(ctx context.Context, tx pgx.Tx, p *storekit.Patch, current commonapi.Deal, supplied *time.Time) error {
	if supplied == nil {
		return nil
	}
	if string(current.Status) == string(DealOpen) {
		if err := s.rejectPastCloseDate(ctx, tx, supplied); err != nil {
			return err
		}
	}
	if current.ExpectedCloseDate == nil || !current.ExpectedCloseDate.Equal(*supplied) {
		p.SetDate(closeDateField, storekit.PlainDate(current.ExpectedCloseDate), supplied)
	}
	if current.CloseDateProvisional != nil && *current.CloseDateProvisional {
		p.Set("close_date_provisional", true, false)
	}
	return nil
}

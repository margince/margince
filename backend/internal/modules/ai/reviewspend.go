// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	homeFraming       = 2048
	homeMonthMicroUSD = 3_000_000
	homeReaderParam   = "reader"
	homeMonthParam    = "month"
)

type homeAccountKey struct{}

type homeAccount struct {
	rates  *RateStore
	reader string
	limit  int64
}

// WithHomeAccount charges the reader even when a worker runs the review.
func WithHomeAccount(ctx context.Context, s *RateStore, reader string, historyOnly bool) context.Context {
	limit := int64(homeMonthMicroUSD)
	if historyOnly {
		limit = 2_000_000
	}
	return context.WithValue(ctx, homeAccountKey{}, homeAccount{s, reader, limit})
}

func homeMonth(now time.Time) string { return now.UTC().Format("2006-01") + "-01" }

// Near the ceiling ask for an answer on the first turn. The atomic reservation
// still decides whether that call fits when another worker spends concurrently.
func homeTurns(ctx context.Context, now time.Time, steps int, cost int64) (int, error) {
	a, ok := ctx.Value(homeAccountKey{}).(homeAccount)
	if !ok || cost == 0 {
		return steps, nil
	}
	var spent int64
	err := a.rates.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE((
			SELECT charged_microusd FROM home_review_spend
			WHERE reader_id = @reader AND billing_month = @month), 0)`, pgx.NamedArgs{homeReaderParam: a.reader, homeMonthParam: homeMonth(now)}).Scan(&spent)
	})
	if err != nil {
		return 0, fmt.Errorf("read Home balance: %w", err)
	}
	if spent >= a.limit {
		return 0, ErrBudgetDeferred
	}
	if a.limit-spent < cost {
		return 1, nil
	}
	return steps, nil
}

var errHomeReservation = errors.New("cannot reserve Home review cost")

type homeHold struct {
	account homeAccount
	month   string
	rate    ModelRate
	amount  int64
}

// Reserve each paid rung separately, after cache lookup and before dispatch.
func (r *Router) reserveHome(ctx context.Context, task Task, route routeMeta, req model.Request, now time.Time) (homeHold, error) {
	if task != TaskHomeReview || route.provider == ProviderFake {
		return homeHold{}, nil
	}
	// Offline certification runs against an in-memory meter without a reader.
	if _, local := r.meter.(*memoryMeter); local {
		return homeHold{}, nil
	}
	account, ok := ctx.Value(homeAccountKey{}).(homeAccount)
	if !ok || account.reader == "" {
		return homeHold{}, errors.New("missing Home review account")
	}
	if !pricedTextRequest(req) {
		return homeHold{}, ErrBudgetDeferred
	}
	hold := homeHold{account: account, month: homeMonth(now)}
	err := account.rates.db.Tx(ctx, func(tx pgx.Tx) error {
		rate, err := rateForInTx(ctx, tx, route.provider, route.model, now)
		if err != nil {
			return err
		}
		if rate == nil {
			return errors.New("missing Home review rate")
		}
		hold.rate = *rate
		hold.amount = homeReservation(*rate, req)
		if hold.amount < 0 || hold.amount > account.limit {
			return ErrBudgetDeferred
		}
		if hold.amount == 0 {
			return nil
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO home_review_spend AS s (reader_id, billing_month, charged_microusd)
			VALUES (@reader, @month, @amount)
			ON CONFLICT (reader_id) DO UPDATE SET
				billing_month = EXCLUDED.billing_month,
				charged_microusd = EXCLUDED.charged_microusd +
					CASE WHEN s.billing_month = EXCLUDED.billing_month THEN s.charged_microusd ELSE 0 END
			WHERE s.billing_month < EXCLUDED.billing_month OR
				(s.billing_month = EXCLUDED.billing_month AND s.charged_microusd <= @balance)`,
			pgx.NamedArgs{homeReaderParam: account.reader, homeMonthParam: hold.month, "amount": hold.amount, "balance": account.limit - hold.amount})
		if err != nil {
			return fmt.Errorf("reserve Home spend: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrBudgetDeferred
		}
		return nil
	})
	return hold, err
}

func pricedTextRequest(req model.Request) bool {
	return req.MaxTokens > 0 && len(req.Attachments) == 0 && len(req.Tools) == 0
}

// Budget one token per UTF-8 byte plus protocol framing, including both price bands.
func homeReservation(rate ModelRate, req model.Request) int64 {
	input := len(req.System) + len(req.ResponseSchema) + homeFraming
	for _, m := range req.Messages {
		input += len(m.Content) + 64
	}
	base := rate
	base.LongContext = nil
	return max(reviewCost(base, input, req.MaxTokens), reviewCost(rate, input, req.MaxTokens))
}

// A timeout or crash cannot prove the provider charged nothing. Keep the hold.
func (h homeHold) settle(ctx context.Context, out model.Response, callErr error) error {
	if h.amount == 0 {
		return nil
	}
	var withheld interface{ Spent() model.Response }
	if errors.As(callErr, &withheld) {
		out = withheld.Spent()
	} else if callErr != nil && (out.InputTokens > 0 || out.OutputTokens > 0) {
		return nil
	}
	actual := PriceCall(usageOf(TaskHomeReview, "", out), h.rate)
	if out.InputTokens == 0 && out.OutputTokens == 0 && noGeneration(callErr) {
		actual = 0
	} else if out.InputTokens <= 0 || out.OutputTokens < 0 || (out.OutputTokens == 0 && withheld == nil) || actual < 0 {
		return nil
	}
	billing, cancel := billingContext(ctx)
	defer cancel()
	billing = database.WithoutTransactionGuard(billing)
	return h.account.rates.db.Tx(billing, func(tx pgx.Tx) error {
		_, err := tx.Exec(billing, `UPDATE home_review_spend SET charged_microusd = charged_microusd + @delta
			WHERE reader_id = @reader AND billing_month = @month`, pgx.NamedArgs{"delta": actual - h.amount, homeReaderParam: h.account.reader, homeMonthParam: h.month})
		if err != nil {
			return fmt.Errorf("settle Home spend: %w", err)
		}
		return nil
	})
}

func noGeneration(callErr error) bool {
	var refusal httpRefusal
	return refusedUncalled(callErr) || errors.As(callErr, &refusal) || classifyFailure(callErr) == failUnreachable ||
		errors.Is(callErr, ErrProviderQuota) || errors.Is(callErr, ErrProviderUnauthorized) || errors.Is(callErr, model.ErrRequestRejected) || errors.Is(callErr, errModelNotFound)
}

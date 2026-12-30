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
	homeFraming     = 2048
	homeReaderParam = "reader"
	homeMonthParam  = "month"
)

type homeAccountKey struct{}

type homeAccount struct {
	rates  *RateStore
	reader string
}

// WithHomeAccount charges the reader even when a worker runs the review.
func WithHomeAccount(ctx context.Context, s *RateStore, reader string) context.Context {
	return context.WithValue(ctx, homeAccountKey{}, homeAccount{s, reader})
}

func homeMonth(now time.Time) string { return now.UTC().Format("2006-01") + "-01" }

var errHomeReservation = errors.New("cannot reserve Home review cost")

type homeHold struct {
	account homeAccount
	month   string
	rate    ModelRate
	amount  int64
}

// A local comparison must cover every retry before dispatch, even though the
// ordinary installation's account is absent.
type comparisonBudget interface {
	ReserveComparison(context.Context, string, string, model.Request) error
}

// Reserve each paid rung separately, after cache lookup and before dispatch.
func (r *Router) reserveHome(ctx context.Context, task Task, route routeMeta, req model.Request, now time.Time) (homeHold, error) {
	if task != TaskHomeReview || route.provider == ProviderFake {
		return homeHold{}, nil
	}
	// Offline certification runs against an in-memory meter without a reader.
	if _, local := r.meter.(*memoryMeter); local {
		if trial, ok := r.calls.(comparisonBudget); ok {
			if !pricedTextRequest(req) {
				return homeHold{}, ErrBudgetDeferred
			}
			return homeHold{}, trial.ReserveComparison(ctx, route.provider, route.model, req)
		}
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
		hold.amount = HomeReservation(*rate, req)
		if hold.amount < 0 {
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
			WHERE s.billing_month <= EXCLUDED.billing_month`,
			pgx.NamedArgs{homeReaderParam: account.reader, homeMonthParam: hold.month, "amount": hold.amount})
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

// HomeReservation budgets one token per UTF-8 byte plus protocol framing, including both price bands.
func HomeReservation(rate ModelRate, req model.Request) int64 {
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
	if UnbilledRefusal(out, callErr) {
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

// UnbilledRefusal requires positive proof the provider did not generate an answer.
func UnbilledRefusal(out model.Response, callErr error) bool {
	if callErr == nil || out.InputTokens != 0 || out.OutputTokens != 0 || out.CachedTokens != 0 || out.CacheWriteTokens != 0 {
		return false
	}
	var refusal httpRefusal
	return refusedUncalled(callErr) || errors.As(callErr, &refusal) || classifyFailure(callErr) == failUnreachable ||
		errors.Is(callErr, ErrProviderQuota) || errors.Is(callErr, ErrProviderUnauthorized) || errors.Is(callErr, model.ErrRequestRejected) || errors.Is(callErr, errModelNotFound)
}

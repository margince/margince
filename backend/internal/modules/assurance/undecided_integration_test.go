// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package assurance

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// undecidedScan is a pass over one deal that raises only its decision, and only
// while reason is set.
func undecidedScan(e *scanEnv, deal string, reason *UndecidedReason) *Scanner {
	subjects := func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) {
		return []Subject{{
			DealID: deal, Owner: e.rep.String(), Currency: "EUR", Zone: time.UTC,
			HasNextStep: true, HasEconomicBuyer: true, Undecided: &Undecided{Reason: *reason},
		}}, nil
	}
	return NewScanner(e.store, subjects, previewCoverage(), DefaultConfig())
}

// decisionID is the one open decision's id and its review date.
func (e *scanEnv) decisionID(t *testing.T) (ids.UUID, *time.Time) {
	t.Helper()
	found := []Exception{{}}
	if err := e.store.InTx(e.as(), func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM assurance_exception WHERE type = $1 AND status = 'open'`,
			TypeDealUndecided).Scan(&found[0].ID); err != nil {
			return err
		}
		return MarkReviewDates(ctx, tx, found)
	}); err != nil {
		t.Fatalf("reading the decision: %v", err)
	}
	return found[0].ID, found[0].ReviewAt
}

func (e *scanEnv) deferDecision(t *testing.T, days int) {
	t.Helper()
	id, _ := e.decisionID(t)
	until := clocktest.Now(t).AddDate(0, 0, days)
	if err := e.store.Resolve(e.as(), id, Resolution{Outcome: OutcomeRemindLater, RemindAt: &until}, clocktest.Now(t)); err != nil {
		t.Fatalf("deferring: %v", err)
	}
}

func TestTheLatestDeferralOfThisOpeningSetsTheReviewDate(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	reason := UndecidedColdOutreach
	scanner := undecidedScan(e, e.seedDeal(t), &reason)
	scan := func() {
		t.Helper()
		if _, err := scanner.Scan(e.as(), clocktest.Now(t)); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	e.deferDecision(t, 60)
	e.deferDecision(t, 10)
	_, review := e.decisionID(t)
	if review == nil || review.After(clocktest.Now(t).AddDate(0, 0, 11)) {
		t.Fatalf("review date = %v, want the later answer's earlier date", review)
	}

	reason = ""
	scan()
	reason = UndecidedExpiredOffer
	scan()
	if _, review := e.decisionID(t); review != nil {
		t.Errorf("review date = %v on a reopened decision, want none", review)
	}
}

func TestAnAnsweredDecisionDoesNotCountInScanOrPreview(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	reason := UndecidedColdOutreach
	scanner := undecidedScan(e, e.seedDeal(t), &reason)
	if _, err := scanner.Scan(e.as(), clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}
	id, _ := e.decisionID(t)
	if err := e.store.Resolve(e.as(), id, Resolution{Outcome: OutcomeValueCorrect, Reason: "spring budget"}, clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}

	result, err := scanner.Scan(e.as(), clocktest.Now(t))
	if err != nil {
		t.Fatal(err)
	}
	if result.Findings != 0 || result.Readiness != ReadinessReady {
		t.Errorf("scan = %d findings, %q; want none and ready", result.Findings, result.Readiness)
	}
	preview, err := scanner.Preview(e.as(), clocktest.Now(t), noPreviewFloor)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Counts) != 0 || preview.Readiness != ReadinessReady {
		t.Errorf("preview = %v, %q; want nothing and ready", preview.Counts, preview.Readiness)
	}
}

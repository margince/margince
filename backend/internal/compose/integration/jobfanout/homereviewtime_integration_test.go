// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestPersonalReviewTimeMovesOneDailyCheck(t *testing.T) {
	t.Parallel()
	re, _, _ := reviewFixture(t)
	ctx := re.asRep(re.sessionUser(t))
	layouts := compose.HomeLayouts{DB: compose.InstallationDB(re.pool)}
	midnight := time.Date(2026, 1, 11, 18, 30, 0, 0, time.UTC)
	save := func(at time.Time, request string, want time.Time) {
		t.Helper()
		preview, err := layouts.PreviewReviewTime(ctx, at, request)
		if err != nil || !preview.Next.Equal(want) {
			t.Fatalf("preview: %+v %v, want %s", preview, err, want)
		}
		if _, err := layouts.ConfirmReviewTime(ctx, at.Add(2*time.Minute), preview); err != nil {
			t.Fatal(err)
		}
		if _, err := layouts.ConfirmReviewTime(ctx, at.Add(2*time.Minute), preview); !errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("stale: %v", err)
		}
	}
	tick := func(hours, calls int) {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, midnight.Add(time.Duration(hours)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if got := len(re.brain.Calls()); got != calls {
			t.Fatalf("%02d:00 saw %d calls, want %d", hours, got, calls)
		}
	}
	tick(-24, 1)
	save(midnight, "08:00", midnight.Add(8*time.Hour))
	tick(0, 1)
	save(midnight.Add(time.Hour), "16:00", midnight.Add(16*time.Hour))
	tick(8, 1)
	tick(16, 2)
	save(midnight.Add(17*time.Hour), "18:00", midnight.Add(42*time.Hour))
	tick(18, 2)
}

func TestPersonalTimeRechecksTheDayButAllowsAConfirmTwoMinutesLater(t *testing.T) {
	t.Parallel()
	re, _, _ := reviewFixture(t)
	ctx := re.asRep(re.sessionUser(t))
	layouts := compose.HomeLayouts{DB: compose.InstallationDB(re.pool)}
	now := time.Date(2026, 1, 12, 4, 47, 0, 0, time.UTC)
	preview, err := layouts.PreviewReviewTime(ctx, now, "08:00")
	if err != nil || !preview.Next.Equal(now) {
		t.Fatalf("late preview: %+v %v", preview, err)
	}
	if _, err := layouts.ConfirmReviewTime(ctx, now.Add(24*time.Hour), preview); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("confirmed yesterday's preview: %v", err)
	}
	later := now.Add(2 * time.Minute)
	saved, err := layouts.ConfirmReviewTime(ctx, later, preview)
	if err != nil || !saved.Next.Equal(later) {
		t.Fatalf("confirmation: %+v %v", saved, err)
	}
}

func TestPersonalTimeCannotPostponeAMissingReview(t *testing.T) {
	t.Parallel()
	re, saturday, _ := reviewFixture(t)
	ctx := re.asRep(re.sessionUser(t))
	layouts := compose.HomeLayouts{DB: compose.InstallationDB(re.pool)}
	preview, err := layouts.PreviewReviewTime(ctx, saturday, "16:00")
	if err != nil || !preview.Next.After(saturday) {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if _, err := layouts.ConfirmReviewTime(ctx, saturday, preview); err != nil {
		t.Fatal(err)
	}
	if len(re.brain.Calls()) != 0 {
		t.Fatal("saving started a review")
	}
	if err := re.svc.Tick(re.wsCtx, saturday); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, saturday, currentAdvice, 1)
}

func TestAnUnchangedDayIsReadOnceUntilSomethingMoves(t *testing.T) {
	t.Parallel()
	re, saturday, deal := reviewFixture(t)
	ctx := re.asRep(re.sessionUser(t))
	layouts := compose.HomeLayouts{DB: compose.InstallationDB(re.pool)}
	if err := re.svc.Tick(re.wsCtx, saturday); err != nil {
		t.Fatal(err)
	}
	preview, err := layouts.PreviewReviewTime(ctx, saturday, "16:00")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layouts.ConfirmReviewTime(ctx, saturday, preview); err != nil {
		t.Fatal(err)
	}
	unrelatedChange := func() {
		t.Helper()
		if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_day_version_all()`); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 1, 12, 4, 0, 0, 0, time.UTC)
	tick := func(calls int) int64 {
		t.Helper()
		now = now.Add(30 * time.Second)
		metered, meter := database.WithStatementMeter(re.wsCtx)
		if err := re.svc.Tick(metered, now); err != nil {
			t.Fatal(err)
		}
		if got := len(re.brain.Calls()); got != calls {
			t.Fatalf("%s saw %d calls, want %d", now, got, calls)
		}
		return meter.Cost().Statements
	}
	unrelatedChange()
	read, again := tick(1), tick(1)
	if again >= read {
		t.Fatalf("the second tick ran %d statements after %d, so it read the whole day again", again, read)
	}
	unrelatedChange()
	if moved := tick(1); moved <= again {
		t.Fatalf("a new change was not checked: %d statements after %d", moved, again)
	}
	if status := re.Call(t, http.MethodPatch, "/v1/deals/"+deal, integration.AnyMap{"name": "Atlas delivery"}, nil, nil); status != http.StatusOK {
		t.Fatalf("rename deal: %d", status)
	}
	tick(2)
}

func TestAPublishedReviewLastsUntilTheNextDayWhenMidnightIsSkipped(t *testing.T) {
	t.Parallel()
	re, _, _ := reviewFixture(t)
	setReviewZone(t, re, "America/Santiago")
	if err := re.svc.Tick(re.wsCtx, time.Date(2026, 9, 5, 14, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	var next time.Time
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT next_at FROM home_review`).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 9, 6, 4, 0, 0, 0, time.UTC); !next.Equal(want) {
		t.Fatalf("the review ends at %s, want %s", next, want)
	}
}

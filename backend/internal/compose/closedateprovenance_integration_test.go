// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Which close dates the sweep may repair, and what it does when an estimate of
// its own runs out with nothing from the customer.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/installseam"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *closeDateEnv) exec(t *testing.T, statement string, args ...any) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), statement, args...); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// pacedAt stretches every seeded win so a stage takes the given days.
func (e *closeDateEnv) pacedAt(t *testing.T, days int) {
	t.Helper()
	e.exec(t, `UPDATE deal_stage_history SET changed_at = now() - make_interval(days => 14 + $1)
		WHERE to_stage_id = $2 AND deal_id IN (SELECT id FROM deal WHERE pipeline_id = $3 AND status = 'won')`,
		days, e.early, e.pipeline)
}

// legacyOutlier makes the estimate an older, uncapped sweep would have
// written: the real sweep under a very long horizon and a very slow pace.
func (e *closeDateEnv) legacyOutlier(t *testing.T, name string) (ids.UUID, time.Time) {
	t.Helper()
	e.exec(t, `INSERT INTO setting (key, value) VALUES ($1, '3650'::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, deals.SilentCloseDays.Key())
	e.pacedAt(t, 450)
	id := e.seedSweepDeal(t, name, e.early, nil, new(-12), 3)
	e.mustSweep(t)
	e.exec(t, `DELETE FROM setting WHERE key = $1`, deals.SilentCloseDays.Key())
	e.pacedAt(t, 14)
	far := today().AddDate(0, 0, 900)
	e.wantDate(t, id, far, true)
	return id, far
}

func (e *closeDateEnv) mustSweep(t *testing.T) {
	t.Helper()
	if err := e.sweep(); err != nil {
		t.Fatal(err)
	}
}

func (e *closeDateEnv) wantDate(t *testing.T, id ids.UUID, want time.Time, provisional bool) {
	t.Helper()
	got := e.readSwept(t, id)
	if got.expectedClose == nil || !got.expectedClose.Equal(want) || got.provisional != provisional {
		t.Fatalf("close date = %s provisional=%v, want %s provisional=%v",
			dayOf(got.expectedClose), got.provisional, want.Format(time.DateOnly), provisional)
	}
}

func (e *closeDateEnv) corrections(t *testing.T, deal ids.UUID) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM deal_correction WHERE deal_id = $1`, deal).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *closeDateEnv) previewOf(t *testing.T, deal ids.UUID) (deals.CloseDatePreviewRow, bool) {
	t.Helper()
	rows, err := e.corrector.PreviewCloseDates(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.DealID.UUID == deal {
			return row, true
		}
	}
	return deals.CloseDatePreviewRow{}, false
}

func (e *closeDateEnv) wantPreview(t *testing.T, deal ids.UUID, who deals.DateProvenance, action deals.CloseDatePreviewAction) {
	t.Helper()
	row, listed := e.previewOf(t, deal)
	if !listed || row.Provenance != who || row.Action != action {
		t.Fatalf("preview = listed %v %+v, want %q %q", listed, row, who, action)
	}
}

func (e *closeDateEnv) setCloseDate(t *testing.T, deal ids.UUID, on time.Time) {
	t.Helper()
	if _, err := e.Deals.UpdateDeal(e.Admin(), ids.From[ids.DealKind](deal), deals.UpdateDealInput{ExpectedClose: &on}); err != nil {
		t.Fatal(err)
	}
}

// buyerNames writes the date through the verdict, as a customer's own words do.
func (e *closeDateEnv) buyerNames(t *testing.T, deal ids.UUID, on time.Time) {
	t.Helper()
	now := e.readSwept(t, deal)
	var stage ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT stage_id FROM deal WHERE id = $1`, deal).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	result, err := e.Deals.ApplyVerdict(e.Admin(), deals.VerdictInput{
		DealID: ids.From[ids.DealKind](deal), Owner: e.Rep1,
		Seen:          deals.VerdictValues{CloseDate: now.expectedClose, Provisional: now.provisional, StageID: stage},
		Changes:       []deals.VerdictChange{{Correction: deals.VerdictCloseDateCorrection, CloseDate: on, NewestCitedAt: time.Now().Add(time.Minute)}},
		Allowed:       func(context.Context, pgx.Tx, string) (bool, error) { return true, nil },
		EvidenceHolds: func(context.Context, pgx.Tx) (bool, error) { return true, nil },
		Record:        func(context.Context, pgx.Tx, []deals.VerdictChange) (ids.UUID, error) { return ids.Nil, nil },
		AsOwner:       agentForTx(identity.NewServiceFor(e.DB()), e.Rep1, marginceActorID),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Outcomes) != 1 || result.Outcomes[0] != deals.VerdictApplied {
		t.Fatalf("outcomes = %v, want the customer's date applied", result.Outcomes)
	}
}

func TestAnOldMachineEstimateYearsAheadIsRepairedOnceAndItsUndoStands(t *testing.T) {
	t.Parallel()
	e := setupCloseDate(t)
	id, far := e.legacyOutlier(t, "Estimated years ahead")
	e.wantPreview(t, id, deals.CloseDateMachineEstimated, deals.CloseDatePreviewRepair)
	row, _ := e.previewOf(t, id)
	repaired := today().AddDate(0, 0, 2*14)
	if !row.ExpectedClose.Equal(far) || row.ProposedClose == nil || !row.ProposedClose.Equal(repaired) || row.EstimateBasis == nil {
		t.Fatalf("preview = %+v, want the prior date, today's estimate and the basis", row)
	}
	e.wantDate(t, id, far, true)

	pipeline := `{"group_by":["currency"]}`
	before := e.runForecastReport(t, e.Admin(), pipeline)
	e.mustSweep(t)
	e.wantDate(t, id, repaired, true)
	after := e.runForecastReport(t, e.Admin(), pipeline)
	if len(before.Rows) != len(after.Rows) || wireInt(t, before.Rows[0], "deals") != wireInt(t, after.Rows[0], "deals") {
		t.Errorf("the repair changed what the forecast counts: %+v then %+v", before.Rows, after.Rows)
	}
	written := e.corrections(t, id)

	e.nextDay()
	e.mustSweep(t)
	e.wantDate(t, id, repaired, true)
	if got := e.corrections(t, id); got != written {
		t.Fatalf("a second run wrote %d corrections, had %d", got, written)
	}
	if _, listed := e.previewOf(t, id); listed {
		t.Error("a repaired deal is still listed")
	}

	var repair ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`SELECT id FROM deal_correction WHERE deal_id = $1 ORDER BY applied_at DESC, id DESC LIMIT 1`, id).Scan(&repair); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Deals.RevertCorrection(e.Admin(), repair, nil, nil); err != nil {
		t.Fatal(err)
	}
	e.wantDate(t, id, far, true)
	e.mustSweep(t)
	e.wantDate(t, id, far, true)
	if _, listed := e.previewOf(t, id); listed {
		t.Error("a date a person put back is listed again")
	}
}

func TestADateAPersonOrABuyerSetIsNeverShortened(t *testing.T) {
	t.Parallel()
	far := today().AddDate(0, 0, 900)
	for name, set := range map[string]func(*closeDateEnv, *testing.T, ids.UUID){
		"typed by a person":     func(e *closeDateEnv, t *testing.T, id ids.UUID) { e.setCloseDate(t, id, far) },
		"confirmed by a person": func(e *closeDateEnv, t *testing.T, id ids.UUID) { e.setCloseDate(t, id, today().AddDate(0, 0, 900)) },
		"named by the buyer":    func(e *closeDateEnv, t *testing.T, id ids.UUID) { e.buyerNames(t, id, far) },
		"entered with no audit row": func(e *closeDateEnv, t *testing.T, id ids.UUID) {
			e.exec(t, `UPDATE deal SET expected_close_date = $2, close_date_provisional = false WHERE id = $1`, id, far)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupCloseDate(t)
			var id ids.UUID
			if name == "confirmed by a person" {
				id, _ = e.legacyOutlier(t, name)
			} else {
				id = e.seedSweepDeal(t, name, e.early, nil, new(30), 3)
			}
			set(e, t, id)
			e.mustSweep(t)
			e.wantDate(t, id, far, false)
			if _, listed := e.previewOf(t, id); listed {
				t.Error("a confirmed long purchase is listed")
			}
		})
	}
}

func TestAnOutlierWithoutGroundToRepairItIsLeftForReview(t *testing.T) {
	t.Parallel()
	t.Run("missing history", func(t *testing.T) {
		t.Parallel()
		e := setupCloseDate(t)
		id, far := e.legacyOutlier(t, "No pace left")
		e.exec(t, `UPDATE deal SET archived_at = now() WHERE pipeline_id = $1 AND status = 'won'`, e.pipeline)
		e.mustSweep(t)
		e.wantDate(t, id, far, true)
		e.wantPreview(t, id, deals.CloseDateMachineEstimated, deals.CloseDatePreviewReview)
	})
	t.Run("paused by the customer", func(t *testing.T) {
		t.Parallel()
		e := setupCloseDate(t)
		id, far := e.legacyOutlier(t, "Paused")
		e.exec(t, `UPDATE deal SET wait_until = now() + interval '30 days' WHERE id = $1`, id)
		e.mustSweep(t)
		e.wantDate(t, id, far, true)
		e.wantPreview(t, id, deals.CloseDateMachineEstimated, deals.CloseDatePreviewReview)
	})
	t.Run("unknown provenance", func(t *testing.T) {
		t.Parallel()
		e := setupCloseDate(t)
		id := e.seedSweepDeal(t, "Who said", e.early, nil, new(900), 3)
		e.exec(t, `UPDATE deal SET close_date_provisional = true WHERE id = $1`, id)
		e.mustSweep(t)
		e.wantDate(t, id, today().AddDate(0, 0, 900), true)
		e.wantPreview(t, id, deals.CloseDateProvenanceUnknown, deals.CloseDatePreviewReview)
	})
}

func TestTheCloseDatePreviewNeedsTheDealReadGrant(t *testing.T) {
	t.Parallel()
	e := setupCloseDate(t)
	_, err := e.corrector.PreviewCloseDates(e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{}))
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("preview without deal read = %v, want permission denied", err)
	}
}

// expire runs the sweep the day after the deal's current estimate.
func (e *closeDateEnv) expire(t *testing.T, id ids.UUID) {
	t.Helper()
	got := e.readSwept(t, id)
	e.day = got.expectedClose.AddDate(0, 0, 1)
	e.mustSweep(t)
}

func TestAnEstimateThatRunsOutWithNothingFromTheCustomerAsksOnce(t *testing.T) {
	t.Parallel()
	for name, quietDays := range map[string]int{"active deal": 3, "quiet deal": 90} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupCloseDate(t)
			id := e.seedSweepDeal(t, name, e.early, nil, new(-12), quietDays)
			e.mustSweep(t)
			estimate := e.readSwept(t, id)
			if !estimate.provisional {
				t.Fatal("the first expiry made no estimate")
			}
			first := e.corrections(t, id)

			e.expire(t, id)
			e.wantDate(t, id, *estimate.expectedClose, true)
			if got := e.corrections(t, id); got != first+1 {
				t.Fatalf("corrections = %d, want one review on top of %d", got, first)
			}
			var basis string
			var fields int
			if err := e.owner.QueryRow(context.Background(), `SELECT a.evidence->>'basis', cardinality(c.fields)
				FROM deal_correction c JOIN audit_log a ON a.id = c.audit_log_id
				WHERE c.deal_id = $1 ORDER BY c.applied_at DESC, c.id DESC LIMIT 1`, id).Scan(&basis, &fields); err != nil {
				t.Fatal(err)
			}
			if fields != 0 || !strings.Contains(basis, estimate.expectedClose.Format(time.DateOnly)) || !strings.Contains(basis, "yesterday") {
				t.Fatalf("review fields=%d basis=%q, want the missed date and its age", fields, basis)
			}

			for range 3 {
				e.nextDay()
				e.mustSweep(t)
			}
			e.wantDate(t, id, *estimate.expectedClose, true)
			if got := e.corrections(t, id); got != first+1 {
				t.Fatalf("later nights raised it again: %d corrections", got)
			}
			e.wantPreview(t, id, deals.CloseDateMachineEstimated, deals.CloseDatePreviewAskOwner)

			decided := e.day.AddDate(0, 0, 45)
			e.buyerNames(t, id, decided)
			e.mustSweep(t)
			e.wantDate(t, id, decided, false)
		})
	}
}

func TestCustomerProgressSinceTheEstimateAllowsANewOne(t *testing.T) {
	t.Parallel()
	e := setupCloseDate(t)
	id := e.seedSweepDeal(t, "Buyer answered", e.early, nil, new(-12), 3)
	e.mustSweep(t)
	first := e.readSwept(t, id)
	e.seedDealEmail(t, id, "inbound", "Buyer", 0)

	e.expire(t, id)

	again := e.readSwept(t, id)
	if !again.provisional || !again.expectedClose.After(*first.expectedClose) {
		t.Fatalf("after the buyer wrote, date = %s, want a new estimate", dayOf(again.expectedClose))
	}
}

func TestTakingTheReviewBackDoesNotRaiseItAgain(t *testing.T) {
	t.Parallel()
	e := setupCloseDate(t)
	id := e.seedSweepDeal(t, "Answered no", e.early, nil, new(-12), 3)
	e.mustSweep(t)
	e.expire(t, id)
	var review ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`SELECT id FROM deal_correction WHERE deal_id = $1 AND cardinality(fields) = 0`, id).Scan(&review); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Deals.RevertCorrection(e.Admin(), review, nil, nil); err != nil {
		t.Fatal(err)
	}
	was := e.corrections(t, id)
	e.nextDay()
	e.mustSweep(t)
	if got := e.corrections(t, id); got != was {
		t.Fatalf("the review came back: %d corrections, had %d", got, was)
	}
}

// editsAfterTheDecision is the production policy, with a colleague re-dating
// the deal once the sweep has decided and before it writes.
type editsAfterTheDecision struct {
	closeDatePolicy
	edit  func()
	reads int
}

func (p *editsAfterTheDecision) CorrectsWithoutAsking(ctx context.Context, tx pgx.Tx, owner ids.UUID) (bool, error) {
	allowed, err := p.closeDatePolicy.CorrectsWithoutAsking(ctx, tx, owner)
	p.reads++
	if p.reads == 1 {
		p.edit()
	}
	return allowed, err
}

func TestAnEditMadeDuringARepairWins(t *testing.T) {
	t.Parallel()
	e := setupCloseDate(t)
	id, _ := e.legacyOutlier(t, "Edited meanwhile")
	theirs := today().AddDate(0, 0, 400)
	owner := dealOwnerAuthority{db: e.DB(), users: identity.NewServiceFor(e.DB())}
	policy := &editsAfterTheDecision{closeDatePolicy: closeDatePolicy{owner: owner}, edit: func() { e.setCloseDate(t, id, theirs) }}
	e.corrector = deals.NewCloseDateCorrector(e.DB(), policy, quietReviewReader{db: e.DB(), owner: owner},
		buyerProgressReader{}, slog.New(slog.NewTextHandler(io.Discard, nil)), installseam.Deals()).
		SetClock(func() time.Time { return e.day }).WithBaseLanguage(installationLanguage(e.Pool))

	e.mustSweep(t)

	e.wantDate(t, id, theirs, false)
}

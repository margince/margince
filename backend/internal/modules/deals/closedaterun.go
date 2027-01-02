// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The close-date sweep's receipt: which deals one pass was going to check, how
// far it got, and what happened to each of them.
//
// The sweep used to keep nothing. Its candidate query took the oldest 200
// eligible deals every night, and because a corrected deal stays eligible (the
// sweep leaves it provisional, which is one of the conditions that admits it),
// the same 200 re-qualified each pass. Deal 201 was never reached, and nothing
// recorded that it had not been.
//
// So membership is frozen at the start of a pass and walked in frozen order
// over the members still pending. The freeze gives the counts their meaning.
// Eligible is a set decided once, and checked is how much of it reached a
// terminal outcome. A deal that closes mid-pass is recorded as skipped and
// stays in the denominator. A pass that runs out of the worker's time resumes
// at its first pending member.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Run statuses. A run is running until it either exhausts its frozen set
// (complete) or stops before doing so (incomplete) — and "incomplete" is a
// result the receipt shows, not an error to swallow.
const (
	CloseDateRunRunning    = "running"
	CloseDateRunComplete   = "complete"
	CloseDateRunIncomplete = "incomplete"
)

// Member outcomes. Every frozen member ends on exactly one of these, which is
// what lets checked/eligible reconcile without consulting the live deal table.
const (
	closeDateMemberChecked = "checked"
	closeDateMemberChanged = "changed"
	// Written by no tier any more: the sweep applies its corrections instead of
	// staging a card to confirm them. Kept because runs recorded before that
	// change still hold it, and a reader of an old run must be able to name
	// what it found rather than treating a stored value as unknown.
	closeDateMemberStaged  = "staged"
	closeDateMemberSkipped = "skipped"
	closeDateMemberFailed  = "failed"
)

// CloseDateRun is one pass's coverage, as a reader sees it.
type CloseDateRun struct {
	ID        ids.UUID
	AsOf      time.Time
	Status    string
	Eligible  int
	Checked   int
	Corrected int
	Staged    int
	StartedAt time.Time
}

// Remaining is the part of the frozen set this pass has not settled. Derived
// rather than stored: a third stored number is a number that can disagree.
func (r CloseDateRun) Remaining() int { return r.Eligible - r.Checked }

// openRun finds tonight's unfinished pass, so a retry after the worker deadline
// continues it rather than opening a second one over the same deals.
//
// NOT matched on today's as_of, deliberately. A pass that begins at 23:58 and is
// retried at 00:03 is the same pass; asking for one whose as_of equals the NEW
// day would find nothing, freeze a second set, and leave the first running
// forever with its members owed an outcome nobody would ever give them. An
// unfinished pass is finished before a new one starts, whatever day it began on.
//
// FOR UPDATE SKIP LOCKED is also how a pass is claimed: two workers reaching
// this at once cannot both take the same run, and the loser sees no unfinished
// pass rather than walking a set somebody else is already walking.
//
// Returns apperrors.ErrNotFound when there is none, which is the ordinary case
// on a first run rather than a fault: the caller reads it as "open a new one".
func (c *CloseDateCorrector) openRun(ctx context.Context, tx pgx.Tx) (*CloseDateRun, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return nil, err
	}
	var run CloseDateRun
	err := tx.QueryRow(ctx, `
		SELECT id, as_of, status, eligible, checked, corrected, staged, started_at
		  FROM close_date_run
		 WHERE status = $1
		 ORDER BY started_at
		 LIMIT 1
		   FOR UPDATE SKIP LOCKED`, CloseDateRunRunning).
		Scan(&run.ID, &run.AsOf, &run.Status, &run.Eligible, &run.Checked,
			&run.Corrected, &run.Staged, &run.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("close-date: looking for an unfinished pass: %w", err)
	}
	return &run, nil
}

// errPassAlreadyOpen says another worker won the race to open a pass.
//
// Internal to this package, because nothing a client reads is shaped by it.
// The sweep stands down on it, and the next tick resumes the winner's pass, so
// the apperrors registry owes it no sentinel.
var errPassAlreadyOpen = errors.New("close-date: a pass is already open")

// startRun opens a pass and freezes the deals it will check.
//
// The membership INSERT ... SELECT is the freeze, and it runs in the caller's
// transaction so the set cannot shift between being counted and being recorded.
// Its predicate is the sweep's pre-filter plus one clause — created_at <= the
// run's start — which is the whole of "a deal created tonight belongs to the
// next pass". Without it a deal arriving mid-pass would join a set that has
// already been counted, and eligible would stop matching its own members.
func (c *CloseDateCorrector) startRun(
	ctx context.Context, tx pgx.Tx, asOf time.Time, tzName string,
) (*CloseDateRun, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return nil, err
	}
	capturedBy, err := storekit.CapturedBy(ctx)
	if err != nil {
		return nil, err
	}
	var run CloseDateRun
	// The conflict target is uq_close_date_run_one_running, the partial unique
	// index admitting one running pass. Spelled with its predicate: a partial
	// index is matched only by a target carrying the same `WHERE`.
	//
	// The cast is the catalog's own spelling of the index. Postgres matches
	// either way, and a reader comparing the two should not have to know that.
	//
	// DO NOTHING rather than a raised unique violation. A second starter is an
	// ordinary race, not a fault to log a stack for.
	err = tx.QueryRow(ctx, `
		INSERT INTO close_date_run (as_of, status, captured_by)
		VALUES ($1, $2, $3)
		ON CONFLICT (status) WHERE status = 'running'::text DO NOTHING
		RETURNING id, as_of, status, eligible, checked, corrected, staged, started_at`,
		asOf, CloseDateRunRunning, capturedBy).
		Scan(&run.ID, &run.AsOf, &run.Status, &run.Eligible, &run.Checked,
			&run.Corrected, &run.Staged, &run.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errPassAlreadyOpen
	}
	if err != nil {
		return nil, fmt.Errorf("close-date: opening the pass: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO close_date_run_member (run_id, deal_id, deal_created_at)
		SELECT $1, d.id, d.created_at
		  FROM deal d
		 WHERE d.status = 'open' AND d.archived_at IS NULL
		   AND d.created_at <= $2
		   AND (d.expected_close_date IS NULL
		        OR d.expected_close_date <= (timezone($3, now()))::date + $4::int
		        OR d.close_date_provisional)`,
		run.ID, run.StartedAt, tzName, StalledThresholdDays)
	if err != nil {
		return nil, fmt.Errorf("close-date: freezing the eligible set: %w", err)
	}
	run.Eligible = int(tag.RowsAffected())
	if _, err := tx.Exec(ctx,
		`UPDATE close_date_run SET eligible = $2, updated_at = now() WHERE id = $1`,
		run.ID, run.Eligible); err != nil {
		return nil, fmt.Errorf("close-date: recording the frozen size: %w", err)
	}
	return &run, nil
}

// nextMembers reads the next page of unsettled members in the frozen order,
// joined to the deal facts the assessment needs.
//
// The join is to the LIVE deal row on purpose: membership is frozen, the facts
// are not. A deal whose date moved since the freeze must be assessed on what it
// says now, and one that closed or was archived comes back missing — the caller
// settles those as skipped rather than correcting a deal that is no longer open.
func (c *CloseDateCorrector) nextMembers(
	ctx context.Context, tx pgx.Tx, runID ids.UUID, limit int,
) ([]closeDateCandidate, []closeDateMember, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return nil, nil, err
	}
	// PENDING IS THE CURSOR. The walk asks for unsettled members in frozen
	// order and nothing else, and the run records no position.
	//
	// A keyset would be a second answer to "where are we", and the two can
	// disagree: a member reopened behind the cursor (a retry, a repair) is
	// pending but sorts before the recorded position, so a keyset walk would
	// step over it and the pass would finish with work still owed. Settling a
	// member is what advances the walk, because settling is what removes it
	// from this result.
	rows, err := tx.Query(ctx, `
		SELECT m.deal_id, `+closeDateCandidateColumns("written.evidence")+`
		  FROM close_date_run_member m
		  LEFT JOIN deal d
		         ON d.id = m.deal_id AND d.status = 'open' AND d.archived_at IS NULL
		  LEFT JOIN stage s ON s.id = d.stage_id`+dateWriterSQL+`
		 WHERE m.run_id = $1 AND m.outcome = 'pending'
		 ORDER BY m.deal_created_at, m.deal_id
		 LIMIT $2`, runID, limit)
	if err != nil {
		return nil, nil, fmt.Errorf("close-date: reading the next members: %w", err)
	}
	defer rows.Close()

	var live []closeDateCandidate
	var members []closeDateMember
	for rows.Next() {
		m, cand, err := scanCloseDateCandidate(rows)
		if err != nil {
			return nil, nil, err
		}
		if !m.gone {
			live = append(live, cand)
		}
		members = append(members, m)
	}
	return live, members, rows.Err()
}

// closeDateCandidateColumns are the facts the assessment reads about a deal under alias d
// at stage s, joined with dateWriterSQL. evidence is the SQL for the writer's
// evidence, so a reader who may not see it can withhold it.
func closeDateCandidateColumns(evidence string) string {
	return `d.id, d.name, d.created_at, d.last_activity_at, ` + PauseEndsSQL("d") + `, ` + MeetingAheadSQL("d") + `, ` + SeatTouchSQL("d", "now()") + `,
	       d.expected_close_date, d.close_date_provisional, d.win_probability_override, d.win_probability_set_by,
	       d.pipeline_id, d.owner_id, s.win_probability, d.stage_id,
	       (SELECT count(*) FROM stage s2
	         WHERE s2.pipeline_id = d.pipeline_id AND s2.archived_at IS NULL
	           AND s2.semantic = 'open' AND s2.position >= s.position),
	       written.kind, written.at, written.date, ` + evidence
}

// scanCloseDateCandidate reads one row of a member's deal id and
// closeDateCandidateColumns. A deal closed or archived since comes back gone.
func scanCloseDateCandidate(rows pgx.Rows) (closeDateMember, closeDateCandidate, error) {
	var m closeDateMember
	var dealID *ids.DealID
	var cand closeDateCandidate
	var name *string
	var createdAt *time.Time
	var provisional *bool
	var pipelineID *ids.PipelineID
	var winProbability, remainingOpen *int
	var stageID *ids.UUID
	if err := rows.Scan(&m.dealID,
		&dealID, &name, &createdAt, &cand.lastActivityAt, &cand.waitUntil, &cand.meetingAhead, &cand.seatTouch,
		&cand.expectedClose, &provisional, &cand.override, &cand.overrideBy,
		&pipelineID, &cand.ownerID, &winProbability, &stageID, &remainingOpen,
		&cand.written.kind, &cand.written.at, &cand.written.date, &cand.written.evidence); err != nil {
		return m, cand, err
	}
	if dealID == nil {
		// Still a member, still owed an outcome, but nothing left to correct.
		m.gone = true
		return m, cand, nil
	}
	cand.id, cand.name, cand.createdAt = *dealID, *name, *createdAt
	cand.provisional, cand.pipelineID = *provisional, *pipelineID
	cand.stageProbability, cand.remainingOpen, cand.stageID = *winProbability, *remainingOpen, *stageID
	return m, cand, nil
}

// closeDateMember is one frozen row's identity, enough to settle it.
type closeDateMember struct {
	dealID ids.DealID
	gone   bool
}

// settle records one member's terminal outcome and counts it on the run. The
// two statements share a transaction, so the counts never run ahead of the work.
//
// A settled member leaves the pending walk, which is what makes a resumed pass
// neither skip a deal nor correct one twice.
func (c *CloseDateCorrector) settle(
	ctx context.Context, tx pgx.Tx, runID ids.UUID, m closeDateMember, outcome string,
) error {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE close_date_run_member
		   SET outcome = $3, settled_at = now()
		 WHERE run_id = $1 AND deal_id = $2 AND outcome = 'pending'`,
		runID, m.dealID, outcome)
	if err != nil {
		return fmt.Errorf("close-date: settling %s: %w", m.dealID, err)
	}
	if tag.RowsAffected() == 0 {
		// Already settled by an earlier attempt: the retry is a no-op rather
		// than a second count.
		return nil
	}
	// A failed member is settled but not checked, so the pass moves past it.
	// It stays out of "checked N of M", which counts only assessed deals.
	_, err = tx.Exec(ctx, `
		UPDATE close_date_run
		   SET checked = checked + CASE WHEN $2 = 'failed' THEN 0 ELSE 1 END,
		       corrected = corrected + CASE WHEN $2 = 'changed' THEN 1 ELSE 0 END,
		       staged = staged + CASE WHEN $2 = 'staged' THEN 1 ELSE 0 END,
		       updated_at = now()
		 WHERE id = $1`, runID, outcome)
	if err != nil {
		return fmt.Errorf("close-date: advancing the pass over %s: %w", m.dealID, err)
	}
	return nil
}

// finishRun closes the pass.
// Complete means every member was settled AND none of them failed: a pass that
// walked its whole set but could not assess three deals covered less than it was
// asked to, and calling that "complete" would hide the gap this receipt exists
// to show.
//
// The `status = running` predicate is also the concurrency guard — closing a
// pass is a compare-and-set from running to a terminal word. Two workers racing
// to finish the same run both issue it, exactly one matches a still-running row,
// and the loser affects nothing rather than stamping a second finished_at over
// the winner's.
func (c *CloseDateCorrector) finishRun(ctx context.Context, tx pgx.Tx, runID ids.UUID) error {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE close_date_run r
		   SET status = CASE
		         WHEN NOT EXISTS (SELECT 1 FROM close_date_run_member m
		                           WHERE m.run_id = r.id
		                             AND m.outcome IN ('pending', 'failed'))
		         THEN $2 ELSE $3 END,
		       finished_at = now(), updated_at = now()
		 WHERE r.id = $1 AND r.status = $4`,
		runID, CloseDateRunComplete, CloseDateRunIncomplete, CloseDateRunRunning)
	if err != nil {
		return fmt.Errorf("close-date: closing the pass: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// Already closed by a concurrent worker. Nothing to do and nothing
		// wrong: the pass is finished either way.
		return nil
	}
	return nil
}

// LatestCloseDateRun is the most recent pass, for a coverage line that can say
// "checked N of M" instead of implying the whole pipeline was seen.
func (c *CloseDateCorrector) LatestCloseDateRun(ctx context.Context) (*CloseDateRun, error) {
	var run CloseDateRun
	err := c.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			SELECT id, as_of, status, eligible, checked, corrected, staged, started_at
			  FROM close_date_run
			 ORDER BY started_at DESC
			 LIMIT 1`).
			Scan(&run.ID, &run.AsOf, &run.Status, &run.Eligible, &run.Checked,
				&run.Corrected, &run.Staged, &run.StartedAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

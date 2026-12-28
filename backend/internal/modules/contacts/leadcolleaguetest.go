// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// leadScoreKey is the audit and event key of the lead score.
const leadScoreKey = "score"

// colleagueTestColumn is the lead column that marks a colleague's test.
const colleagueTestColumn = "colleague_test_at"

// colleagueTestLife is how long a colleague's test of the website form stays
// open for the colleague to see it arrived.
const colleagueTestLife = 7 * 24 * time.Hour

// colleagueTestReasonKey is the catalog key of the built-in reason that closes
// such a lead. The key survives a rename of the reason's label.
const colleagueTestReasonKey = "leadReasons.builtin.test_by_a_colleague"

// colleagueTestBatch bounds one pass, so a backlog drains over several runs.
const colleagueTestBatch = 200

// CloseColleagueTests disqualifies each colleague test older than its life with
// the built-in reason, through the same path a user's disqualify takes. It
// answers how many it closed. One lead that cannot close does not hold back the
// rest: the error names it and the next pass tries it again.
func (s *Store) CloseColleagueTests(ctx context.Context, now time.Time) (int, error) {
	if err := auth.Require(ctx, entityLead, principal.ActionDelete); err != nil {
		return 0, err
	}
	due, reason, err := s.colleagueTestsDue(ctx, now)
	if err != nil {
		return 0, err
	}
	closed := 0
	var failed []error
	for _, id := range due {
		if _, err := s.DisqualifyLead(ctx, id, DisqualifyLeadInput{ReasonID: reason}); err != nil {
			failed = append(failed, fmt.Errorf("close the colleague test %s: %w", id.String(), err))
			continue
		}
		closed++
	}
	return closed, errors.Join(failed...)
}

// colleagueTestsDue lists the open tests past their life, and the built-in
// reason when it is active. A reason an administrator switched off is left out,
// because a disqualify names only an active one, and the test still closes.
func (s *Store) colleagueTestsDue(ctx context.Context, now time.Time) ([]ids.LeadID, *ids.UUID, error) {
	var due []ids.LeadID
	var reason *ids.UUID
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM lead
			WHERE colleague_test_at IS NOT NULL AND colleague_test_at <= $1 AND archived_at IS NULL
			ORDER BY colleague_test_at, id LIMIT $2`, now.Add(-colleagueTestLife), colleagueTestBatch)
		if err != nil {
			return fmt.Errorf("list the colleague tests: %w", err)
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		if err != nil {
			return fmt.Errorf("list the colleague tests: %w", err)
		}
		for _, id := range found {
			due = append(due, ids.From[ids.LeadKind](id))
		}
		if len(due) == 0 {
			return nil
		}
		var id ids.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM lead_disqualify_reason
			WHERE shipped_label_key = $1 AND active`, colleagueTestReasonKey).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the colleague test reason: %w", err)
		}
		reason = &id
		return nil
	})
	return due, reason, err
}

// ColleagueRule answers whether an address is a colleague's. capture owns the
// rule, and compose hands it in, so this module never holds a second one.
type ColleagueRule func(ctx context.Context, tx pgx.Tx, address string) (bool, error)

// colleagueCandidatesSQL selects the open website-form leads that hold an
// address and carry no mark yet. A lead from any other source is never a
// colleague's test of the form. The repair and its estimate read the same
// statement, and the colleague rule decides each lead inside its own lock.
func colleagueCandidatesSQL() string {
	return `SELECT ld.id FROM lead ld
	WHERE ld.archived_at IS NULL AND ld.merged_into_id IS NULL AND ld.colleague_test_at IS NULL
	  AND ld.status IN ('new', 'contacted', 'engaged') AND ld.email IS NOT NULL
	  AND ld.source = '` + string(provenance.RecordSourceWebform) + `'`
}

// ColleagueCandidatesAfterTx lists up to limit candidates past the cursor, by id.
func ColleagueCandidatesAfterTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, entityLead, principal.ActionUpdate); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, colleagueCandidatesSQL()+` AND ld.id > $1 ORDER BY ld.id LIMIT $2`, after, limit)
	if err != nil {
		return nil, fmt.Errorf("contacts: listing the leads a colleague may have tested: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("contacts: listing the leads a colleague may have tested: %w", err)
	}
	return found, nil
}

// EstimateColleagueCandidates is the data task's estimate: how many candidates
// there are at most, capped at maximum, and whether more remain. It counts
// candidates before the colleague rule, so it is an upper bound.
func EstimateColleagueCandidates(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, false, err
	}
	if err := auth.Require(ctx, entityLead, principal.ActionUpdate); err != nil {
		return 0, false, err
	}
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (`+colleagueCandidatesSQL()+` LIMIT $1) AS candidates`, maximum+1).Scan(&count)
	return min(count, maximum), count > maximum, err
}

// MarkColleagueTestTx marks one open website-form lead a colleague's test when
// its address is a colleague's. The lead is read again under its lock, so a
// changed address, source or status since it was listed leaves it alone. The
// mark is stamped now, which starts the week before it closes. The stored
// score and its history go in the same transaction, so a marked lead matches a
// fresh one. It answers false when it marked nothing.
func MarkColleagueTestTx(ctx context.Context, tx pgx.Tx, id ids.UUID, rule ColleagueRule) (bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, err
	}
	if err := auth.Require(ctx, entityLead, principal.ActionUpdate); err != nil {
		return false, err
	}
	return markColleagueTest(ctx, tx, id, rule)
}

func markColleagueTest(ctx context.Context, tx pgx.Tx, id ids.UUID, rule ColleagueRule) (bool, error) {
	lock, err := storekit.LockRow(ctx, tx, entityLead, id, storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var email *string
	var score int
	var markedAt *time.Time
	var now time.Time
	err = tx.QueryRow(ctx, `SELECT email, score, colleague_test_at, now() FROM lead
		WHERE id = $1 AND merged_into_id IS NULL AND source = $2 AND status IN ('new', 'contacted', 'engaged')`,
		id, string(provenance.RecordSourceWebform)).Scan(&email, &score, &markedAt, &now)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("contacts: reading a lead before marking it a colleague's test: %w", err)
	}
	if markedAt != nil || email == nil {
		return false, nil
	}
	colleague, err := rule(ctx, tx, *email)
	if err != nil || !colleague {
		return false, err
	}
	patch := storekit.NewPatch()
	patch.Set(colleagueTestColumn, nil, now)
	patch.Set(leadScoreKey, score, 0)
	patch.Set("score_computed", nil, nil)
	patch.Set("score_override_reason", nil, nil)
	if err := patch.ApplyLocked(ctx, tx, lock); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM lead_score_history WHERE lead_id = $1`, id); err != nil {
		return false, fmt.Errorf("contacts: clearing the score history of a colleague's test: %w", err)
	}
	auditID, err := storekit.Audit(ctx, tx, "update", entityLead, id,
		map[string]any{colleagueTestColumn: nil, leadScoreKey: score}, map[string]any{colleagueTestColumn: now, leadScoreKey: 0})
	if err != nil {
		return false, err
	}
	return true, storekit.EmitEvent(ctx, tx, auditID, id, eventsapi.PublicEventLeadUpdated{
		ChangedFields: map[string]any{eventKeyDelta: map[string]any{colleagueTestColumn: now, leadScoreKey: 0}},
	})
}

// ColleagueTestPost is what a website form post asks about the lead its address
// landed on. It answers whether the posted address is a colleague's. It marks
// the lead when that lead is a website-form lead the post may mark.
// A caller keeps a colleague's post away from the owner's notice and routing,
// whether or not the lead could be marked.
func (s *Store) ColleagueTestPost(ctx context.Context, rule ColleagueRule, lead ids.LeadID, address string) (bool, error) {
	if err := auth.Require(ctx, entityLead, principal.ActionCreate); err != nil {
		return false, err
	}
	var colleague bool
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		if colleague, err = rule(ctx, tx, address); err != nil || !colleague {
			return err
		}
		_, err = markColleagueTest(ctx, tx, lead.UUID, rule)
		return err
	})
	return colleague, err
}

// initialLeadStanding answers whether the new lead is a colleague's test and the
// score it opens with. A test has none.
func initialLeadStanding(ctx context.Context, tx pgx.Tx, in CreateLeadInput) (bool, LeadScoring, error) {
	test, err := leadIsColleagueTest(ctx, tx, in)
	if err != nil || test {
		return test, LeadScoring{}, err
	}
	fit, err := initialLeadScore(ctx, tx, in)
	return false, fit, err
}

// openScoreSeries writes the first point of the lead's score series. A test is
// never scored, so it has no series.
func openScoreSeries(ctx context.Context, tx pgx.Tx, id ids.LeadID, test bool, fit LeadScoring) error {
	if test {
		return nil
	}
	return appendLeadScoreHistory(ctx, tx, id, fit.Score, fit, nil)
}

// leadIsColleagueTest reports whether the lead being created is a colleague's
// test: the caller set the rule and the address is a colleague's.
func leadIsColleagueTest(ctx context.Context, tx pgx.Tx, in CreateLeadInput) (bool, error) {
	if in.ColleagueRule == nil || in.Email == nil {
		return false, nil
	}
	return in.ColleagueRule(ctx, tx, *in.Email)
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// A read-only audit of win chances that one message lowered more than once.
// It names records, numbers and dates, and never the buyer's words.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// ProbabilityReduction is one correction that lowered a deal's win chance.
type ProbabilityReduction struct {
	CorrectionID ids.UUID
	AppliedAt    time.Time
	Before       int
	After        int
	// BeforeAssumed says the row kept no earlier value, so Before is the
	// chance of the deal's stage today.
	BeforeAssumed bool
	Reversed      bool
	// Untouched says no later write changed the fields, so Undo still accepts.
	Untouched bool
}

// RepeatedReduction is the reductions of one deal that rest on the same
// messages. MessageIDs names only those the caller may discover.
type RepeatedReduction struct {
	DealID     ids.DealID
	DealName   string
	Status     string
	MessageIDs []ids.UUID
	Reductions []ProbabilityReduction
	// LaterEvidence counts buyer messages after the first reduction that none
	// of these reductions rest on.
	LaterEvidence int
	LatestLaterAt *time.Time
}

// PreviewRepeatedReductions lists, for the caller's readable deals, each
// message that lowered a win chance more than once. It writes nothing.
func (s *Store) PreviewRepeatedReductions(ctx context.Context) ([]RepeatedReduction, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []RepeatedReduction
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := reductionRows(ctx, tx)
		if err != nil {
			return err
		}
		out = repeatedReductions(rows)
		for i := range out {
			if err := readLaterEvidence(ctx, tx, &out[i]); err != nil {
				return err
			}
			if err := keepDiscoverable(ctx, tx, &out[i]); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// reductionRow is one correction beside one message it rests on.
type reductionRow struct {
	deal    ids.DealID
	name    string
	status  string
	message ids.UUID
	change  ProbabilityReduction
}

// reductionRows reads the sources as EvidenceWeighed does, so this audit and
// the guard agree on what "the same message" means.
func reductionRows(ctx context.Context, tx pgx.Tx) ([]reductionRow, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	kind := arg(VerdictProbabilityCorrection)
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		scope = sqlTrue
	}
	rows, err := tx.Query(ctx, storekit.SQLf(`
		SELECT d.id, d.name, d.status, source.id::uuid, c.id, c.applied_at,
		       coalesce((a.evidence->>'%[4]s')::int, (a.before->>'%[5]s')::int, s.win_probability),
		       (a.after->>'%[5]s')::int,
		       coalesce(a.evidence->>'%[4]s', a.before->>'%[5]s') IS NULL,
		       c.reversed_at IS NOT NULL, %[3]s
		  FROM deal_correction c
		  JOIN deal d ON d.id = c.deal_id
		  JOIN stage s ON s.id = d.stage_id
		  JOIN audit_log a ON a.id = c.audit_log_id AND a.entity_type = 'deal' AND a.entity_id = c.deal_id
		 CROSS JOIN LATERAL (SELECT coalesce(a.evidence->'`+QuotedActivitiesEvidenceKey+`',
		                                     a.evidence->'`+CitedActivitiesEvidenceKey+`') AS ids) cited
		 CROSS JOIN LATERAL jsonb_array_elements_text(
		       CASE WHEN jsonb_typeof(cited.ids) = 'array' THEN cited.ids ELSE '[]' END) source(id)
		 WHERE c.correction = $%[1]d AND d.archived_at IS NULL AND (%[2]s)
		   AND a.after->>'%[5]s' IS NOT NULL
		 ORDER BY d.id, c.applied_at, c.id`,
		kind, scope, correctionFieldsUntouchedSQL(), valuedProbabilityKey, winProbabilityOverrideColumn), args...)
	if err != nil {
		return nil, fmt.Errorf("deals: reading the probability corrections: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (reductionRow, error) {
		var r reductionRow
		c := &r.change
		err := row.Scan(&r.deal.UUID, &r.name, &r.status, &r.message, &c.CorrectionID, &c.AppliedAt,
			&c.Before, &c.After, &c.BeforeAssumed, &c.Reversed, &c.Untouched)
		return r, err
	})
}

// repeatedReductions keeps the messages behind two or more reductions of one
// deal. Messages behind the same set of reductions form one group.
func repeatedReductions(rows []reductionRow) []RepeatedReduction {
	type source struct {
		deal    ids.DealID
		message ids.UUID
	}
	bySource := map[source]*RepeatedReduction{}
	var order []source
	for _, row := range rows {
		if row.change.After >= row.change.Before {
			continue
		}
		key := source{deal: row.deal, message: row.message}
		group, seen := bySource[key]
		if !seen {
			group = &RepeatedReduction{DealID: row.deal, DealName: row.name, Status: row.status}
			bySource[key], order = group, append(order, key)
		}
		if !slices.ContainsFunc(group.Reductions, func(r ProbabilityReduction) bool {
			return r.CorrectionID == row.change.CorrectionID
		}) {
			group.Reductions = append(group.Reductions, row.change)
		}
	}
	bySet := map[string]int{}
	var out []RepeatedReduction
	for _, key := range order {
		group := bySource[key]
		if len(group.Reductions) < 2 {
			continue
		}
		var set strings.Builder
		for _, r := range group.Reductions {
			set.WriteString(r.CorrectionID.String())
		}
		at, known := bySet[set.String()]
		if !known {
			at, bySet[set.String()] = len(out), len(out)
			out = append(out, *group)
		}
		out[at].MessageIDs = append(out[at].MessageIDs, key.message)
	}
	return out
}

// keepDiscoverable drops the source ids the caller may not discover. It runs
// after the later count, which leaves out every weighed message.
func keepDiscoverable(ctx context.Context, tx pgx.Tx, group *RepeatedReduction) error {
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	named := arg(group.MessageIDs)
	visible, err := auth.ActivityDiscoverClause(ctx, "m", arg)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, storekit.SQLf(`SELECT m.id FROM activity m WHERE m.id = ANY($%[1]d) AND %[2]s`, named, visible), args...)
	if err != nil {
		return fmt.Errorf("deals: reading which messages may be named: %w", err)
	}
	if group.MessageIDs, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID]); err != nil {
		return fmt.Errorf("deals: reading which messages may be named: %w", err)
	}
	return nil
}

// readLaterEvidence counts the later messages a stakeholder of the deal sent,
// over links that stand, among those the caller may discover.
func readLaterEvidence(ctx context.Context, tx pgx.Tx, group *RepeatedReduction) error {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	deal, since, weighed := arg(group.DealID), arg(group.Reductions[0].AppliedAt), arg(group.MessageIDs)
	visible, err := auth.ActivityDiscoverClause(ctx, "m", arg)
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, storekit.SQLf(`
		SELECT count(*), max(m.occurred_at) FROM activity m
		 WHERE EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = m.id AND l.deal_id = $%[1]d AND %[6]s)
		   AND EXISTS (SELECT 1 FROM relationship r WHERE r.deal_id = $%[1]d AND %[8]s AND %[7]s)
		   AND %[5]s AND m.archived_at IS NULL
		   AND m.occurred_at > $%[2]d -- occurred_at raw: a message against the correction's own instant
		   AND NOT (m.id = ANY($%[3]d)) AND %[4]s`,
		deal, since, weighed, visible, correspondence.AuthenticatedInboundSQL("m"),
		relstrength.DealLinkStandsSQL("l"), relstrength.TheyWroteSQL("r.contact_id", "m"), dealseat.CurrentSQL("r")), args...).Scan(&group.LaterEvidence, &group.LatestLaterAt)
	if err != nil {
		return fmt.Errorf("deals: reading the evidence after a reduction: %w", err)
	}
	return nil
}

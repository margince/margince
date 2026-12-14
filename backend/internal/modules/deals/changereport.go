// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The report of what Margince changed: per owner, per deal and per team.
//
// One deal is one report unit. Several changes Margince made to one deal count
// as one deal, and its Undo takes them all back together.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/moneytotal"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ChangeBundle holds the changes Margince made to one deal in the last
// changeListWindow that its owner has not undone.
type ChangeBundle struct {
	DealID   ids.DealID
	DealName string
	Version  int64
	// AuditLogIDs name the changes the list shows, newest first: the order an
	// Undo takes them back in. UndoableAuditLogIDs is the part of them Undo
	// can still take back; the rest were edited since.
	AuditLogIDs         []ids.UUID
	UndoableAuditLogIDs []ids.UUID
	Kinds               []string
	// ValueBaseMinor is the deal's value in the base currency; nil when the
	// deal has no amount or no rate.
	ValueBaseMinor *int64
	LatestAt       time.Time
}

// ChangeSummary counts the owner's changed deals by kind. A deal with two
// kinds counts once in Deals and once under each kind.
type ChangeSummary struct {
	// Deals counts the deals the list shows; UndoableDeals those with at
	// least one change Undo can still take back.
	Deals, UndoableDeals                                             int
	Closed, Redated, Revalued, Probabilities, Moved, Opened, Revived int
	BaseCurrency                                                     string
	// Bundles is ordered by value, the largest first. Truncated says
	// bundleCap cut it; the counts above are never cut.
	Bundles   []ChangeBundle
	Truncated bool
}

// changeListWindow is how long a change stays on the list. Nobody is asked to
// sign a change off, so age is what retires it; the deal's history keeps it,
// with its Undo.
const changeListWindow = 7 * 24 * time.Hour

// bundleCap bounds the rows of one summary. The counts come from SQL over
// every changed deal, so a cut list still reports the true total.
const bundleCap = 500

// kindCountColumns is one window column per kind: the bundles holding it.
func kindCountColumns(arg func(any) int, kinds ...string) string {
	var out strings.Builder
	for _, kind := range kinds {
		fmt.Fprintf(&out, ",\n\t\t\t       count(*) FILTER (WHERE $%d = ANY(b.kinds)) OVER ()", arg(kind))
	}
	return out.String()
}

// PendingChangesOwnedBy reads the changes Margince made to the reader's own
// deals in the last changeListWindow that they have not undone, one bundle per
// deal. A since keeps only the changes made from then on. A change accepted
// through the deprecated accept route stays off the list.
func (s *Store) PendingChangesOwnedBy(ctx context.Context, since *time.Time) (ChangeSummary, error) {
	return s.pendingChanges(ctx, since, false)
}

// PendingChangesOnOpenDeals is PendingChangesOwnedBy for the deals that are
// still open, as Home's Done for you lists them. A deal closed since stays off.
func (s *Store) PendingChangesOnOpenDeals(ctx context.Context, since *time.Time) (ChangeSummary, error) {
	return s.pendingChanges(ctx, since, true)
}

func (s *Store) pendingChanges(ctx context.Context, since *time.Time, openOnly bool) (ChangeSummary, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return ChangeSummary{}, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == ids.Nil {
		return ChangeSummary{}, nil
	}
	var out ChangeSummary
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		base, err := s.installation.BaseCurrencyApplied(ctx, tx)
		if err != nil {
			return err
		}
		out.BaseCurrency = base
		args := []any{}
		arg := func(v any) int { args = append(args, v); return len(args) }
		heldPos, ownerPos, basePos, capPos := arg(heldCorrections), arg(actor.UserID), arg(base), arg(bundleCap+1)
		sincePos, stagePos, listedFromPos := arg(since), arg(stageCorrectionKinds), arg(s.clock().Add(-changeListWindow))
		counts := kindCountColumns(arg, CloseLostCorrection, VerdictCloseDateCorrection, VerdictAmountCorrection,
			VerdictProbabilityCorrection, VerdictStageMoveCorrection, DealOpenCorrection, DealReviveCorrection)
		scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
		if err != nil {
			return err
		}
		where := ""
		if scope != "" {
			where = " AND " + scope
		}
		if openOnly {
			where += " AND d.status = 'open'"
		}
		value, err := auth.MaskedDerivedSQL(ctx, tx, maskObject, "amount_minor_base", "d",
			BaseValueSQL("now()", fmt.Sprintf("$%d", basePos), "d"), arg)
		if err != nil {
			return err
		}
		query := storekit.SQLf(`
			WITH waiting AS (
			  SELECT c.deal_id, c.audit_log_id, c.correction, c.applied_at, `+correctionListedSQL+` AS listed_at,
			         (%s AND %s) AS undoable
			    FROM deal_correction c
			    JOIN deal d ON d.id = c.deal_id
			    JOIN audit_log a ON a.id = c.audit_log_id AND a.entity_type = 'deal' AND a.entity_id = c.deal_id
			   WHERE c.correction = ANY($%d) AND c.accepted_at IS NULL AND c.reversed_at IS NULL
			     AND ($%d::timestamptz IS NULL OR `+correctionListedSQL+` >= $%d) AND `+correctionListedSQL+` >= $%d
			     AND d.owner_id = $%d AND d.archived_at IS NULL%s),
			bundle AS (
			  SELECT w.deal_id,
			         array_agg(w.audit_log_id ORDER BY w.applied_at DESC, w.audit_log_id DESC) AS audits,
			         coalesce(array_agg(w.audit_log_id ORDER BY w.applied_at DESC, w.audit_log_id DESC) FILTER (WHERE w.undoable), '{}') AS undoable,
			         array_agg(DISTINCT w.correction) AS kinds,
			         max(w.listed_at) AS latest
			    FROM waiting w
			   GROUP BY w.deal_id)
			SELECT b.deal_id, d.name, d.version, b.audits, b.undoable, b.kinds, b.latest, %s,
			       count(*) OVER (), count(*) FILTER (WHERE cardinality(b.undoable) > 0) OVER ()%s
			  FROM bundle b JOIN deal d ON d.id = b.deal_id
			 ORDER BY 8 DESC NULLS LAST, b.latest DESC, b.deal_id
			 LIMIT $%d`,
			correctionFieldsUntouchedSQL(), correctionStageStillNewestSQL(stagePos),
			heldPos, sincePos, sincePos, listedFromPos, ownerPos, where, value, counts, capPos)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("deals: reading the changes Margince made: %w", err)
		}
		defer rows.Close()
		return scanChangeBundles(rows, &out)
	})
	if err != nil {
		return ChangeSummary{}, err
	}
	if len(out.Bundles) > bundleCap {
		out.Bundles, out.Truncated = out.Bundles[:bundleCap], true
	}
	return out, nil
}

// scanChangeBundles reads the summary rows into out. Every row repeats the
// window counts, so each scan overwrites them with the same totals.
func scanChangeBundles(rows pgx.Rows, out *ChangeSummary) error {
	for rows.Next() {
		var b ChangeBundle
		if err := rows.Scan(&b.DealID, &b.DealName, &b.Version, &b.AuditLogIDs, &b.UndoableAuditLogIDs, &b.Kinds, &b.LatestAt, &b.ValueBaseMinor,
			&out.Deals, &out.UndoableDeals, &out.Closed, &out.Redated, &out.Revalued, &out.Probabilities, &out.Moved, &out.Opened, &out.Revived); err != nil {
			return err
		}
		out.Bundles = append(out.Bundles, b)
	}
	return rows.Err()
}

// ChangeCursor is where the next page of one deal's changes starts.
type ChangeCursor struct {
	AppliedAt  time.Time
	AuditLogID ids.UUID
}

// DealChangeFilter narrows a deal's changes to the ones a page is about. It
// names the change that wrote one stage move, the changes History notes
// report, or changes of given correction kinds. The zero value narrows nothing.
type DealChangeFilter struct {
	StageHistoryID *ids.UUID
	NoteActivityID []ids.UUID
	Kinds          []string
}

// DealChanges reads every change Margince made to one deal, newest first and
// paged, whether accepted, undone or still open. It answers 404 for a deal
// the reader may not see.
func (s *Store) DealChanges(ctx context.Context, dealID ids.DealID, after *ChangeCursor, limit int, only DealChangeFilter) ([]CorrectionReceipt, bool, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, false, err
	}
	var out []CorrectionReceipt
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleExisting(ctx, tx, dealTable, dealID.UUID); err != nil {
			return err
		}
		args := []any{dealID}
		arg := func(v any) int { args = append(args, v); return len(args) }
		query, err := correctionReceiptSelect(ctx, tx, arg)
		if err != nil {
			return err
		}
		query += " WHERE c.deal_id = $1"
		if only.StageHistoryID != nil {
			query += storekit.SQLf(" AND c.stage_history_id = $%d", arg(*only.StageHistoryID))
		}
		if len(only.NoteActivityID) > 0 {
			query += storekit.SQLf(" AND c.note_activity_id = ANY($%d)", arg(only.NoteActivityID))
		}
		if len(only.Kinds) > 0 {
			query += storekit.SQLf(" AND c.correction = ANY($%d)", arg(only.Kinds))
		}
		if after != nil {
			query += storekit.SQLf(" AND (c.applied_at, c.audit_log_id) < ($%d, $%d)", arg(after.AppliedAt), arg(after.AuditLogID))
		}
		query += storekit.SQLf(" ORDER BY c.applied_at DESC, c.audit_log_id DESC LIMIT $%d", arg(limit+1))
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("deals: reading the deal's changes: %w", err)
		}
		out, err = pgx.CollectRows(rows, scanCorrectionReceipt)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	if len(out) > limit {
		return out[:limit], true, nil
	}
	return out, false, nil
}

// TeamChangeGroup counts one owner's changes of one kind.
type TeamChangeGroup struct {
	OwnerID ids.UUID
	Kind    string
	Deals   int
	Undone  int
	// ValueBaseMinor sums the changed deals' value in the base currency over
	// the deals that have one.
	ValueBaseMinor int64
	// ValueNoAmount, ValueNoRate and ValueMissingCurrencies say which changed
	// deals that sum leaves out, and why.
	ValueNoAmount, ValueNoRate int
	ValueMissingCurrencies     string
	// ValueMovedBaseMinor sums the size of each deal's net move in this kind.
	ValueMovedBaseMinor int64
	// Unvalued counts the deals whose move could not be valued.
	Unvalued int
}

// TeamChangeReport is what Margince changed on a team's deals in a window.
type TeamChangeReport struct {
	BaseCurrency string
	Groups       []TeamChangeGroup
	Rows         []CorrectionReceipt
	// Moved is the value each row's change moved, by audit row. A change
	// that moves no value, or one the reader may not price, has no entry.
	Moved     map[ids.UUID]int64
	Truncated bool
}

// teamRowCap bounds the rows of one team report. The groups are counted in
// SQL over every change, so a cut list never shrinks a count.
const teamRowCap = 200

// TeamChanges reads the changes Margince made since an instant on deals the
// named owners hold, under the reader's own row scope.
func (s *Store) TeamChanges(ctx context.Context, owners []ids.UUID, since time.Time) (TeamChangeReport, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return TeamChangeReport{}, err
	}
	var out TeamChangeReport
	if len(owners) == 0 {
		return out, nil
	}
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		base, err := s.installation.BaseCurrencyApplied(ctx, tx)
		if err != nil {
			return err
		}
		out.BaseCurrency = base
		// Each read binds its own arguments; both filter alike.
		filter := func(arg func(any) int) (string, error) {
			where := storekit.SQLf(" WHERE c.applied_at >= $%d AND d.owner_id = ANY($%d) AND d.archived_at IS NULL", arg(since), arg(owners))
			scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
			if scope != "" {
				where += " AND " + scope
			}
			return where, err
		}
		if out.Groups, err = s.teamChangeGroups(ctx, tx, base, filter); err != nil {
			return err
		}
		var rowArgs []any
		rowArg := func(v any) int { rowArgs = append(rowArgs, v); return len(rowArgs) }
		selected, err := correctionReceiptSelect(ctx, tx, rowArg)
		if err != nil {
			return err
		}
		where, err := filter(rowArg)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selected+where+
			storekit.SQLf(" ORDER BY c.applied_at DESC, c.audit_log_id DESC LIMIT %d", teamRowCap+1), rowArgs...)
		if err != nil {
			return fmt.Errorf("deals: reading the team's changes: %w", err)
		}
		if out.Rows, err = pgx.CollectRows(rows, scanCorrectionReceipt); err != nil {
			return err
		}
		return addMoves(ctx, tx, NewFXRates(base, s.clock()), filter, &out)
	})
	if err != nil {
		return TeamChangeReport{}, err
	}
	if len(out.Rows) > teamRowCap {
		out.Rows, out.Truncated = out.Rows[:teamRowCap], true
	}
	return out, nil
}

// teamChangeGroups counts, per owner and kind, the changed deals and what they
// are worth in the base currency, with the deals that value leaves out.
func (s *Store) teamChangeGroups(
	ctx context.Context, tx pgx.Tx, base string, filter func(func(any) int) (string, error),
) ([]TeamChangeGroup, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var countArgs []any
	countArg := func(v any) int { countArgs = append(countArgs, v); return len(countArgs) }
	where, err := filter(countArg)
	if err != nil {
		return nil, err
	}
	value, err := auth.MaskedDerivedSQL(ctx, tx, maskObject, "amount_minor_base", "d",
		BaseValueSQL("now()", fmt.Sprintf("$%d", countArg(base)), "d"), countArg)
	if err != nil {
		return nil, err
	}
	amount, err := auth.MaskedColumnSQL(ctx, tx, maskObject, "amount_minor", "d", "amount_minor", countArg)
	if err != nil {
		return nil, err
	}
	currency, err := auth.MaskedColumnSQL(ctx, tx, maskObject, "currency", "d", "currency", countArg)
	if err != nil {
		return nil, err
	}
	// One row per deal and kind first, so a deal changed twice in one kind
	// counts and sums once. A value the reader's mask withholds adds nothing.
	groups, err := tx.Query(ctx, storekit.SQLf(`
		SELECT owner_id, correction, count(*), count(*) FILTER (WHERE undone), coalesce(sum(value), 0)::bigint, %s
		  FROM (SELECT d.owner_id, c.correction, c.deal_id,
		               bool_or(c.reversed_at IS NOT NULL) AS undone, max(%s) AS value,
		               max(%s) AS amount, max(%s) AS currency
		          FROM deal_correction c JOIN deal d ON d.id = c.deal_id%s
		         GROUP BY d.owner_id, c.correction, c.deal_id) per_deal
		 GROUP BY owner_id, correction
		 ORDER BY owner_id, correction`, moneytotal.CoverageSQL("value", "amount", "currency"), value, amount, currency, where), countArgs...)
	if err != nil {
		return nil, fmt.Errorf("deals: counting the team's changes: %w", err)
	}
	return pgx.CollectRows(groups, func(row pgx.CollectableRow) (TeamChangeGroup, error) {
		var g TeamChangeGroup
		var missing *string
		err := row.Scan(&g.OwnerID, &g.Kind, &g.Deals, &g.Undone, &g.ValueBaseMinor, &g.ValueNoAmount, &g.ValueNoRate, &missing)
		if missing != nil {
			g.ValueMissingCurrencies = *missing
		}
		return g, err
	})
}

// ReaderOf is the human reading, whom a reason may reach. An agent, even one
// acting for that human, and a caller with no seat read none.
func ReaderOf(ctx context.Context) ids.UUID {
	if actor, ok := principal.Actor(ctx); ok && actor.Type == principal.PrincipalHuman {
		return actor.UserID
	}
	return ids.Nil
}

// PendingChangesFingerprintTx fingerprints the held changes Margince made
// since an instant to one owner's deals: each change's id and whether it was
// accepted or undone. A morning email that counts these changes is held on it.
// So an Accept or Undo of any of them, listed or only counted, reads it again.
// With lock, the changes are taken `FOR SHARE` first, for the hold.
func PendingChangesFingerprintTx(ctx context.Context, tx pgx.Tx, owner ids.UUID, since time.Time, lock bool) (int64, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return 0, err
	}
	const changes = `FROM deal_correction c JOIN deal d ON d.id = c.deal_id
		WHERE c.correction = ANY($1) AND ` + correctionListedSQL + ` >= $2 AND d.owner_id = $3`
	if lock {
		if _, err := tx.Exec(ctx, `SELECT 1 `+changes+` FOR SHARE OF c`, heldCorrections, since, owner); err != nil {
			return 0, fmt.Errorf("deals: holding the changes a morning counts: %w", err)
		}
	}
	var fingerprint int64
	err := tx.QueryRow(ctx, `SELECT coalesce(('x' || substr(md5(string_agg(
		       c.id::text || ':' || coalesce(c.accepted_at::text, '') || ':' || coalesce(c.reversed_at::text, ''),
		       ',' ORDER BY c.id)), 1, 16))::bit(64)::bigint, 0) `+changes, heldCorrections, since, owner).Scan(&fingerprint)
	if err != nil {
		return 0, fmt.Errorf("deals: fingerprinting the changes a morning counts: %w", err)
	}
	return fingerprint, nil
}

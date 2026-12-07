// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Serving a frozen snapshot to somebody narrower than the contact who froze it.
//
// The stored headline is the sum over every deal the ISSUER could see. Handing
// that number to a recipient who cannot see all of them discloses a total
// covering deals they may not read — which is the aggregate disclosure the
// audience rules exist to prevent, and it does not stop being one because the
// rows behind it are hidden.
//
// So a snapshot share never serves won_minor and its siblings. It re-sums the
// contributions the recipient may actually read, and the headline it returns
// is a headline ABOUT THEM. A recipient who can see nothing gets zeroes and a
// count of zero eligible deals, which is the honest answer to what they asked.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SharedSnapshot is one frozen state as one recipient may read it.
type SharedSnapshot struct {
	Readings forecasting.Readings
	// Withheld says something was kept back, and never how much. A count of
	// what a reader may not see is itself a statement about how much of it
	// there is.
	Withheld bool
	// Supported is the Likely and weighted money of the open deals a snapshot
	// froze as still supported by their customer. Only a snapshot frozen under
	// the retired qualified forecast lands on it.
	Supported SupportedMoney
}

// SupportedMoney is the open money the retired qualified forecast counted.
type SupportedMoney struct {
	LikelyMinor, WeightedMinor int64
}

// ReadSharedSnapshot re-sums a snapshot's contributions under the CALLER's
// authority.
//
// Three narrowings compose, and each is a different question. The deal row
// scope is what the recipient may see AT ALL. The field mask on the deal's
// amount excludes a row from the money entirely rather than blanking it,
// because a total that silently omits a masked row and a total that includes
// it are both wrong answers and only exclusion reconciles against a
// drill-through. The snapshot id is which frozen state.
//
// The sums come from the STORED per-deal integers, never re-derived: rounding
// happened once, per deal, at freeze time, and that is what makes a headline
// reconcile to the cent against the rows beneath it.
func ReadSharedSnapshot(
	ctx context.Context, tx pgx.Tx, snapshotID ids.UUID,
) (SharedSnapshot, error) {
	// A snapshot that does not exist is not a snapshot with nothing in it. The
	// aggregate below would answer zeroes for both, and a recipient would read
	// a deleted state as an empty quarter.
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM forecast_snapshot WHERE id = $1)`,
		snapshotID).Scan(&exists); err != nil {
		return SharedSnapshot{}, fmt.Errorf("compose: resolving a shared snapshot: %w", err)
	}
	if !exists {
		return SharedSnapshot{}, apperrors.ErrNotFound
	}

	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	args = append(args, snapshotID)

	visible, err := sharedVisibilityClause(ctx, tx, arg)
	if err != nil {
		return SharedSnapshot{}, err
	}

	// The visibility predicate is a FILTER rather than a WHERE, so ONE pass
	// answers both questions: the totals over the rows this recipient may read,
	// and whether the snapshot held any they may not. Asked as two statements
	// the second could see a different set — nothing writes a frozen snapshot
	// after it is taken, but a predicate evaluated twice is still two answers
	// to one question.
	sql := fmt.Sprintf(`
		SELECT
		  COALESCE(sum(c.base_minor)     FILTER (WHERE c.in_won AND %[1]s), 0),
		  COALESCE(sum(c.base_minor)     FILTER (WHERE c.in_evidence AND %[1]s), 0),
		  COALESCE(sum(c.base_minor)     FILTER (WHERE c.in_open AND %[1]s), 0),
		  COALESCE(sum(c.weighted_minor) FILTER (WHERE c.in_open AND %[1]s), 0),
		  count(*) FILTER (WHERE c.in_open AND %[1]s),
		  -- PRICED is amount_minor. CONVERTED is base_minor, and the deal priced
		  -- in a currency no rate reached is the one population they differ on —
		  -- the population fx_missing_count names two lines below. Counting
		  -- conversion here reports that single gap twice.
		  --
		  -- SECOND WRITER, and it cannot be one helper: forecasting.Compute
		  -- decides this in Go over rows it already holds, while this is an
		  -- aggregate under a per-recipient FILTER that never loads them. The two
		  -- are held equal by TestASharedSnapshotCountsPricingRatherThanConversion,
		  -- which asserts this recompute against the row Compute stored.
		  count(*) FILTER (WHERE c.in_open AND c.amount_minor IS NOT NULL AND %[1]s),
		  count(*) FILTER (WHERE c.in_open AND NOT c.close_provisional AND %[1]s),
		  count(*) FILTER (WHERE c.in_open AND c.exclusion_reason = 'fx_missing' AND %[1]s),
		  -- Whether anything was kept back, asked of THIS snapshot rather than
		  -- inferred from a clause existing. A recipient whose row scope happens
		  -- to cover every deal in the frozen state had nothing withheld, and
		  -- saying otherwise invites them to distrust a complete number.
		  count(*) FILTER (WHERE NOT %[1]s) > 0,
		  -- A snapshot frozen before the threshold existed carries none.
		  COALESCE((SELECT s.likely_threshold FROM forecast_snapshot s WHERE s.id = $1), 0),
		  -- The retired qualified forecast counted only the deals frozen as
		  -- eligible; excluded, unsupported and unknown deals stayed out.
		  COALESCE(sum(c.base_minor) FILTER (
		    WHERE c.in_open AND c.in_evidence AND c.qualification = 'eligible' AND %[1]s), 0),
		  COALESCE(sum(c.weighted_minor) FILTER (
		    WHERE c.in_open AND c.qualification = 'eligible' AND %[1]s), 0),
		  %[2]s
		FROM forecast_contribution c
		JOIN deal d ON d.id = c.deal_id
		WHERE c.snapshot_id = $1`, visible, sharedBySourceSQL(visible))

	var r forecasting.Readings
	var withheld bool
	var supported SupportedMoney
	sources := forecasting.ProbabilitySources()
	totals := make([]forecasting.SourceTotal, len(sources))
	dest := []any{
		&r.WonMinor, &r.EvidenceMinor, &r.OpenMinor, &r.WeightedMinor,
		&r.EligibleCount, &r.PricedCount, &r.ConfirmedDateCount, &r.FxMissingCount,
		&withheld, &r.LikelyThreshold, &supported.LikelyMinor, &supported.WeightedMinor,
	}
	for i := range totals {
		dest = append(dest, &totals[i].OpenMinor, &totals[i].WeightedMinor)
	}
	if err := tx.QueryRow(ctx, sql, args...).Scan(dest...); err != nil {
		return SharedSnapshot{}, fmt.Errorf("compose: re-summing a shared snapshot: %w", err)
	}
	r.BySource = make(map[forecasting.ProbabilitySource]forecasting.SourceTotal, len(sources))
	for i, source := range sources {
		r.BySource[source] = totals[i]
	}
	return SharedSnapshot{Readings: r, Withheld: withheld, Supported: supported}, nil
}

// sharedBySourceSQL is the open and weighted sums per probability source, in
// the order of forecasting.ProbabilitySources. A row frozen before sources were
// kept carries none, and its probability then came from the stage.
func sharedBySourceSQL(visible string) string {
	var cols []string
	for _, source := range forecasting.ProbabilitySources() {
		match := fmt.Sprintf("c.in_open AND COALESCE(c.probability_source, '%s') = '%s' AND %s",
			forecasting.SourceStage, source, visible)
		cols = append(cols,
			fmt.Sprintf("COALESCE(sum(c.base_minor) FILTER (WHERE %s), 0)", match),
			fmt.Sprintf("COALESCE(sum(c.weighted_minor) FILTER (WHERE %s), 0)", match))
	}
	return strings.Join(cols, ",\n\t\t  ")
}

// sharedRange draws the range over the rows a shared headline sums: the rows
// SharedSnapshotRows reads, before any narrowing to the reader's own deals. The
// stored range covers rows the recipient may not see, so it is never served.
func sharedRange(rows []SharedContribution) *forecasting.Range {
	contributions := make([]forecasting.Contribution, 0, len(rows))
	for _, row := range rows {
		contribution := forecasting.Contribution{
			DealID: row.DealID.String(), StageID: row.StageID, BaseMinor: row.BaseMinor,
			InWon: row.InWon, InOpen: row.InOpen, EvidenceN: row.EvidenceN, Effect: row.Effect,
		}
		if row.ChanceInUse != nil {
			contribution.StageProbability = *row.ChanceInUse
		}
		contributions = append(contributions, contribution)
	}
	drawn, ok := forecasting.ForecastRange(contributions)
	if !ok {
		return nil
	}
	return &drawn
}

// sharedVisibilityClause is what a share recipient may read of a frozen
// snapshot, as one SQL predicate over the contribution's deal aliased `d`.
//
// ONE function because the headline and the CSV must narrow identically. Two
// predicates built separately drift, and the way they show it is a file whose
// rows do not add up to the total printed above them.
//
// Two narrowings, and they answer different questions. The row scope is what
// this seat may see at all — on a deal it renders TRUE, because a deal is an
// identity table read by every seat (auth/tableclass.go). The field mask on the
// amount EXCLUDES a row from the money rather than blanking it, because a total
// that silently omits a masked row and one that includes it are both wrong, and
// only exclusion reconciles against the rows beneath it.
//
// An archived deal is NOT excluded: it was in the pipeline when the state was
// frozen, and dropping it now would make a frozen number change after the fact.
func sharedVisibilityClause(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, error) {
	// The POPULATION this recipient may measure, resolved against their own
	// lens and never against the link's.
	//
	// Row scope does not answer it: a deal is an identity table read by every
	// seat, so the clause above renders TRUE and a rep opening a workspace
	// snapshot was handed the whole installation's contributions — and the CSV
	// export served the same wider set. A link may narrow what its opener sees
	// and must not widen it, or issuing one becomes a way to lend authority.
	//
	// Requested is deliberately EMPTY: the recipient asked for nothing, so this
	// resolves to their own default, which is the most they may see.
	// Excludes unowned rows even from the recipient's own default — a shared
	// snapshot is a forecast commitment number, the same reasoning
	// forecastseam.go's ForecastDeals carries.
	_, population, err := AnalyticsPopulationClause(ctx, tx, RequestedScope{}, "d", arg, unownedIsExcluded)
	if err != nil {
		return "", err
	}
	if population == "" {
		population = sqlUnnarrowed
	}
	scopeClause, err := auth.ScopeClauseFor(ctx, tableDeal, "d", arg)
	if err != nil {
		return "", err
	}
	if scopeClause == "" {
		scopeClause = sqlUnnarrowed
	}
	maskClause, masked, err := auth.MaskDerivedExcludedClause(ctx, tx, tableDeal, "amount_minor_base", "d", arg)
	if err != nil {
		return "", err
	}
	if !masked || maskClause == "" {
		maskClause = sqlUnnarrowed
	}
	return fmt.Sprintf("(%s AND %s AND %s)", scopeClause, maskClause, population), nil
}

// SharedContribution is one deal's row as one recipient may read it.
type SharedContribution struct {
	DealID            ids.UUID
	DealName          string
	Owner             *ids.UUID
	AmountMinor       *int64
	Currency          string
	BaseMinor         *int64
	EffectiveClose    *time.Time
	ProbabilitySource string
	InWon             bool
	InOpen            bool
	ExclusionReason   string
	// What the deal's weight was made of when frozen; nil on a row frozen
	// before it was kept.
	WeightedMinor    *int64
	TypedProbability *int
	ChanceInUse      *int
	EvidenceN        *int
	// StageID groups the rows whose chance the range draws once.
	StageID string
	Signals []string
	// SignalFacts is the frozen signals with their facts, as JSON.
	SignalFacts *string
	Effect      *float64
}

// SharedSnapshotRows reads the per-deal rows behind a shared headline, under
// the SAME narrowing the headline was summed under.
//
// One predicate, built once and used by both: a CSV whose rows and whose total
// disagree is worse than no CSV, because somebody reconciles it by hand and
// concludes the product is wrong about one of them. Rendering the two from
// separately-built predicates is exactly how they come to disagree.
func SharedSnapshotRows(
	ctx context.Context, tx pgx.Tx, snapshotID ids.UUID,
) ([]SharedContribution, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	args = append(args, snapshotID)

	visible, err := sharedVisibilityClause(ctx, tx, arg)
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT c.deal_id, d.name, c.owner_id, c.amount_minor, c.currency,
		       c.base_minor, c.effective_close_date, c.probability_source,
		       c.in_won, c.in_open, COALESCE(c.exclusion_reason, ''),
		       c.weighted_minor, c.typed_probability, c.stage_probability, c.evidence_n,
		       c.risk_signals, c.risk_signal_facts::text, c.risk_effect, c.stage_id
		FROM forecast_contribution c
		JOIN deal d ON d.id = c.deal_id
		WHERE c.snapshot_id = $1 AND %s
		ORDER BY d.name, c.deal_id`, visible), args...)
	if err != nil {
		return nil, fmt.Errorf("compose: reading a shared snapshot's rows: %w", err)
	}
	defer rows.Close()

	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SharedContribution, error) {
		var c SharedContribution
		var currency, source *string
		var stage *ids.UUID
		err := row.Scan(&c.DealID, &c.DealName, &c.Owner, &c.AmountMinor, &currency,
			&c.BaseMinor, &c.EffectiveClose, &source,
			&c.InWon, &c.InOpen, &c.ExclusionReason,
			&c.WeightedMinor, &c.TypedProbability, &c.ChanceInUse, &c.EvidenceN, &c.Signals, &c.SignalFacts, &c.Effect, &stage)
		if stage != nil {
			c.StageID = stage.String()
		}
		if currency != nil {
			c.Currency = *currency
		}
		if source != nil {
			c.ProbabilitySource = *source
		}
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("compose: collecting a shared snapshot's rows: %w", err)
	}
	return out, nil
}

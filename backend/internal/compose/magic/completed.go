// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package magic

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CompletedRead is the common admission and ordering behind Home and change history.
type CompletedRead struct {
	Lines                []commonapi.MagicLine
	Floor, CountWithheld bool
	NotShown             []briefapi.MagicNotShown
	Unavailable          []briefapi.WorklistSourceUnavailable
}

// CompletedChanges applies the same admission, grouping and paging to both surfaces.
func (s *Service) CompletedChanges(ctx context.Context, since, through time.Time, limit int) (CompletedRead, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return CompletedRead{}, err
	}
	ctx = context.WithValue(ctx, completedThroughKey{}, through)
	receipt := briefapi.MagicReceipt{Done: []commonapi.MagicLine{}}
	width := limit + 1
	err := database.WithSnapshot(ctx, s.pool, func(ctx context.Context) error {
		return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error { return s.drawDone(ctx, tx, since, width, &receipt) })
	})
	if err != nil {
		return CompletedRead{}, err
	}
	decided, floor, unavailable, err := s.decidedPage(ctx, receipt.Done, since, width)
	if err != nil {
		return CompletedRead{}, err
	}
	lines := mergeNewestFirst(receipt.Done, decided, width)
	for i := range lines {
		if lines[i].CountIsFloor != nil && *lines[i].CountIsFloor {
			floor = true
		}
	}
	out := CompletedRead{Lines: lines[:min(limit, len(lines))], Floor: floor || len(lines) > limit, NotShown: receipt.NotShown}
	if receipt.NotShownCountWithheld != nil {
		out.CountWithheld = *receipt.NotShownCountWithheld
	}
	out.Unavailable, err = withheldCompletedSources(ctx)
	if err != nil {
		return CompletedRead{}, err
	}
	if unavailable {
		out.Unavailable = append(out.Unavailable, briefapi.WorklistSourceUnavailable{Source: sourceStagedApproval, Reason: briefapi.WorklistSourceUnavailableReasonWithheld})
	}
	return out, nil
}

func withheldCompletedSources(ctx context.Context) ([]briefapi.WorklistSourceUnavailable, error) {
	types := slices.Sorted(maps.Keys(scopedTypes))
	types = append(types, typeActivity)
	sources := []briefapi.WorklistSourceUnavailable{}
	for _, kind := range types {
		err := auth.Require(ctx, kind, principal.ActionRead)
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			sources = append(sources, briefapi.WorklistSourceUnavailable{Source: kind, Reason: briefapi.WorklistSourceUnavailableReasonWithheld})
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	return sources, nil
}

type completedThroughKey struct{}

func completedThrough(ctx context.Context) *time.Time {
	through, ok := ctx.Value(completedThroughKey{}).(time.Time)
	if !ok || through.IsZero() {
		return nil
	}
	return &through
}

func completedCutoff(ctx context.Context, arg func(any) int) string {
	if through := completedThrough(ctx); through != nil {
		return fmt.Sprintf(" AND a.occurred_at <= $%d -- occurred_at raw: audit grouping keyset cutoff\n", arg(*through))
	}
	return ""
}

type ownedDealsKey struct{}

// ForOwnedDeals narrows Home before grouping and paging. History keeps team changes.
func ForOwnedDeals(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownedDealsKey{}, true)
}

func completedScope(ctx context.Context, table, alias string, arg func(any) int) (string, error) {
	if table != typeDeal || ctx.Value(ownedDealsKey{}) != true {
		return auth.WorksOnClause(ctx, table, alias, arg)
	}
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return "", err
	}
	// An archive receipt still belongs to the owner who can undo it.
	return fmt.Sprintf("%s.owner_id = $%d", alias, arg(actor.UserID)), nil
}

// Approvals can name a deal outside the audit page, including a closed deal.
func (s *Service) filterDecided(ctx context.Context, rows []DecidedReceipt) ([]DecidedReceipt, error) {
	if ctx.Value(ownedDealsKey{}) != true {
		return rows, nil
	}
	var candidates []ids.UUID
	for _, r := range rows {
		if r.TargetType == typeDeal {
			candidates = append(candidates, r.TargetID)
		}
	}
	if len(candidates) == 0 {
		return rows, nil
	}
	owned := map[ids.UUID]bool{}
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		err := auth.Require(ctx, typeDeal, principal.ActionRead)
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil
		}
		if err != nil {
			return err
		}
		var args []any
		arg := func(value any) int { args = append(args, value); return len(args) }
		scope, err := auth.ScopeClauseFor(ctx, typeDeal, "e", arg)
		if err != nil {
			return err
		}
		owner, err := completedScope(ctx, typeDeal, "e", arg)
		if err != nil {
			return err
		}
		query := fmt.Sprintf("SELECT e.id FROM deal e WHERE %s AND e.id = ANY($%d)", owner, arg(candidates))
		if scope != "" {
			query += " AND (" + scope + ")"
		}
		deals, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		keys, err := pgx.CollectRows(deals, pgx.RowTo[ids.UUID])
		if err != nil {
			return err
		}
		for _, id := range keys {
			owned[id] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r DecidedReceipt) bool { return r.TargetType == typeDeal && !owned[r.TargetID] }), nil
}

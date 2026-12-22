// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// Slot numbers are meaningful only within the same ordered portfolio.
type leadQueueCursor struct {
	Order     string    `json:"order,omitempty"`
	AsOf      time.Time `json:"as_of"`
	Position  int       `json:"position"`
	Rank      int       `json:"rank"`
	Score     int       `json:"score"`
	CreatedAt time.Time `json:"created_at"`
	ID        ids.UUID  `json:"id"`
}

const (
	leadQueueRankBreached = iota
	leadQueueRankAtRisk
	leadQueueRankWithinTarget
	leadQueueRankInactive
	leadQueueRankDormant
)

// encodeLeadQueueCursor renders the queue's position, and it can genuinely
// fail: the position carries two instants read off rows, and a timestamp
// outside year 0..9999 — which Postgres stores and this product never writes —
// has no JSON form. The caller answers the read rather than paging past a
// position it cannot name.
func encodeLeadQueueCursor(cursor leadQueueCursor) (string, error) {
	return storekit.EncodeOpaque(cursor)
}

func decodeLeadQueueCursor(token string) (leadQueueCursor, error) {
	cursor, err := storekit.DecodeOpaque[leadQueueCursor](token)
	if err != nil {
		return leadQueueCursor{}, err
	}
	// The envelope proves the token is ours; these prove it names a position in
	// THIS queue. A zero instant or id is `{}` unmarshalling cleanly, and a
	// rank or score outside its range is a token edited by hand — both would
	// otherwise page from a place no row occupies.
	if cursor.AsOf.IsZero() || cursor.CreatedAt.IsZero() || cursor.ID.IsZero() {
		return leadQueueCursor{}, &storekit.MalformedCursorError{}
	}
	if cursor.Position < 0 || cursor.Rank < leadQueueRankBreached || cursor.Rank > leadQueueRankDormant || cursor.Score < 0 || cursor.Score > 100 {
		return leadQueueCursor{}, &storekit.MalformedCursorError{}
	}
	return cursor, nil
}

type personalLeadOrder struct {
	join, position, revision string
}

// The personal review can be unavailable without making the list unavailable.
// Pin that fallback for all following pages of the same read.
func (s *Store) personalOrder(ctx context.Context, tx pgx.Tx, in ListLeadsInput, asOf time.Time, cursor *leadQueueCursor, arg func(any) int) (personalLeadOrder, error) {
	order := personalLeadOrder{position: "0::bigint"}
	actor, ok := principal.Actor(ctx)
	if !ok || s.leadOrder == nil || in.OwnerID == nil || actor.UserID != in.OwnerID.UUID || !auth.ReadGranted(ctx, "activity") || in.Status != nil && *in.Status == "dormant" {
		return order, nil
	}
	order.revision = "fallback"
	if cursor != nil && cursor.Order == order.revision {
		return order, nil
	}
	var keys []ids.UUID
	err := database.WithDegradableSavepoint(ctx, tx, time.Second, func(tx pgx.Tx) error {
		var err error
		keys, err = s.leadOrder(ctx, tx, actor.UserID, asOf)
		return err
	})
	if err != nil {
		if cursor != nil {
			return order, fmt.Errorf("resume lead order: %w", err)
		}
		slog.WarnContext(ctx, "personal lead order unavailable", "error", err)
		return order, nil
	}
	order.revision = fmt.Sprintf("%x", sha256.Sum256(fmt.Append(nil, actor.UserID, keys)))
	order.join = storekit.SQLf(" LEFT JOIN unnest($%d::uuid[]) WITH ORDINALITY AS personal_order(ordered_id, slot) ON ordered_id=lead.id ", arg(keys))
	order.position = "COALESCE(personal_order.slot,2147483647)"
	return order, nil
}

func (s *Store) listLeadWorkQueue(ctx context.Context, in ListLeadsInput) ([]crmcontracts.Lead, storekit.Page, error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	limit := storekit.ClampLimit(in.Limit)
	policy, err := s.slaPolicy(ctx)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	var leads []crmcontracts.Lead
	var page storekit.Page
	err = s.txSnapshot(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx, leadEntity)
		if err != nil {
			return err
		}
		prepared, err := withLeadTaskIdentities(ctx, tx)
		if err != nil {
			return err
		}
		leads, page, err = s.readLeadWorkQueue(prepared, tx, in, active, limit, policy)
		return err
	})
	return leads, page, err
}

func (s *Store) readLeadWorkQueue(ctx context.Context, tx pgx.Tx, in ListLeadsInput, active []fieldcatalog.Column, limit int, policy leadSLAPolicy) ([]crmcontracts.Lead, storekit.Page, error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	asOf := slaNow(ctx)
	offset, err := storekit.ListOffset(in.Offset, in.Cursor)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	var cursor *leadQueueCursor
	if in.Cursor != nil && *in.Cursor != "" {
		decoded, err := decodeLeadQueueCursor(*in.Cursor)
		if err != nil {
			return nil, storekit.Page{}, err
		}
		cursor = &decoded
		asOf = decoded.AsOf
	}
	// The filters, the rank, the columns and the scanner all judge the page's
	// instant, the cursor's on a continuation page.
	ctx = withPinnedSLANow(ctx, asOf)
	where, args, arg, err := leadQueueWhere(ctx, in, active, policy)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	// Most Worklist reads have no unplanned inquiry. Check that narrow
	// queue before loading the seller's entire active portfolio.
	if in.UnplannedWebsiteReply && cursor == nil {
		var found bool
		probe := "SELECT EXISTS (SELECT 1 FROM lead WHERE " + strings.Join(where, " AND ") + ")"
		if err := tx.QueryRow(ctx, probe, *args...).Scan(&found); err != nil || !found {
			return nil, storekit.Page{}, err
		}
	}
	order, err := s.personalOrder(ctx, tx, in, asOf, cursor, arg)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	if cursor != nil && order.revision != cursor.Order {
		return nil, storekit.Page{}, &storekit.MalformedCursorError{}
	}
	join, position := order.join, order.position
	rank := leadQueueRank(ctx, policy, arg, asOf)
	if auth.ReadGranted(ctx, "activity") && (in.Status == nil || *in.Status == string(LeadStatusNew)) {
		rank = fmt.Sprintf("CASE WHEN %s THEN %d ELSE %s END", dormantLeadSQL(ctx, arg), leadQueueRankDormant, rank)
	}
	if cursor != nil {
		where = append(where, storekit.SQLf("("+position+","+rank+", -score, created_at, id) > ($%d, $%d, $%d, $%d, $%d)",
			arg(cursor.Position), arg(cursor.Rank), arg(-cursor.Score), arg(cursor.CreatedAt), arg(cursor.ID)))
	}
	columns, err := leadColumns(ctx, arg)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	query := `SELECT ` + columns + storekit.SelectSuffix(active) + `, ` + rank +
		` AS queue_rank, ` + position + ` AS queue_position FROM lead ` + join + ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY queue_position, queue_rank, score DESC, created_at, id` + storekit.PageWindow(limit, offset)
	return s.readLeadQueuePage(ctx, tx, leadQueueRead{
		sql: query, args: *args, active: active, asOf: asOf, order: order.revision,
		total: storekit.PageCount{Cursor: in.Cursor, Offset: offset, Limit: limit, Count: func() (storekit.ListCount, error) {
			return storekit.CountList(ctx, leadEntity, leadEntity, func(arg func(any) int) ([]string, error) {
				return leadListWhere(ctx, in, active, policy, arg)
			})
		}},
	}, policy)
}

func leadQueueWhere(ctx context.Context, in ListLeadsInput, active []fieldcatalog.Column, policy leadSLAPolicy) ([]string, *[]any, func(any) int, error) {
	args := []any{}
	arg := func(value any) int { args = append(args, value); return len(args) }
	where := []string{whereAlways}
	scope, err := auth.ScopeClauseFor(ctx, leadEntity, "", arg)
	if err != nil {
		return nil, nil, nil, err
	}
	if scope != "" {
		where = append(where, scope)
	}
	filters, err := leadListWhere(ctx, in, active, policy, arg)
	if err != nil {
		return nil, nil, nil, err
	}
	return append(where, filters...), &args, arg, nil
}

// Potential breaks ties only after a real inquiry and its response window.
func leadQueueRank(ctx context.Context, policy leadSLAPolicy, arg func(any) int, asOf time.Time) string {
	owed := fmt.Sprint(leadQueueRankWithinTarget)
	if policy.enabled {
		deadline := storekit.SQLf("COALESCE(routed_at, created_at) + $%d * interval '1 minute'", arg(policy.targetMinutes()))
		now := arg(asOf)
		owed = fmt.Sprintf(`CASE WHEN %s < $%d THEN %d
			WHEN %s - $%d * interval '1 minute' <= $%d THEN %d ELSE %s END`,
			deadline, now, leadQueueRankBreached, deadline, arg(int(policy.atRisk()/time.Minute)), now, leadQueueRankAtRisk, owed)
	}
	return fmt.Sprintf("CASE WHEN %s THEN %s WHEN %s THEN %d ELSE %d END", leadOwesAReplySQL, owed, leadWroteAgainSQL(ctx, arg), leadQueueRankWithinTarget, leadQueueRankInactive)
}

// leadQueueRead is one queue page's statement, the instant it judges the SLA
// at, and the count behind its total.
type leadQueueRead struct {
	order  string
	sql    string
	args   []any
	active []fieldcatalog.Column
	asOf   time.Time
	total  storekit.PageCount
}

func (s *Store) readLeadQueuePage(ctx context.Context, tx pgx.Tx, read leadQueueRead, policy leadSLAPolicy) ([]crmcontracts.Lead, storekit.Page, error) {
	limit, asOf := read.total.Limit, read.asOf
	var leads []crmcontracts.Lead
	var ranks, positions []int

	rows, err := tx.Query(ctx, read.sql, read.args...)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var rank, position int
		lead, err := scanLead(rows, read.active, policy, asOf, systemtext.Locale(ctx), &rank, &position)
		if err != nil {
			return nil, storekit.Page{}, err
		}
		leads = append(leads, lead)
		ranks = append(ranks, rank)
		positions = append(positions, position)
	}
	if err := rows.Err(); err != nil {
		return nil, storekit.Page{}, err
	}
	matching, err := read.total.Total(ctx, tx, len(leads))
	if err != nil {
		return nil, storekit.Page{}, fmt.Errorf("count lead: %w", err)
	}
	// This page path must stamp writability before offering edits to colleagues’ rows.
	if err := s.attachLeadRows(ctx, tx, leads); err != nil {
		return nil, storekit.Page{}, err
	}
	page := storekit.Page{Total: matching}
	if len(leads) > limit {
		leads = leads[:limit]
		last := leads[limit-1]
		next, err := encodeLeadQueueCursor(leadQueueCursor{
			Order: read.order, AsOf: asOf, Position: positions[limit-1], Rank: ranks[limit-1], Score: last.Score, CreatedAt: last.CreatedAt, ID: ids.UUID(last.Id),
		})
		if err != nil {
			return nil, storekit.Page{}, err
		}
		page = storekit.Page{HasMore: true, NextCursor: next, Total: matching}
	}
	if leads == nil {
		leads = []crmcontracts.Lead{}
	}
	return leads, page, nil
}

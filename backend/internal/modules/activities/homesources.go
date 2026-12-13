// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// What a Home row says about the passage it rests on, and about a passage the
// reader may not open.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HomeSource is the outline of one activity a Home row cites: what kind it is,
// when it happened and who it concerns. It carries no subject and no body.
type HomeSource struct {
	ID         ids.UUID
	Kind       string
	OccurredAt time.Time
	Direction  *string
	// AuthorID is the colleague who wrote it, when a colleague did.
	AuthorID *ids.UUID
	// ContactID is the first contact the activity is filed under.
	ContactID *ids.UUID
}

// HomeSourcesTx reads the outline of each activity the reader may open.
// One that the reader may not open, or that is archived, is absent.
func HomeSourcesTx(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) (map[ids.UUID]HomeSource, error) {
	out := map[ids.UUID]HomeSource{}
	if len(activityIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsArg := arg(activityIDs)
	content, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	where := fmt.Sprintf("a.id = ANY($%d) AND "+activityLive, idsArg)
	if content != "" {
		where += " AND " + content
	}
	rows, err := tx.Query(ctx, `SELECT a.id, a.kind, a.occurred_at, a.direction, a.source_author_id,
			(SELECT l.contact_id FROM activity_link l WHERE l.activity_id = a.id AND l.contact_id IS NOT NULL
			  ORDER BY l.created_at, l.id LIMIT 1)
		FROM activity a WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read the outline of the activities a row cites: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s HomeSource
		if err := rows.Scan(&s.ID, &s.Kind, &s.OccurredAt, &s.Direction, &s.AuthorID, &s.ContactID); err != nil {
			return nil, err
		}
		out[s.ID] = s
	}
	return out, rows.Err()
}

// HomeHolder names who holds an activity and when it happened, and nothing of
// its content.
type HomeHolder struct {
	ActivityID ids.UUID
	HolderID   *ids.UUID
	At         time.Time
}

// HomeHoldersTx names the colleague who holds each activity. The reader may
// have no access to the activity itself. The answer is the holder and the time
// of the exchange, which the product tells a seller who is told about a newer
// exchange on a deal. It reads no subject, body or address. It still asks for
// the reader's grant to read activities, so a seat with none learns nothing.
func HomeHoldersTx(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) (map[ids.UUID]HomeHolder, error) {
	out := map[ids.UUID]HomeHolder{}
	if len(activityIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT a.id, a.occurred_at, COALESCE(
			(SELECT p.user_id FROM activity_participant p WHERE p.activity_id = a.id AND p.user_id IS NOT NULL
			  ORDER BY (p.role = 'from') DESC, p.created_at, p.id LIMIT 1),
			(SELECT ci.user_id FROM capture_import ci WHERE ci.activity_id = a.id AND ci.user_id IS NOT NULL
			  ORDER BY ci.id LIMIT 1),
			`+writerSeatExpr+`)
		FROM activity a WHERE a.id = ANY($1) AND `+activityLive, activityIDs)
	if err != nil {
		return nil, fmt.Errorf("read who holds the exchanges a reader may not open: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var h HomeHolder
		if err := rows.Scan(&h.ActivityID, &h.At, &h.HolderID); err != nil {
			return nil, err
		}
		out[h.ActivityID] = h
	}
	return out, rows.Err()
}

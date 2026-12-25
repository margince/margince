// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package briefs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// HomeBrief is what Home reads of the user's briefs. It holds when the newest
// run was generated. It also holds the advice the last accepted morning email
// named for each deal.
type HomeBrief struct {
	// Check for retained priorities in this trip even when the delegate expired.
	HasOrder    bool
	MailCovered bool
	// GeneratedAt is when the newest run was generated, nil when there is none.
	// Home marks a deal as new when its newest event is later than this.
	GeneratedAt *time.Time
	// Sent is the last morning email the relay accepted before now, nil when
	// there was none. Decisions fingerprint the advice it named, by deal id.
	Sent *SubmittedMail
}

// HomeBriefTx reads both in one statement, so the Home read keeps its count.
// A deal the last email did not name has no record, and Home then does not call
// it unchanged.
func HomeBriefTx(ctx context.Context, tx pgx.Tx, userID ids.UUID, now time.Time) (HomeBrief, error) {
	var batch pgx.Batch
	var out HomeBrief
	if err := out.Queue(ctx, &batch, userID, now, nil); err != nil {
		return out, err
	}
	err := tx.SendBatch(ctx, &batch).Close()
	return out, err
}

// Queue lets Home fetch the brief and the current assessment in one trip.
func (out *HomeBrief) Queue(ctx context.Context, batch *pgx.Batch, userID ids.UUID, now time.Time, deals []ids.UUID) error {
	args := []any{userID, now.UTC()}
	arg := func(v any) int { args = append(args, v); return len(args) }
	covered := "false"
	if deals != nil {
		var err error
		covered, err = mailCoveredSQL(ctx, deals, arg)
		if err != nil {
			return err
		}
	}
	var sentAt *time.Time
	var raw []byte
	batch.Queue(`
		SELECT (SELECT generated_at FROM brief_run WHERE user_id = $1
		         ORDER BY generated_at DESC, id DESC LIMIT 1),
		       m.mail_submitted_at, m.mail_decisions, EXISTS(SELECT FROM home_priority_order WHERE user_id=$1), `+covered+`
		FROM (SELECT 1) one
		LEFT JOIN LATERAL (
		    SELECT mail_submitted_at, coalesce(mail_decisions, '{}'::jsonb) AS mail_decisions
		      FROM brief_run
		     WHERE user_id = $1 AND mail_submitted_at IS NOT NULL AND mail_submitted_at < $2
		     ORDER BY mail_submitted_at DESC LIMIT 1) m ON true`, args...).QueryRow(func(row pgx.Row) error {
		err := row.Scan(&out.GeneratedAt, &sentAt, &raw, &out.HasOrder, &out.MailCovered)
		if err != nil {
			return err
		}
		if sentAt != nil {
			sent := SubmittedMail{At: *sentAt, Decisions: map[string]string{}}
			if err := json.Unmarshal(raw, &sent.Decisions); err != nil {
				return fmt.Errorf("brief: the last mail's decisions are unreadable: %w", err)
			}
			out.Sent = &sent
		}
		return nil
	})
	return nil
}

// Home only needs the waiting queue when a confirmed request could be
// outside the seller's own deals. The queue still checks each visible card.
func mailCoveredSQL(ctx context.Context, deals []ids.UUID, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "activity") {
		return "true", nil
	}
	content, err := auth.ActivityMessageContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`NOT EXISTS (SELECT FROM activity a WHERE a.archived_at IS NULL
	AND a.kind IN ('email','message') AND %s
	AND NOT EXISTS (SELECT FROM activity_link l WHERE l.activity_id=a.id AND l.deal_id=ANY($%d::uuid[]))
	AND (%s))`, storekit.AsksUsClause("a"), arg(deals), content), nil
}

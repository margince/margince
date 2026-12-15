// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstanding

// One notice when new buyer activity moves a deal into Act now or Review. It
// goes to the deal's owner, whose own Home row shows the move. The key is the
// deal and the activity. A second capture of the same mail raises nothing, and
// neither does a rewrite of the standing on the same evidence.

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// buyerActivityWindow is how recent a capture must be to count as the cause of
// a move. The standing consumer runs within seconds of the capture.
const buyerActivityWindow = 15 * time.Minute

// BuyerNotices raises the notice of a deal that buyer activity moved.
type BuyerNotices struct {
	store *notices.Store
	now   func() time.Time
	log   *slog.Logger
}

// NewBuyerNotices binds the notice store.
func NewBuyerNotices(store *notices.Store, log *slog.Logger) *BuyerNotices {
	return &BuyerNotices{store: store, now: time.Now, log: log}
}

// WithClock sets the clock the window is read against.
func (b *BuyerNotices) WithClock(now func() time.Time) *BuyerNotices {
	moved := *b
	moved.now = now
	return &moved
}

func asksForAction(state *string) bool {
	return state != nil && (*state == string(dealstatus.StateActNow) || *state == string(dealstatus.StateReview))
}

// OnMove is the callback of dealstatus.StoredStandings.WithMoves. It is best
// effort inside a savepoint: a refused notice never fails the recompute.
func (b *BuyerNotices) OnMove(ctx, seat context.Context, tx pgx.Tx, move dealstatus.StandingMove) error {
	if move.Evidence == nil || asksForAction(move.Before) || !asksForAction(&move.After) {
		return nil
	}
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		b.log.WarnContext(ctx, "a buyer notice could not open its savepoint", "deal", move.Deal, "error", err)
		return nil
	}
	if err := b.raise(ctx, seat, savepoint, move); err != nil {
		b.log.WarnContext(ctx, "a buyer's activity could not raise its notice", "deal", move.Deal, "error", err)
		if rollback := savepoint.Rollback(ctx); rollback != nil {
			b.log.WarnContext(ctx, "the savepoint of a buyer notice could not be rolled back", "error", rollback)
		}
		return nil
	}
	if err := savepoint.Commit(ctx); err != nil {
		b.log.WarnContext(ctx, "a buyer notice could not be kept", "deal", move.Deal, "error", err)
	}
	return nil
}

func (b *BuyerNotices) raise(ctx, seat context.Context, tx pgx.Tx, move dealstatus.StandingMove) error {
	now := b.now()
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	evidence, deal, owner := arg(*move.Evidence), arg(move.Deal), arg(move.Owner)
	since, asOf := arg(now.Add(-buyerActivityWindow)), arg(now)
	// A standing is stored for an owner who cannot sign in too. Only an owner
	// who can sign in gets the notice.
	// The owner's own seat decides what the notice may rest on. With no clause
	// to build, nothing is raised.
	content, err := auth.ActivityContentClause(seat, "a", arg)
	if err != nil || content == "" {
		return nil //nolint:nilerr // fail closed: no clause, no notice
	}
	var activity ids.UUID
	var name string
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT a.id, d.name FROM activity a
		  JOIN activity_link l ON l.activity_id = a.id AND l.deal_id = $%d
		  JOIN deal d ON d.id = l.deal_id
		 WHERE a.id = $%d AND a.archived_at IS NULL AND a.restricted_at IS NULL AND (%s)
		   AND a.occurred_at > $%d AND a.occurred_at <= $%d -- occurred_at raw: age bound of the notice window
		   AND EXISTS (SELECT 1 FROM app_user u WHERE u.id = $%d AND `+identity.LiveMemberSQL("u")+`)
		   AND `+relstrength.BuyerActivitySQL("a", fmt.Sprintf("$%d::timestamptz", asOf)), deal, evidence, content, since, asOf, owner, asOf), args...).Scan(&activity, &name)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading the buyer activity that moved a deal: %w", err)
	}
	subject := systemtext.Sentence("notice.buyer_activity.subject", systemtext.Text(name))
	body := systemtext.Sentence("notice.buyer_activity.body")
	_, err = b.store.CreateTx(ctx, tx, notices.NewNotice{
		Recipient: ids.From[ids.UserKind](move.Owner), Kind: notices.KindBuyerActivity,
		Subject: systemtext.Canonical(subject, textlang.English), Body: systemtext.Canonical(body, textlang.English),
		SystemText: &systemtext.Message{Version: 1, Subject: subject, Body: body},
		DedupeKey:  fmt.Sprintf("buyer-activity:%s:%s", move.Deal, activity),
		Target:     notices.Target{Type: "deal", ID: move.Deal},
	})
	return err
}

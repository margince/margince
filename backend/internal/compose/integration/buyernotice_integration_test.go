// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// New buyer activity that moves a deal into Act now or Review raises one
// notice for the deal's owner. The seller's own mail raises none. A second
// recompute on the same mail raises none. A seat that switched the class off
// sees none in its centre.

import (
	"log/slog"
	"testing"

	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (x *storedEnv) forgetStanding(t *testing.T, deal ids.UUID) {
	t.Helper()
	x.e.WsExec(t, `UPDATE deal SET standing = NULL, standing_state = NULL, standing_version = NULL WHERE id = $1`, deal)
}

func buyerNotices(t *testing.T, e *integration.Env, deal ids.UUID) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'buyer_activity' AND target_id = $1`, deal)
}

func TestABuyersMailRaisesOneNoticeAndTheSellersOwnMailNone(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	x.stored = x.stored.WithMoves(dealstanding.NewBuyerNotices(notices.NewStore(nil), slog.Default()).OnMove)
	deal := askedDeal(t, seeded)

	x.forgetStanding(t, deal.id)
	x.recompute(t, []ids.UUID{deal.id})
	if got := buyerNotices(t, e, deal.id); got != 1 {
		t.Fatalf("a buyer's mail moved the deal and raised %d notices, want 1", got)
	}
	x.forgetStanding(t, deal.id)
	x.recompute(t, []ids.UUID{deal.id})
	if got := buyerNotices(t, e, deal.id); got != 1 {
		t.Fatalf("the same mail raised %d notices after a second recompute, want still 1", got)
	}
	if got := e.WsScalar(t, `SELECT recipient_user_id::text FROM notice WHERE kind = 'buyer_activity' AND target_id = $1`, deal.id); got != e.Rep1.String() {
		t.Errorf("the notice went to %s, want the deal's owner %s", got, e.Rep1)
	}

	e.WsExec(t, `DELETE FROM notice WHERE kind = 'buyer_activity'`)
	for _, mail := range deal.mails {
		e.WsExec(t, `UPDATE activity SET direction = 'outbound' WHERE id = $1`, mail)
	}
	x.forgetStanding(t, deal.id)
	x.recompute(t, []ids.UUID{deal.id})
	if got := buyerNotices(t, e, deal.id); got != 0 {
		t.Errorf("the seller's own mail raised %d notices, want none", got)
	}
}

func TestASeatThatSwitchedTheClassOffSeesNoBuyerNotice(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	x.stored = x.stored.WithMoves(dealstanding.NewBuyerNotices(notices.NewStore(nil), slog.Default()).OnMove)
	deal := askedDeal(t, seeded)
	x.forgetStanding(t, deal.id)
	x.recompute(t, []ids.UUID{deal.id})
	unread := func() int {
		page, err := notices.NewStore(e.DB()).ListFor(x.reader, 20, "")
		if err != nil {
			t.Fatal(err)
		}
		return page.UnreadCount
	}
	if unread() != 1 {
		t.Fatalf("a seat with the default setting has %d unread, want 1", unread())
	}
	e.WsExec(t, `INSERT INTO notification_preference (user_id, class, delivery) VALUES ($1, 'system', 'off')`, e.Rep1)
	if page := unread(); page != 0 {
		t.Errorf("a seat with the class off has %d unread, want 0", page)
	}
}

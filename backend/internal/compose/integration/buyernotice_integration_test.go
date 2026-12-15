// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// New buyer activity that moves a deal into Act now or Review raises one
// notice for the deal's owner. The notice rests on the activity the standing
// cites, and only while that activity is current by its own time. The seller's
// own mail, a backfilled mail and a move with no buyer mail raise none. A seat
// that switched the class off sees none in its centre.

import (
	"log/slog"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (x *storedEnv) forgetStanding(t *testing.T, deal ids.UUID) {
	t.Helper()
	x.e.WsExec(t, `UPDATE deal SET standing = NULL, standing_state = NULL, standing_version = NULL WHERE id = $1`, deal)
}

// withNotices raises the buyer notice from the moves the recompute stores.
func (x *storedEnv) withNotices() {
	notice := dealstanding.NewBuyerNotices(notices.NewStore(nil), slog.Default()).WithClock(func() time.Time { return x.now })
	x.stored = x.stored.WithMoves(notice.OnMove)
}

// mailsHappened sets when the deal's mails were written, relative to the clock.
func (x *storedEnv) mailsHappened(t *testing.T, deal standingDeal, before time.Duration) {
	t.Helper()
	for _, mail := range deal.mails {
		x.e.WsExec(t, `UPDATE activity SET occurred_at = $2 WHERE id = $1`, mail, x.now.Add(-before))
	}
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
	x.withNotices()
	deal := askedDeal(t, seeded)

	x.mailsHappened(t, deal, 2*24*time.Hour)
	x.forgetStanding(t, deal.id)
	x.recompute(t, []ids.UUID{deal.id})
	if got := buyerNotices(t, e, deal.id); got != 0 {
		t.Fatalf("a backfilled mail raised %d notices, want none", got)
	}

	x.mailsHappened(t, deal, 5*time.Minute)
	x.forgetStanding(t, deal.id)
	x.recompute(t, []ids.UUID{deal.id})
	if got := buyerNotices(t, e, deal.id); got != 1 {
		t.Fatalf("a current buyer mail moved the deal and raised %d notices, want 1", got)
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

func TestADealMovedWithNoBuyerMailRaisesNoNotice(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	x.withNotices()
	var quiet []ids.UUID
	for _, d := range seeded.fixture {
		if len(d.mails) == 0 {
			quiet = append(quiet, d.id)
			x.forgetStanding(t, d.id)
		}
	}
	if len(quiet) == 0 {
		t.Fatal("the fixture holds no deal without mail")
	}
	x.recompute(t, quiet)
	if got := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'buyer_activity'`); got != 0 {
		t.Errorf("a clock or task move raised %d notices, want none", got)
	}
}

func TestASeatThatSwitchedTheClassOffSeesNoBuyerNotice(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	x.withNotices()
	deal := askedDeal(t, seeded)
	x.mailsHappened(t, deal, 5*time.Minute)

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

func TestAnOwnerWhoCannotSignInGetsNoBuyerNoticeButKeepsTheStanding(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	x.withNotices()
	deal := askedDeal(t, seeded)
	x.mailsHappened(t, deal, 5*time.Minute)
	e.WsExec(t, `UPDATE app_user SET status = 'invited', archived_at = NULL WHERE id = $1`, e.Rep1)

	x.forgetStanding(t, deal.id)
	x.recompute(t, []ids.UUID{deal.id})
	if got := e.WsScalar(t, `SELECT (standing IS NOT NULL)::text FROM deal WHERE id = $1`, deal.id); got != "true" {
		t.Errorf("the invited owner's deal has no stored standing")
	}
	if got := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'buyer_activity'`); got != 0 {
		t.Errorf("an invited owner got %d buyer notices, want none", got)
	}
}

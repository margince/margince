// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package briefs

// Noise is not buyer activity. The seller's own mail, a system's mail and a
// call nobody answered leave a deal's momentum where it was. The buyer's own
// mail and a call that reached them move it.

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func momentumOf(t *testing.T, b *briefEnv, deal ids.UUID) float64 {
	t.Helper()
	ranking, err := b.engine.Rank(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range ranking.Queue {
		if item.DealID == deal {
			return item.Features.Momentum
		}
	}
	t.Fatalf("deal %v is not in the queue %v", deal, queueDeals(ranking.Queue))
	return 0
}

func TestNoiseDoesNotMoveADealsMomentum(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := testworkspace.OwnerConn(t)
	noise := []struct{ name, columns, values string }{
		{"the seller's own mail", "direction", "'outbound'"},
		{"a sending system's mail", "direction, sender_is_machine", "'inbound', true"},
		{"a newsletter", "direction, bulk_mail_attested", "'inbound', true"},
		{"a calendar notice", "direction, calendar_method", "'inbound', 'REQUEST'"},
	}
	for _, n := range noise {
		id := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, `+n.columns+`)
			VALUES ($1, 'email', 'noise', '2026-06-04T02:00:00Z', 'manual', 'human:x', `+n.values+`)`)
		recordfixture.LinkActivity(t, owner, id, "deal", b.dealB)
		if got := momentumOf(t, b, b.dealB); got != briefMomentumUnchanged {
			t.Fatalf("after %s the momentum is %v, want the unchanged %v", n.name, got, briefMomentumUnchanged)
		}
	}
	unanswered := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, direction, call_outcome)
		VALUES ($1, 'call', 'no answer', '2026-06-04T03:00:00Z', 'manual', 'human:x', 'outbound', 'not_reached')`)
	recordfixture.LinkActivity(t, owner, unanswered, "deal", b.dealB)
	if got := momentumOf(t, b, b.dealB); got != briefMomentumUnchanged {
		t.Fatalf("after a call nobody answered the momentum is %v, want %v", got, briefMomentumUnchanged)
	}
}

func TestTheBuyersOwnMailMovesTheMomentum(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := testworkspace.OwnerConn(t)
	reply := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, direction)
		VALUES ($1, 'email', 'Can we talk', '2026-06-04T04:00:00Z', 'manual', 'human:x', 'inbound')`)
	recordfixture.LinkActivity(t, owner, reply, "deal", b.dealB)
	if got := momentumOf(t, b, b.dealB); got != briefMomentumChanged {
		t.Fatalf("after the buyer's mail the momentum is %v, want %v", got, briefMomentumChanged)
	}
}

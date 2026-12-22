// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"errors"
	"maps"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// chatDealPerms lets Rep1 move messages and file them on deals.
func chatDealPerms() principal.Permissions {
	perms := testworkspace.ActivityLifecyclePerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["deal"] = principal.ObjectGrant{Read: true, Update: true}
	return perms
}

func dealLinks(t *testing.T, e *Env, activity, deal ids.UUID) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM activity_link WHERE activity_id = $1 AND deal_id = $2`, activity, deal)
}

// A chat is one thread forever. Moving its rest onto a deal with "Replace
// existing link" leaves the messages filed on other deals where they are.
func TestMovingTheRestOfAChatLeavesTheMessagesFiledOnOtherDeals(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	pipeline, open, _ := DealFixture(t, e)
	dealA, dealB, dealC := e.SeedDeal(t, "Deal A", pipeline, open, &e.Rep1), e.SeedDeal(t, "Deal B", pipeline, open, &e.Rep1),
		e.SeedDeal(t, "Deal C", pipeline, open, &e.Rep1)
	chat := "telegram:1:" + ids.NewV7().String()
	message := func(deal *ids.UUID) ids.UUID {
		id := SeedIDRow(t, owner, chatMessageOn, chat, "telegram", "connector:telegram", "inbound")
		if deal != nil {
			LinkActivity(t, owner, id, "deal", *deal)
		}
		return id
	}
	onA := []ids.UUID{message(&dealA), message(&dealA)}
	onB := []ids.UUID{message(&dealB), message(&dealB)}
	unfiled := []ids.UUID{message(nil), message(nil)}
	anchor := message(nil)

	out, err := e.Activities.RelinkThread(e.As(e.Rep1, []ids.UUID{e.Team1}, chatDealPerms()), ids.From[ids.ActivityKind](anchor),
		activities.RelinkActivityInput{EntityType: "deal", EntityID: dealC, ReplaceExistingOfType: true})
	if err != nil {
		t.Fatalf("moving the rest of the chat: %v", err)
	}
	if out.Relinked != len(unfiled)+1 {
		t.Errorf("relinked = %d, want the %d messages not filed on another deal", out.Relinked, len(unfiled)+1)
	}
	for id, deal := range map[ids.UUID]ids.UUID{onA[0]: dealA, onA[1]: dealA, onB[0]: dealB, onB[1]: dealB} {
		if dealLinks(t, e, id, deal) != 1 || dealLinks(t, e, id, dealC) != 0 {
			t.Errorf("message %s left its deal %s for the moved chat's deal", id, deal)
		}
	}
	for _, id := range append(unfiled, anchor) {
		if dealLinks(t, e, id, dealC) != 1 {
			t.Errorf("message %s of the chat's rest is not on the chosen deal", id)
		}
	}
}

// The anchor's own deal is the one being corrected, so its messages move with it.
func TestMovingTheRestOfAChatTakesTheMessagesOnTheAnchorsOwnDeal(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	pipeline, open, _ := DealFixture(t, e)
	wrong, right := e.SeedDeal(t, "Wrong deal", pipeline, open, &e.Rep1), e.SeedDeal(t, "Right deal", pipeline, open, &e.Rep1)
	chat := "telegram:1:" + ids.NewV7().String()
	filed := make([]ids.UUID, 3)
	for i := range filed {
		filed[i] = SeedIDRow(t, owner, chatMessageOn, chat, "telegram", "connector:telegram", "inbound")
		LinkActivity(t, owner, filed[i], "deal", wrong)
	}

	if _, err := e.Activities.RelinkThread(e.As(e.Rep1, []ids.UUID{e.Team1}, chatDealPerms()), ids.From[ids.ActivityKind](filed[2]),
		activities.RelinkActivityInput{EntityType: "deal", EntityID: right, ReplaceExistingOfType: true}); err != nil {
		t.Fatalf("moving the chat: %v", err)
	}
	for _, id := range filed {
		if dealLinks(t, e, id, right) != 1 || dealLinks(t, e, id, wrong) != 0 {
			t.Errorf("message %s stayed on the anchor's wrong deal", id)
		}
	}
}

// One move commits in one transaction. A chat with more messages than one move
// takes is refused whole, and the refusal names the way out.
func TestALongChatIsRefusedWholeAndNothingMoves(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	pipeline, open, _ := DealFixture(t, e)
	deal := e.SeedDeal(t, "Deal", pipeline, open, &e.Rep1)
	chat := "telegram:1:" + ids.NewV7().String()
	e.WsExec(t, `INSERT INTO activity (id, kind, channel_provider, body, occurred_at, source, captured_by, thread_key, direction)
		SELECT gen_random_uuid(), 'message', 'telegram', 'body', now() - make_interval(hours => n), 'telegram', 'connector:telegram', $1, 'inbound'
		  FROM generate_series(1, 500) AS n`, chat)
	anchor := SeedIDRow(t, owner, chatMessageOn, chat, "telegram", "connector:telegram", "inbound")

	_, err := e.Activities.RelinkThread(e.As(e.Rep1, []ids.UUID{e.Team1}, chatDealPerms()), ids.From[ids.ActivityKind](anchor),
		activities.RelinkActivityInput{EntityType: "deal", EntityID: deal, ReplaceExistingOfType: true})
	var detailed *httperr.DetailedError
	if !errors.As(err, &detailed) || detailed.Status != http.StatusUnprocessableEntity {
		t.Fatalf("moving 501 messages → %v, want a 422 that says how many and what to do", err)
	}
	if moved := e.WsCount(t, `SELECT count(*) FROM activity_link WHERE deal_id = $1`, deal); moved != 0 {
		t.Errorf("%d messages moved, want none", moved)
	}
}

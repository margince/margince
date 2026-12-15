// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A chat's thread key is the provider's own chat id, so a chat is one
// conversation however long it runs. Each reader of SameCorrespondenceSQL is
// pinned to that: the whole chat belongs, and no other chat does.

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// chatTurn is one message of the chat its thread key names. A team reply sent
// by seat names that seat as its sender; a customer's message names none.
func chatTurn(t *testing.T, e *Env, chat string, seat *ids.UUID) ids.UUID {
	t.Helper()
	direction, source, by := "inbound", "telegram", "connector:telegram"
	if seat != nil {
		direction, source, by = "outbound", "manual", "human:"+seat.String()
	}
	id := SeedIDRow(t, OwnerConn(t), chatMessageOn, chat, source, by, direction)
	if seat != nil {
		e.WsExec(t, `INSERT INTO activity_participant (activity_id, role, user_id) VALUES ($1, 'from', $2)`, id, *seat)
	}
	return id
}

func chatReader() principal.Permissions {
	return principal.Permissions{RoleKeys: []string{roleRep}, Objects: map[string]principal.ObjectGrant{
		objActivity: {Read: true}, objContact: {Read: true},
	}, RowScope: principal.RowScopeAll}
}

// A replier who answered earlier in the chat is on its conversation; one who
// answered only another chat is not.
func TestAReplierWhoAnsweredEarlierInTheChatIsOnItsConversation(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, chatReader())
	for name, want := range map[string]bool{"the same chat": true, "another chat": false} {
		t.Run(name, func(t *testing.T) {
			chat := "telegram:1:" + ids.NewV7().String()
			answered := chat
			if !want {
				answered = "telegram:1:" + ids.NewV7().String()
			}
			chatTurn(t, e, answered, &e.Rep1)
			anchor := chatTurn(t, e, chat, nil)

			standing, err := e.Activities.ConversationStandingFor(ctx, ids.From[ids.ActivityKind](anchor))
			if err != nil {
				t.Fatalf("reading the standing: %v", err)
			}
			if standing.OnConversation != want {
				t.Errorf("on the conversation = %v, want %v", standing.OnConversation, want)
			}
		})
	}
}

// The conversation of a chat message lists every message of the chat, the
// customer's and the team's, and none of another chat.
func TestTheConversationOfAChatMessageIsTheWholeChat(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	chat := "telegram:1:" + ids.NewV7().String()
	thread := []ids.UUID{chatTurn(t, e, chat, nil), chatTurn(t, e, chat, &e.Rep2), chatTurn(t, e, chat, nil)}
	other := chatTurn(t, e, "telegram:1:"+ids.NewV7().String(), nil)
	anchor := thread[len(thread)-1]
	limit := 50

	rows, _, err := e.Activities.ListActivities(e.As(e.Rep1, []ids.UUID{e.Team1}, chatReader()),
		activities.ListActivitiesInput{ConversationOf: &anchor, Limit: &limit})
	if err != nil {
		t.Fatalf("listing the conversation: %v", err)
	}
	listed := map[ids.UUID]bool{}
	for _, row := range rows {
		listed[ids.UUID(row.Id)] = true
	}
	for _, id := range thread {
		if !listed[id] {
			t.Errorf("message %s of the chat is not in its conversation", id)
		}
	}
	if listed[other] {
		t.Error("a message of another chat is in the conversation")
	}
}

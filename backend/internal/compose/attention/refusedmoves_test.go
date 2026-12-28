// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"testing"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func activityReader() context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:test", UserID: ids.NewV7(), SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"read_only"},
			Objects:  map[string]principal.ObjectGrant{"activity": {Read: true}},
			RowScope: principal.RowScopeAll,
		},
	})
}

func rowWith(action commonapi.WorklistMoveAction) briefapi.WorklistItem {
	return briefapi.WorklistItem{Move: &commonapi.WorklistMove{Action: action}}
}

func TestEveryListOnThePageBlocksTheMovesThisReaderMayNotTake(t *testing.T) {
	optional := []briefapi.WorklistItem{rowWith(commonapi.WorklistMoveActionDraftEmail)}
	page := briefapi.Worklist{
		Queue: []briefapi.WorklistItem{
			rowWith(commonapi.WorklistMoveActionCreateTask),
			rowWith(commonapi.WorklistMoveActionOpenTask),
			{},
		},
		OptionalRelationships: &optional,
		Focus:                 &briefapi.WorklistFocus{Items: []briefapi.WorklistItem{rowWith(commonapi.WorklistMoveActionDraftReply)}},
	}
	markRefusedMoves(activityReader(), &page)
	for name, move := range map[string]*commonapi.WorklistMove{
		"queue create_task":    page.Queue[0].Move,
		"optional draft_email": (*page.OptionalRelationships)[0].Move,
		"focus draft_reply":    page.Focus.Items[0].Move,
	} {
		if move.BlockedReason == nil {
			t.Errorf("%s was offered live to a reader without activity.create", name)
		}
	}
	if got := page.Queue[1].Move.BlockedReason; got != nil {
		t.Errorf("open_task only reads, and was refused: %q", *got)
	}
}

func TestEverySubjectTypeNamesAnObjectARoleCanGrant(t *testing.T) {
	for _, subject := range contractEnum(t, "AttentionSubjectType") {
		row := briefapi.WorklistItem{Subject: &commonapi.AttentionSubject{Type: commonapi.AttentionSubjectType(subject)}}
		if object := moveRecord(row); !(identity.RbacObjects{}).Grantable(object) {
			t.Errorf("subject type %q names %q, which no role can grant, so its moves are refused to everyone", subject, object)
		}
	}
}

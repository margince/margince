// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (c *telegramEnv) listedLink(t *testing.T, id string) capture.BusinessConnection {
	t.Helper()
	links, err := c.channelStore().ListBusinessConnections(c.adminCtx(t))
	if err != nil {
		t.Fatalf("listing the business links: %v", err)
	}
	for _, link := range links {
		if link.ID.String() == id {
			return link
		}
	}
	t.Fatalf("link %s is not listed", id)
	return capture.BusinessConnection{}
}

func TestAnApprovedAccountThatWaitsAgainCountsTheMessagesItDidNotKeep(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	link := func(id int64, connection string) businessUpdate {
		return businessUpdate{updateID: id, connectionID: connection, ownerID: 880301, firstName: "Ida", enabled: true}
	}
	message := func(id int64, connection string) businessMessage {
		return businessMessage{updateID: id, messageID: id, chatID: 770301, fromID: 770301, connection: connection, text: "hello"}
	}

	team := c.readerTeam(t)
	c.deliver(t, sub, link(6301, "bc-1"))
	row, _ := c.businessRow(t, "880301")
	// A link never approved has no seat, so what it refuses is not counted.
	c.deliverMessage(t, sub, message(6302, "bc-1"))
	first := c.listedLink(t, row.id)
	if first.LinkChangedAt == nil || first.HeldForApproval != 0 {
		t.Fatalf("a first link reads changed=%v held=%d, want its link date and nothing counted", first.LinkChangedAt, first.HeldForApproval)
	}

	if _, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), team); err != nil {
		t.Fatalf("approving: %v", err)
	}
	c.deliver(t, sub, link(6303, "bc-2"))
	c.deliverMessage(t, sub, message(6304, "bc-2"))
	c.deliverMessage(t, sub, message(6305, "bc-2"))

	waiting := c.listedLink(t, row.id)
	if waiting.Status != "pending_approval" || waiting.HeldForApproval != 2 {
		t.Fatalf("the relinked account is %q with %d held, want pending_approval with the 2 new messages counted", waiting.Status, waiting.HeldForApproval)
	}
	if waiting.LinkChangedAt == nil || !waiting.LinkChangedAt.After(*first.LinkChangedAt) {
		t.Errorf("the change date is %v, want the second link's, after the first's %v", waiting.LinkChangedAt, first.LinkChangedAt)
	}
	for _, update := range []int64{6304, 6305} {
		if n := c.rawCaptures(t, update); n != 0 {
			t.Errorf("update %d left %d raw captures; a held message keeps nothing but its count", update, n)
		}
	}

	approved, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), team)
	if err != nil {
		t.Fatalf("approving again: %v", err)
	}
	if approved.HeldForApproval != 0 || approved.LinkChangedAt != nil {
		t.Errorf("approval answered held=%d changed=%v, want the count cleared and no pending date", approved.HeldForApproval, approved.LinkChangedAt)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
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
	if first.LinkChangedAt != nil || first.HeldForApproval != nil {
		t.Fatalf("a first link reads changed=%v held=%d, want no date and no count", first.LinkChangedAt, heldOf(first))
	}

	if _, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), team); err != nil {
		t.Fatalf("approving: %v", err)
	}
	c.deliver(t, sub, link(6303, "bc-2"))
	c.deliverMessage(t, sub, message(6304, "bc-2"))
	c.deliverMessage(t, sub, message(6305, "bc-2"))

	waiting := c.listedLink(t, row.id)
	if waiting.Status != "pending_approval" || heldOf(waiting) != 2 {
		t.Fatalf("the relinked account is %q with %d held, want pending_approval with the 2 new messages counted", waiting.Status, heldOf(waiting))
	}
	if waiting.LinkChangedAt == nil {
		t.Errorf("the relinked account has no change date")
	}
	renamed := link(6306, "bc-2")
	renamed.firstName = "Ida B."
	c.deliver(t, sub, renamed)
	if still := c.listedLink(t, row.id); !equalTimes(still.LinkChangedAt, waiting.LinkChangedAt) || heldOf(still) != 2 {
		t.Errorf("a resend during the wait reads changed=%v held=%d, want the wait's start %v and its 2 messages", still.LinkChangedAt, heldOf(still), waiting.LinkChangedAt)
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
	if heldOf(approved) != 0 || approved.LinkChangedAt != nil {
		t.Errorf("approval answered held=%d changed=%v, want the count cleared and no pending date", heldOf(approved), approved.LinkChangedAt)
	}
}

func TestAWaitThatStartsAgainCountsFromZero(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	link := func(id int64, connection string, enabled bool) businessUpdate {
		return businessUpdate{updateID: id, connectionID: connection, ownerID: 880302, firstName: "Ola", enabled: enabled}
	}
	message := func(id int64, connection string) businessMessage {
		return businessMessage{updateID: id, messageID: id, chatID: 770302, fromID: 770302, connection: connection, text: "hello"}
	}

	c.deliver(t, sub, link(6401, "bc-1", true))
	row, _ := c.businessRow(t, "880302")
	if _, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), c.readerTeam(t)); err != nil {
		t.Fatalf("approving: %v", err)
	}
	c.deliver(t, sub, link(6402, "bc-2", true))
	c.deliverMessage(t, sub, message(6403, "bc-2"))
	before := c.listedLink(t, row.id)
	if heldOf(before) != 1 {
		t.Fatalf("the first wait counted %d, want 1", heldOf(before))
	}

	c.deliver(t, sub, link(6404, "bc-2", false))
	c.deliver(t, sub, link(6405, "bc-2", true))
	again := c.listedLink(t, row.id)
	if again.Status != "pending_approval" || heldOf(again) != 0 {
		t.Fatalf("the account switched off and on reads %q with %d held, want pending_approval counting from 0", again.Status, heldOf(again))
	}
	if again.LinkChangedAt == nil || !again.LinkChangedAt.After(*before.LinkChangedAt) {
		t.Errorf("the new wait is dated %v, want after the first wait's %v", again.LinkChangedAt, before.LinkChangedAt)
	}
}

func equalTimes(a, b *time.Time) bool {
	return (a == nil) == (b == nil) && (a == nil || a.Equal(*b))
}

// heldOf reads a link's count, with -1 for one the server does not know.
func heldOf(link capture.BusinessConnection) int {
	if link.HeldForApproval == nil {
		return -1
	}
	return *link.HeldForApproval
}

func TestAWaitFromBeforeTheCountStaysUncountedUntilApproval(t *testing.T) {
	t.Parallel()
	// The upgrade leaves NULL on every state row it finds. A seat with no row gets one
	// from whichever writer comes first. Neither wait began counted.
	waitsFromBeforeTheCount := map[string]string{
		"a row the upgrade found": `UPDATE capture_sync_state SET held_for_approval = NULL WHERE connection_id = $1`,
		"no row":                  `DELETE FROM capture_sync_state WHERE connection_id = $1`,
	}
	for name, before := range waitsFromBeforeTheCount {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			uncountedWaitIsUnknownUntilApproval(t, before)
		})
	}
}

func uncountedWaitIsUnknownUntilApproval(t *testing.T, before string) {
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	link := func(id int64, connection string) businessUpdate {
		return businessUpdate{updateID: id, connectionID: connection, ownerID: 880303, firstName: "Uma", enabled: true}
	}

	team := c.readerTeam(t)
	c.deliver(t, sub, link(6501, "bc-1"))
	row, _ := c.businessRow(t, "880303")
	approved, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), team)
	if err != nil {
		t.Fatalf("approving: %v", err)
	}
	c.deliver(t, sub, link(6502, "bc-2"))
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), before, *approved.SeatID); err != nil {
			return err
		}
		return capture.RecordChatDeliveryTx(context.Background(), tx, ids.MustParse(row.id))
	}); err != nil {
		t.Fatalf("leaving the count unknown: %v", err)
	}
	c.deliverMessage(t, sub, businessMessage{updateID: 6503, messageID: 6503, chatID: 770303, fromID: 770303, connection: "bc-2", text: "hello"})

	if waiting := c.listedLink(t, row.id); waiting.HeldForApproval != nil || waiting.LinkChangedAt == nil {
		t.Fatalf("an uncounted wait reads held=%d changed=%v, want no count and its date", heldOf(waiting), waiting.LinkChangedAt)
	}
	again, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), team)
	if err != nil {
		t.Fatalf("approving again: %v", err)
	}
	if heldOf(again) != 0 {
		t.Errorf("approval answered held=%d, want the count started at 0", heldOf(again))
	}
}

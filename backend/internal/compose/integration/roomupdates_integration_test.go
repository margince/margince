// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestRoomUpdateBundlingAndOptOut(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)
	store := dealrooms.NewStore(e.DB())
	ctx := principal.SystemActing(principal.WithCorrelationID(t.Context(), ids.NewV7()), "system:room-test")
	id := ids.MustParse(room.roomID)
	seats, err := store.UpdateReaders(ctx, id)
	if err != nil || len(seats) != 0 {
		t.Fatalf("unopened seat: %v %v", seats, err)
	}
	exchangeFor(t, e, room)
	seats, err = store.UpdateReaders(ctx, id)
	if err != nil || len(seats) != 1 {
		t.Fatalf("opened seat: %v %v", seats, err)
	}
	for range 3 {
		postedThread(t, e, room.roomID, AnyMap{"body": "Confidential text", "request_id": ids.NewV7().String()})
	}
	var first ids.UUID
	if err := e.DB().Pool().QueryRow(ctx, `SELECT id FROM deal_room_comment WHERE room_id=$1 ORDER BY created_at LIMIT 1`, id).Scan(&first); err != nil {
		t.Fatal(err)
	}
	update, err := store.ClaimUpdates(ctx, id, seats[0], first)
	if err != nil || len(update.Changes) != 3 || update.To != room.email || update.Token.IsZero() {
		t.Fatalf("bundle: %+v %v", update, err)
	}
	if err := store.FinishUpdates(ctx, seats[0], update, false); err != nil {
		t.Fatal(err)
	}
	update, err = store.ClaimUpdates(ctx, id, seats[0], first)
	if err != nil || len(update.Changes) != 3 {
		t.Fatalf("refused mail did not retry: %v", err)
	}
	if err := store.FinishUpdates(ctx, seats[0], update, true); err != nil {
		t.Fatal(err)
	}
	replay, err := store.ClaimUpdates(ctx, id, seats[0], first)
	if err != nil || len(replay.Changes) != 0 {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	if status := publicCall(t, e, "POST", "/v1/public/rooms/stop-updates", AnyMap{"credential": update.Token.String()}, nil, nil); status != 204 {
		t.Fatalf("stop: %d", status)
	}
	seats, err = store.UpdateReaders(ctx, id)
	if err != nil || len(seats) != 0 {
		t.Fatalf("stopped seat: %v %v", seats, err)
	}
}

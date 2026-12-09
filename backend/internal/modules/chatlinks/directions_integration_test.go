// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestSyncDirectionsAreIndependentAndEnablingReadsStartsProspectively(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	ctx := e.seat(e.rep)
	state, err := e.store.Link(ctx, RecordDeal, e.deal, LinkRequest{Mode: ModeCreate})
	if err != nil {
		t.Fatal(err)
	}
	e.enableOutbound(t)
	link := state.Link
	event := Event{EventID: ids.NewV7(), EventType: "deal.updated", Tier: TierImportant, Deals: []ids.UUID{e.deal}}
	if err := e.store.RecordEvent(e.system(), event); err != nil {
		t.Fatal(err)
	}
	enabled, disabled := true, false
	state, err = e.store.SetSyncOptions(ctx, RecordDeal, e.deal, SyncOptions{Read: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	if !state.Link.ReadDisabled || state.Link.PostDisabled {
		t.Fatalf("read disable changed outbound: %+v", state.Link)
	}
	pending, err := e.store.PendingFor(e.system(), link.ID)
	if err != nil || len(pending.Items) != 1 {
		t.Fatalf("disabling reads discarded an outbound event: %+v %v", pending, err)
	}
	pulls, err := e.store.PullLinks(e.system(), link.ConnectionID)
	if err != nil || len(pulls) != 0 {
		t.Fatalf("read disabled link still polled: %+v %v", pulls, err)
	}
	state, err = e.store.SetSyncOptions(ctx, RecordDeal, e.deal, SyncOptions{Read: &enabled, Post: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	if state.Link.ReadDisabled || !state.Link.PostDisabled || state.Link.ReadSince == nil {
		t.Fatalf("directions after switch: %+v", state.Link)
	}
	pending, err = e.store.PendingFor(e.system(), link.ID)
	if err != nil || len(pending.Items) != 0 {
		t.Fatalf("queued send survived disabled outbound: %+v %v", pending, err)
	}
	event.EventID = ids.NewV7()
	if err := e.store.RecordEvent(e.system(), event); err != nil {
		t.Fatal(err)
	}
	pending, err = e.store.PendingFor(e.system(), link.ID)
	if err != nil || len(pending.Items) != 0 {
		t.Fatalf("new outbound event queued while disabled: %+v %v", pending, err)
	}
	pulls, err = e.store.PullLinks(e.system(), link.ConnectionID)
	if err != nil || len(pulls) != 1 {
		t.Fatalf("inbound did not remain enabled: %+v %v", pulls, err)
	}
	state, err = e.store.SetSyncOptions(ctx, RecordDeal, e.deal, SyncOptions{Post: &enabled})
	if err != nil || state.Link.PostDisabled || state.Link.ReadDisabled {
		t.Fatalf("re-enable outbound: %+v %v", state, err)
	}
	pending, err = e.store.PendingFor(e.system(), link.ID)
	if err != nil || len(pending.Items) != 0 {
		t.Fatalf("re-enable replayed held posts: %+v %v", pending, err)
	}
}

// The milestones level is gone: the schema refuses it, and Important is the
// level a link saved as milestones now holds.
func TestTheMilestonesLevelIsGone(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	ctx := e.seat(e.rep)
	state, err := e.store.Link(ctx, RecordDeal, e.deal, LinkRequest{Mode: ModeCreate, Verbosity: VerbosityEverything})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(), "UPDATE chat_link SET verbosity='milestones' WHERE id=$1", state.Link.ID); err == nil {
		t.Fatal("the schema still takes the milestones level")
	}
	state, err = e.store.SetVerbosity(ctx, RecordDeal, e.deal, VerbosityImportant)
	if err != nil || state.Link.Verbosity != VerbosityImportant {
		t.Fatalf("setting Important = %+v, %v", state.Link, err)
	}
}

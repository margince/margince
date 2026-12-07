// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// pendingEmailItem links the deal and queues one captured email for it.
func pendingEmailItem(t *testing.T, e *linkEnv) (Link, ids.UUID) {
	t.Helper()
	state, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate})
	if err != nil {
		t.Fatal(err)
	}
	e.enableOutbound(t)
	activity := ids.NewV7()
	if err := e.store.RecordEvent(e.system(), Event{
		EventID: ids.NewV7(), EventType: "activity.captured",
		ActivityID: &activity, Tier: TierImportant, Deals: []ids.UUID{e.deal},
	}); err != nil {
		t.Fatal(err)
	}
	pending, err := e.store.PendingFor(e.system(), state.Link.ID)
	if err != nil || len(pending.Items) != 1 {
		t.Fatalf("pending = %+v, %v; want one item", pending, err)
	}
	return *state.Link, pending.Items[0].ID
}

// lastItemAudit reads one field of the newest update audit row of an item.
func lastItemAudit(t *testing.T, e *linkEnv, item ids.UUID, image, field string) string {
	t.Helper()
	var value string
	if err := e.owner.QueryRow(context.Background(), `SELECT coalesce(CASE $2 WHEN 'before' THEN before->>$3 ELSE after->>$3 END, '')
		FROM audit_log WHERE entity_type='chat_post_item' AND entity_id=$1 AND action='update'
		ORDER BY id DESC LIMIT 1`, item, image, field).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestAReJudgedItemsAuditKeepsTheEarlierFingerprint(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	link, item := pendingEmailItem(t, e)
	for _, fingerprint := range []string{"first-fp", "second-fp"} {
		judgement := Judgement{Fingerprint: fingerprint, Post: true, Outcome: "Kick-off moved"}
		if err := e.store.SetItemJudgement(e.system(), link.ID, item, judgement); err != nil {
			t.Fatal(err)
		}
	}
	if got := lastItemAudit(t, e, item, "before", judgementFingerprintKey); got != "first-fp" {
		t.Errorf("before-image fingerprint = %q, want first-fp", got)
	}
	if got := lastItemAudit(t, e, item, "after", judgementFingerprintKey); got != "second-fp" {
		t.Errorf("after-image fingerprint = %q, want second-fp", got)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_log WHERE entity_id=$1 AND (before::text LIKE '%Kick-off%' OR after::text LIKE '%Kick-off%')`, item); n != 0 {
		t.Errorf("%d audit rows carry the outcome text, want none", n)
	}
}

func TestADeferredItemsAuditCountsItsHold(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	link, item := pendingEmailItem(t, e)
	if err := e.store.DeferPostItem(e.system(), link, item, "model_unavailable", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if got := lastItemAudit(t, e, item, "before", holdsKey); got != "0" {
		t.Errorf("before-image holds = %q, want 0", got)
	}
	if got := lastItemAudit(t, e, item, "after", holdsKey); got != "1" {
		t.Errorf("after-image holds = %q, want 1", got)
	}
}

func TestAnUnfiledItemWaitsAgainOnlyWhenALaterEventFindsItFiled(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	link, item := pendingEmailItem(t, e)
	read, err := e.store.PendingFor(e.system(), link.ID)
	if err != nil {
		t.Fatal(err)
	}
	later := func() {
		t.Helper()
		if err := e.store.RecordEvent(e.system(), Event{
			EventID: ids.NewV7(), EventType: "activity.updated",
			ActivityID: read.Items[0].ActivityID, Tier: TierImportant, Deals: []ids.UUID{e.deal},
		}); err != nil {
			t.Fatal(err)
		}
	}
	consume := func(unfiled []Item) int {
		t.Helper()
		if err := e.store.MarkPosted(e.system(), link.ID, item, "", []ids.UUID{item}, unfiled, MessageDetailBrief); err != nil {
			t.Fatal(err)
		}
		pending, err := e.store.PendingFor(e.system(), link.ID)
		if err != nil {
			t.Fatal(err)
		}
		return len(pending.Items)
	}
	later()
	if waiting := consume(read.Items); waiting != 1 {
		t.Fatal("an item a newer event took over during the flush was consumed as unfiled")
	}
	if read, err = e.store.PendingFor(e.system(), link.ID); err != nil {
		t.Fatal(err)
	}
	if waiting := consume(read.Items); waiting != 0 {
		t.Fatal("an unfiled item stayed pending")
	}
	later()
	if got := lastItemAudit(t, e, item, "after", unfiledKey); got != "false" {
		t.Fatalf("reopen audit after-image unfiled = %q, want false", got)
	}
	if waiting := consume(nil); waiting != 0 {
		t.Fatal("a reopened item did not post")
	}
	later()
	if pending, err := e.store.PendingFor(e.system(), link.ID); err != nil || len(pending.Items) != 0 {
		t.Fatalf("an item whose line posted waits again: %+v %v", pending.Items, err)
	}
}

// A later event, by the outbox's order and not its id, takes a pending item over
// with its own type. Without an outbox row the event ids decide. An older event
// replayed after it changes nothing, nor does the same event on an unfiled item.
func TestALaterEventTakesTheItemWithItsTypeAndAReplayReopensNothing(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	link, item := pendingEmailItem(t, e)
	read, err := e.store.PendingFor(e.system(), link.ID)
	if err != nil {
		t.Fatal(err)
	}
	// skewed is minted first, as on an instance whose clock runs behind. The
	// outbox numbers it last, so it is the latest event all the same.
	unrecorded, older, skewed := ids.NewV7(), ids.NewV7(), ids.NewV7()
	updated := Event{
		EventID: ids.NewV7(), EventType: "activity.updated",
		ActivityID: read.Items[0].ActivityID, Tier: TierImportant, Deals: []ids.UUID{e.deal},
	}
	for _, id := range []ids.UUID{older, updated.EventID, skewed} {
		if _, err := e.owner.Exec(context.Background(), `INSERT INTO event_outbox (stream, envelope, published_at)
			VALUES ('test', jsonb_build_object('event_id', $1::text), now())`, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.store.RecordEvent(e.system(), updated); err != nil {
		t.Fatal(err)
	}
	if read, err = e.store.PendingFor(e.system(), link.ID); err != nil || len(read.Items) != 1 {
		t.Fatalf("pending = %+v, %v; want one item", read.Items, err)
	}
	if got := read.Items[0]; got.EventID != updated.EventID || got.EventType != updated.EventType {
		t.Fatalf("the item holds event %s of type %q, want the later %s of type %q", got.EventID, got.EventType, updated.EventID, updated.EventType)
	}
	replayed := updated
	replayed.EventID, replayed.EventType = older, "activity.captured"
	if err := e.store.RecordEvent(e.system(), replayed); err != nil {
		t.Fatal(err)
	}
	if read, err = e.store.PendingFor(e.system(), link.ID); err != nil || len(read.Items) != 1 {
		t.Fatalf("pending = %+v, %v; want one item", read.Items, err)
	}
	if got := read.Items[0]; got.EventID != updated.EventID || got.EventType != updated.EventType {
		t.Fatalf("an older event replayed late left event %s of type %q, want the newer %s of type %q", got.EventID, got.EventType, updated.EventID, updated.EventType)
	}
	// An older event the outbox no longer holds cannot prove it is later.
	gone := updated
	gone.EventID, gone.EventType = unrecorded, "activity.captured"
	if err := e.store.RecordEvent(e.system(), gone); err != nil {
		t.Fatal(err)
	}
	if read, err = e.store.PendingFor(e.system(), link.ID); err != nil || len(read.Items) != 1 || read.Items[0].EventID != updated.EventID {
		t.Fatalf("pending = %+v, %v; an older event with no outbox row took the item", read.Items, err)
	}
	latest := updated
	latest.EventID, latest.EventType = skewed, "activity.moved"
	if err := e.store.RecordEvent(e.system(), latest); err != nil {
		t.Fatal(err)
	}
	if read, err = e.store.PendingFor(e.system(), link.ID); err != nil || len(read.Items) != 1 || read.Items[0].EventID != skewed {
		t.Fatalf("pending = %+v, %v; want the event the outbox numbered last, whatever its id", read.Items, err)
	}
	// A newer event with no outbox row falls back to its id, minted after the
	// held event's, and takes the item.
	unnumbered := updated
	unnumbered.EventID, unnumbered.EventType = ids.NewV7(), "activity.filed"
	if err := e.store.RecordEvent(e.system(), unnumbered); err != nil {
		t.Fatal(err)
	}
	if read, err = e.store.PendingFor(e.system(), link.ID); err != nil || len(read.Items) != 1 || read.Items[0].EventID != unnumbered.EventID {
		t.Fatalf("pending = %+v, %v; want the newer event with no outbox row, by its id", read.Items, err)
	}
	if err := e.store.MarkPosted(e.system(), link.ID, item, "", []ids.UUID{item}, read.Items, MessageDetailBrief); err != nil {
		t.Fatal(err)
	}
	audits := e.count(t, `SELECT count(*) FROM audit_log WHERE entity_id=$1`, item)

	if err := e.store.RecordEvent(e.system(), updated); err != nil {
		t.Fatal(err)
	}
	if pending, err := e.store.PendingFor(e.system(), link.ID); err != nil || len(pending.Items) != 0 {
		t.Fatalf("a replayed event put the unfiled item back: %+v %v", pending.Items, err)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_log WHERE entity_id=$1`, item); n != audits {
		t.Errorf("a replayed event wrote %d audit rows, want none", n-audits)
	}
}

// A later event keeps the item's hold count and judgement, waiting or reopened,
// so repeated events cannot reset the cap on retries.
func TestALaterEventKeepsTheItemsHoldsAndJudgement(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	link, item := pendingEmailItem(t, e)
	if err := e.store.DeferPostItem(e.system(), link, item, "model_unavailable", time.Nanosecond); err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetItemJudgement(e.system(), link.ID, item, Judgement{Fingerprint: "fp", Post: true, Outcome: "Kick-off moved"}); err != nil {
		t.Fatal(err)
	}
	read, err := e.store.PendingFor(e.system(), link.ID)
	if err != nil {
		t.Fatal(err)
	}
	later := func() {
		t.Helper()
		if err := e.store.RecordEvent(e.system(), Event{
			EventID: ids.NewV7(), EventType: "activity.updated",
			ActivityID: read.Items[0].ActivityID, Tier: TierImportant, Deals: []ids.UUID{e.deal},
		}); err != nil {
			t.Fatal(err)
		}
	}
	kept := func(when, judgement string) {
		t.Helper()
		var holds, fingerprint, outcome string
		if err := e.owner.QueryRow(context.Background(), `SELECT coalesce(detail->>'holds',''), coalesce(detail->'judgement'->>'fp',''),
			coalesce(detail->'judgement'->>'outcome','') FROM chat_post_item WHERE id=$1`, item).Scan(&holds, &fingerprint, &outcome); err != nil {
			t.Fatal(err)
		}
		if holds != "1" || fingerprint != judgement || outcome != "Kick-off moved" {
			t.Errorf("%s: the item holds %q, judgement %q with outcome %q; want 1, %q and the seeded outcome", when, holds, fingerprint, outcome, judgement)
		}
	}
	later()
	kept("taken over while waiting", "fp")
	if read, err = e.store.PendingFor(e.system(), link.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.store.MarkPosted(e.system(), link.ID, item, "", []ids.UUID{item}, read.Items, MessageDetailBrief); err != nil {
		t.Fatal(err)
	}
	later()
	if pending, err := e.store.PendingFor(e.system(), link.ID); err != nil || len(pending.Items) != 1 || pending.Items[0].ID != item {
		t.Fatalf("the second event did not put the item back in the queue: %+v %v", pending.Items, err)
	}
	kept("reopened", "fp")
}

// An ended sync counts the messages the chat holds. A post that carried no line
// left none, so it is not counted.
func TestAnEndedSyncCountsOnlyPostsThatLeftAMessage(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	link, item := pendingEmailItem(t, e)
	if err := e.store.MarkPosted(e.system(), link.ID, item, "", []ids.UUID{item}, nil, MessageDetailBrief); err != nil {
		t.Fatal(err)
	}
	if err := e.store.Unlink(e.seat(e.rep), RecordDeal, e.deal); err != nil {
		t.Fatal(err)
	}
	state, err := e.store.GetState(e.seat(e.rep), RecordDeal, e.deal)
	if err != nil {
		t.Fatal(err)
	}
	if state.LastSync == nil {
		t.Fatal("the unlinked record reports no ended sync")
	}
	if state.LastSync.RetainedMessages != 0 {
		t.Errorf("retained messages = %d, want 0: the post left nothing in the chat", state.LastSync.RetainedMessages)
	}
}

// A rewrite that leaves an unfiled item out of its post marks it. A later event
// for its re-filed activity then puts it back in the queue.
func TestAnItemARewriteLeftOutUnfiledWaitsAgainOnTheNextEvent(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	link, item := pendingEmailItem(t, e)
	read, err := e.store.PendingFor(e.system(), link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.MarkPosted(e.system(), link.ID, item, "m1", []ids.UUID{item}, nil, MessageDetailBrief); err != nil {
		t.Fatal(err)
	}
	if err := e.store.MarkRewritten(e.system(), link.ID, "m1", read.Items); err != nil {
		t.Fatal(err)
	}
	if err := e.store.RecordEvent(e.system(), Event{
		EventID: ids.NewV7(), EventType: "activity.updated",
		ActivityID: read.Items[0].ActivityID, Tier: TierImportant, Deals: []ids.UUID{e.deal},
	}); err != nil {
		t.Fatal(err)
	}
	if pending, err := e.store.PendingFor(e.system(), link.ID); err != nil || len(pending.Items) != 1 {
		t.Fatalf("pending = %+v, %v; want the item the rewrite left out back in the queue", pending.Items, err)
	}
}

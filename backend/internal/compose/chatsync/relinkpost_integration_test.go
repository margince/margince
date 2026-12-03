// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatsync

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// fileOnDeal files an activity on the deal through the automatic filing write
// and returns the relink envelope that write put in the outbox.
func (e *flushEnv) fileOnDeal(t *testing.T, activity ids.UUID) events.Envelope {
	t.Helper()
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:test",
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
	})
	err := database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := activities.FileOnDealIfUnfiledTx(ctx, tx, ids.From[ids.ActivityKind](activity), e.deal, nil, "")
		return err
	})
	if err != nil {
		t.Fatalf("filing the activity on the deal: %v", err)
	}
	return e.lastActivityUpdate(t)
}

// lastActivityUpdate reads the newest activity.updated envelope in the outbox.
func (e *flushEnv) lastActivityUpdate(t *testing.T) events.Envelope {
	t.Helper()
	var raw []byte
	if err := e.owner.QueryRow(context.Background(), `SELECT envelope FROM event_outbox
		WHERE envelope->>'type' = 'activity.updated' ORDER BY seq DESC LIMIT 1`).Scan(&raw); err != nil {
		t.Fatalf("reading the relink event: %v", err)
	}
	var env events.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decoding the relink event: %v", err)
	}
	return env
}

func filedActivityPosts(t *testing.T, e *flushEnv) int {
	t.Helper()
	e.flush(t)
	posted := 0
	for _, text := range postTexts(e.chat) {
		posted += strings.Count(text, "Filed later")
	}
	return posted
}

func seedLateNote(t *testing.T, e *flushEnv) ids.UUID {
	t.Helper()
	late := ids.NewV7()
	e.exec(t, `INSERT INTO activity (id, kind, subject, audience, source, captured_by)
		VALUES ($1, 'note', 'Filed later', 'workspace', 'manual', 'human:x')`, late)
	return late
}

func TestAnActivityFiledAfterItsCaptureReachesTheChannelOnce(t *testing.T) {
	e := setupFlush(t)
	late := seedLateNote(t, e)
	e.handle(t, "activity.captured", "activity", late, `{"kind":"note"}`)
	relink := e.fileOnDeal(t, late)
	for range 2 {
		if err := e.sync.HandleEvent(context.Background(), relink); err != nil {
			t.Fatalf("handling the relink event: %v", err)
		}
	}
	if posted := filedActivityPosts(t, e); posted != 1 {
		t.Fatalf("the filed activity appears %d times in the channel, want once: %q", posted, postTexts(e.chat))
	}
}

func TestAnActivityCapturedAfterItsFilingIsNotPostedTwice(t *testing.T) {
	e := setupFlush(t)
	late := seedLateNote(t, e)
	relink := e.fileOnDeal(t, late)
	if err := e.sync.HandleEvent(context.Background(), relink); err != nil {
		t.Fatalf("handling the relink event: %v", err)
	}
	e.handle(t, "activity.captured", "activity", late, `{"kind":"note"}`)
	if posted := filedActivityPosts(t, e); posted != 1 {
		t.Fatalf("the activity appears %d times in the channel, want once: %q", posted, postTexts(e.chat))
	}
}

// moveToDeal moves an activity to the deal through the user's relink, hands
// the consumer the event that write put in the outbox, and answers it.
func (r *materialRig) moveToDeal(t *testing.T, activity, deal ids.UUID) events.Envelope {
	t.Helper()
	in := activities.RelinkActivityInput{EntityType: "deal", EntityID: deal, ReplaceExistingOfType: true}
	if _, err := activities.NewStore(r.e.db()).RelinkActivity(r.e.member(), ids.From[ids.ActivityKind](activity), in); err != nil {
		t.Fatalf("moving the activity to deal %s: %v", deal, err)
	}
	moved := r.e.lastActivityUpdate(t)
	if err := r.e.sync.HandleEvent(context.Background(), moved); err != nil {
		t.Fatalf("handling the move: %v", err)
	}
	return moved
}

func TestAnEmailMovedOffTheRecordAndBackPostsOnItsChannelOnce(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	other := r.e.seedDeal(t, "Other deal", nil)
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	r.moveToDeal(t, email, other)
	if err := r.flush(t); err != nil || len(r.updatesPosted()) != 0 {
		t.Fatalf("an email filed elsewhere reached the channel: %q (%v)", r.updatesPosted(), err)
	}
	back := r.moveToDeal(t, email, r.e.deal)
	if err := r.e.sync.HandleEvent(context.Background(), back); err != nil {
		t.Fatalf("handling the move a second time: %v", err)
	}
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], "Email update") {
		t.Fatalf("the email filed back posted %q, want one email update", got)
	}
	if err := r.e.sync.HandleEvent(context.Background(), back); err != nil {
		t.Fatalf("handling a replay of the move: %v", err)
	}
	r.captured(t, email)
	if err := r.flush(t); err != nil || len(r.updatesPosted()) != 1 {
		t.Fatalf("a later event posted the email again: %q (%v)", r.updatesPosted(), err)
	}
}

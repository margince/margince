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
	t.Parallel()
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
	t.Parallel()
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
func (e *flushEnv) moveToDeal(t *testing.T, activity, deal ids.UUID) events.Envelope {
	t.Helper()
	user := e.member()
	actor, _ := principal.Actor(user)
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true, Update: true}
	in := activities.RelinkActivityInput{EntityType: "deal", EntityID: deal, ReplaceExistingOfType: true}
	if _, err := activities.NewStore(e.db()).RelinkActivity(principal.WithActor(user, actor), ids.From[ids.ActivityKind](activity), in); err != nil {
		t.Fatalf("moving the activity to deal %s: %v", deal, err)
	}
	moved := e.lastActivityUpdate(t)
	if err := e.sync.HandleEvent(context.Background(), moved); err != nil {
		t.Fatalf("handling the move: %v", err)
	}
	return moved
}

func TestAnEmailMovedOffTheRecordAndBackPostsOnItsChannelOnce(t *testing.T) {
	t.Parallel()
	for verbosity, line := range map[string]string{
		chatlinks.VerbosityImportant:  "Email update",
		chatlinks.VerbosityEverything: "New email: Re: Proposal",
	} {
		t.Run(verbosity, func(t *testing.T) {
			r := newMaterialRig(t, "slack", verbosity)
			other := r.e.seedDeal(t, "Other deal", nil)
			email := r.email(t, "Re: Proposal", deadlineAsk)
			r.captured(t, email)
			r.e.moveToDeal(t, email, other)
			r.e.handle(t, "deal.stage_changed", "deal", r.e.deal, `{"to_stage_name":"Proposal"}`)
			if err := r.flush(t); err != nil {
				t.Fatal(err)
			}
			if got := r.updatesPosted(); len(got) != 1 || strings.Contains(got[0], line) {
				t.Fatalf("the stage change did not post alone while the email was filed elsewhere: %q", got)
			}
			back := r.e.moveToDeal(t, email, r.e.deal)
			if err := r.e.sync.HandleEvent(context.Background(), back); err != nil {
				t.Fatalf("handling the move a second time: %v", err)
			}
			if err := r.flush(t); err != nil {
				t.Fatal(err)
			}
			if got := r.updatesPosted(); len(got) != 2 || !strings.Contains(got[1], line) {
				t.Fatalf("the email filed back posted %q, want one %q after the stage change", got, line)
			}
			if err := r.e.sync.HandleEvent(context.Background(), back); err != nil {
				t.Fatalf("handling a replay of the move: %v", err)
			}
			r.captured(t, email)
			if err := r.flush(t); err != nil || len(r.updatesPosted()) != 2 {
				t.Fatalf("a later event posted the email again: %q (%v)", r.updatesPosted(), err)
			}
		})
	}
}

func TestANoteMovedOffTheRecordPostsOnAPlainChannelOnlyOnceFiledBack(t *testing.T) {
	t.Parallel()
	e := setupFlush(t)
	other := e.seedDeal(t, "Other deal", nil)
	note := seedLateNote(t, e)
	if err := e.sync.HandleEvent(context.Background(), e.fileOnDeal(t, note)); err != nil {
		t.Fatalf("handling the filing: %v", err)
	}
	e.moveToDeal(t, note, other)
	if posted := filedActivityPosts(t, e); posted != 0 {
		t.Fatalf("the note filed on another deal posted %d times on this deal's channel: %q", posted, postTexts(e.chat))
	}
	back := e.moveToDeal(t, note, e.deal)
	if posted := filedActivityPosts(t, e); posted != 1 || !strings.Contains(strings.Join(postTexts(e.chat), "\n"), "New note: Filed later") {
		t.Fatalf("the note filed back appears %d times in the channel, want once as a new note: %q", posted, postTexts(e.chat))
	}
	if err := e.sync.HandleEvent(context.Background(), back); err != nil {
		t.Fatalf("handling a replay of the move: %v", err)
	}
	if posted := filedActivityPosts(t, e); posted != 1 {
		t.Fatalf("a replay posted the note again: %q", postTexts(e.chat))
	}
}

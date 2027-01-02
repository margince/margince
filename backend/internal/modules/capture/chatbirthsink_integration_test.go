// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// birthHookRun is a sink wired with an active birth hook, and the views the
// hook was asked about. The seat is a member whose capture imports the message.
type birthHookRun struct {
	ctx     context.Context
	pool    *pgxpool.Pool
	sink    *Sink
	ensurer *recordingEnsurer
	seat    ids.UUID
	mu      sync.Mutex
	asked   []ChatView
}

func newBirthHookRun(t *testing.T, hold bool) *birthHookRun {
	t.Helper()
	ctx, pool := meetingTenureEnv(t)
	ws, _ := ctx.Value(tenantKey{}).(ids.UUID)
	run := &birthHookRun{pool: pool, seat: ids.NewV7(), ensurer: &recordingEnsurer{}}
	if _, err := pool.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
		VALUES ($1, $2, 'Seat', 'active')`, run.seat, run.seat.String()+"@seat.example"); err != nil {
		t.Fatal(err)
	}
	actor, _ := principal.Actor(ctx)
	actor.ID, actor.UserID, actor.OnBehalfOf = "connector:telegram", run.seat, run.seat
	actor.Permissions.Objects = map[string]principal.ObjectGrant{"activity": {Create: true}, "contact": {Create: true}}
	run.ctx = principal.WithActor(ctx, actor)
	run.sink = NewSink(database.BindTo(pool, ids.From[ids.WorkspaceKind](ws))).WithChannelEnsurer(run.ensurer).WithChatHooks(ChatHooks{
		BirthActive: func() bool { return true },
		BirthHold: func(_ context.Context, v ChatView) (bool, []HookChange) {
			run.mu.Lock()
			defer run.mu.Unlock()
			run.asked = append(run.asked, v)
			return hold, nil
		},
	})
	return run
}

func (r *birthHookRun) views() []ChatView {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]ChatView(nil), r.asked...)
}

// birthChatRecord is a message on a shared posture, or a held one, from an unknown sender.
func birthChatRecord(key, posture string) connector.NormalizedRecord {
	return connector.NormalizedRecord{
		EntityType: datasource.EntityActivity,
		NaturalKey: connector.NaturalKey{SourceSystem: "telegram", SourceID: key},
		Fields: ActivityFields{
			Kind: ChatMessageKind, ChannelProvider: "telegram", Body: "hello there", Direction: connector.DirectionInbound,
			OccurredAt: time.Date(2026, 7, 30, 9, 0, 0, 0, time.UTC), pinnedPosture: posture, memberOwned: true,
		},
		Source: "telegram:" + key, CapturedBy: "connector:telegram",
		Counterparty: connector.Counterparty{
			Direction:       connector.DirectionInbound,
			DisplayName:     "Pat",
			ChannelIdentity: connector.ChannelIdentity{Provider: "telegram", ChannelUserID: "u-" + key},
		},
		ThreadKey: "telegram:scope:" + key,
	}
}

func (r *birthHookRun) audience(t *testing.T, id ids.UUID) string {
	t.Helper()
	var audience string
	if err := r.pool.QueryRow(r.ctx, `SELECT audience FROM activity WHERE id = $1`, id).Scan(&audience); err != nil {
		t.Fatal(err)
	}
	return audience
}

// A message captured open to the workspace reaches the birth hook with its
// text. A hold closes the committed row to its participants and files the
// sender link-only. A replay of the same delivery never asks the hook again.
func TestTheSinkAsksTheBirthHookOnceAndCommitsTheHold(t *testing.T) {
	t.Parallel()
	run := newBirthHookRun(t, true)
	rec := birthChatRecord("open-1", PostureShared)
	ref, err := run.sink.Upsert(run.ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	views := run.views()
	if len(views) != 1 || views[0].Text != "hello there" || views[0].Provider != "telegram" {
		t.Fatalf("hook views = %+v, want one with the text", views)
	}
	if got := run.audience(t, ref.ID); got != audienceParticipants {
		t.Errorf("audience = %q, want participants", got)
	}
	if got := run.ensurer.got; !got.LinkOnly {
		t.Errorf("ensure request = %+v, want link-only", got)
	}
	if _, err := run.sink.Upsert(run.ctx, rec); err != nil {
		t.Fatal(err)
	}
	if n := len(run.views()); n != 1 {
		t.Errorf("hook asked %d times after a replay, want once", n)
	}
}

// A message the birth decision holds never reaches the hook at all, and a
// hook that answers no hold leaves an open message open.
func TestTheBirthHookNeverSeesAHeldMessageAndNoHoldLeavesItOpen(t *testing.T) {
	t.Parallel()
	held := newBirthHookRun(t, true)
	if _, err := held.sink.Upsert(held.ctx, birthChatRecord("held-1", PostureHeld)); err != nil {
		t.Fatal(err)
	}
	if n := len(held.views()); n != 0 {
		t.Errorf("the hook saw %d held messages, want none", n)
	}
	open := newBirthHookRun(t, false)
	ref, err := open.sink.Upsert(open.ctx, birthChatRecord("open-2", PostureShared))
	if err != nil {
		t.Fatal(err)
	}
	if got := open.audience(t, ref.ID); got != audienceWorkspace {
		t.Errorf("audience = %q, want workspace", got)
	}
}

// A message whose roster holds a restricted contact never reaches the hook,
// though its sender is unrestricted: the text would leave the workspace.
func TestTheBirthHookNeverSeesAMessageWithARestrictedParticipant(t *testing.T) {
	t.Parallel()
	run := newBirthHookRun(t, true)
	var contact ids.UUID
	if err := run.pool.QueryRow(run.ctx, `
		INSERT INTO contact (full_name, visibility, source, captured_by)
		VALUES ('Bea Demo', 'workspace', 'manual', 'human:test') RETURNING id`).Scan(&contact); err != nil {
		t.Fatal(err)
	}
	if _, err := run.pool.Exec(run.ctx, `INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by) VALUES ($1, 'bea@restricted.example', true, 'test', 'human:test')`, contact); err != nil {
		t.Fatal(err)
	}
	if _, err := run.pool.Exec(run.ctx, `
		INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
		VALUES ($1, 'processing_restriction', 'test', 'human:test', 'subject')`, contact); err != nil {
		t.Fatal(err)
	}
	rec := birthChatRecord("group-1", PostureShared)
	rec.Participants = []connector.MessageParticipant{{Email: "bea@restricted.example", Role: "to"}}
	if _, err := run.sink.Upsert(run.ctx, rec); err != nil {
		t.Fatal(err)
	}
	if n := len(run.views()); n != 0 {
		t.Errorf("the hook saw %d messages with a restricted participant, want none", n)
	}
}

// A hold write that fails after a seat imported the message rolls back alone.
// The savepoint leaves the capture's transaction usable and the import row
// without the burst the failed hold had placed.
func TestAFailedBirthHoldWriteRollsBackAloneAndLeavesTheTransactionUsable(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	owner := ownerConn(t)
	if _, err := owner.Exec(ctx, `
		CREATE FUNCTION refuse_verdict() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'verdict write refused'; END $$;
		CREATE TRIGGER refuse_verdict BEFORE INSERT ON capture_thread_verdict FOR EACH ROW EXECUTE FUNCTION refuse_verdict()`); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		seat, chat := ids.NewV7(), ids.NewV7()
		if _, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
			VALUES ($1, $2, 'Seat', 'active')`, seat, seat.String()+"@seat.example"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source, captured_by, thread_key, channel_provider)
			VALUES ($1, 'message', 's', 'hello', 'inbound', 'telegram', $2, 'telegram:'||$2, 'connector:telegram', 'telegram:scope:room', 'telegram')`,
			chat, "fault-"+chat.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id) VALUES ($1, $2)`, chat, seat); err != nil {
			return err
		}
		if holdBornChatTx(ctx, tx, ids.ActivityID{UUID: chat}) {
			t.Error("a hold whose write fails must report not held")
		}
		var burst *ids.UUID
		if err := tx.QueryRow(ctx, `SELECT burst_id FROM capture_import WHERE activity_id = $1`, chat).Scan(&burst); err != nil {
			return err
		}
		if burst != nil {
			t.Errorf("burst = %v, want the failed hold rolled back", burst)
		}
		_, err := tx.Exec(ctx, `SELECT 1`)
		return err
	}); err != nil {
		t.Fatalf("the enclosing transaction must stay usable: %v", err)
	}
}

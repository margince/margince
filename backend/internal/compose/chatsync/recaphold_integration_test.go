// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatsync

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// holdEveryRecap is a recap hook that holds every note it sees.
func holdEveryRecap(_ context.Context, _ RecapSubject, reply chatsummary.Reply) chatsummary.Reply {
	reply.HeldBy = "vetting-unit"
	return reply
}

// heldEnv files one held recap on the deal and has a member who may release it.
type heldEnv struct {
	*partyEnv
	note     ids.UUID
	admin    ids.UUID
	capturer ids.UUID
}

func setupHeld(t *testing.T) *heldEnv {
	t.Helper()
	e := &heldEnv{partyEnv: setupParties(t), admin: ids.NewV7(), capturer: ids.NewV7()}
	e.puller.Recap = RecapHooks{Note: holdEveryRecap}
	for _, user := range []ids.UUID{e.admin, e.capturer} {
		e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, $2)`, user, user.String()+"@chat.test")
	}
	e.assignRoles(t, map[ids.UUID]string{e.admin: "admin", e.capturer: "management"})
	e.exec(t, `UPDATE role SET permissions = jsonb_set(permissions, ARRAY['objects', 'capture_settings', 'update'], 'false') WHERE key = 'management'`)
	e.say("acme", 1, 60, "What discount can we offer for a two-year deal?")
	e.say("acme", 2, e.minutesAgo(5), "still talking")
	e.pull(t)
	if err := e.pullEnv.owner.QueryRow(context.Background(), `SELECT id FROM activity WHERE source_system = 'dispact'`).Scan(&e.note); err != nil {
		t.Fatalf("the held recap was not filed: %v", err)
	}
	return e
}

// as runs fn as the member, with the rights the roles give them.
func (e *heldEnv) as(t *testing.T, user ids.UUID, fn func(context.Context, pgx.Tx) error) error {
	t.Helper()
	ws := context.Background()
	return database.WithTx(ws, e.pool, func(tx pgx.Tx) error {
		members, err := identity.MemberPrincipalsTx(ws, tx, identity.RbacObjects{}, []ids.UUID{user})
		if err != nil {
			return err
		}
		return fn(principal.WithActor(ws, members[user]), tx)
	})
}

func (e *heldEnv) store() *activities.Store { return e.puller.Activities }

func (e *heldEnv) release(t *testing.T, user ids.UUID) error {
	t.Helper()
	return e.store().ReleaseHeldChatSummary(e.memberIn(t, user), ids.ActivityID{UUID: e.note})
}

// memberIn is a context carrying the member as a signed-in human.
func (e *heldEnv) memberIn(t *testing.T, user ids.UUID) context.Context {
	t.Helper()
	var ctx context.Context
	if err := e.as(t, user, func(c context.Context, _ pgx.Tx) error { ctx = principal.WithCorrelationID(c, ids.NewV7()); return nil }); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestAHeldRecapIsFiledHeldAndNoMemberIsItsReader(t *testing.T) {
	t.Parallel()
	e := setupHeld(t)
	var audience, reason string
	if err := e.pullEnv.owner.QueryRow(context.Background(), `SELECT audience, audience_reason FROM activity WHERE id = $1`, e.note).Scan(&audience, &reason); err != nil {
		t.Fatal(err)
	}
	if audience != "selected" || reason != auth.RecapHeldReason {
		t.Fatalf("audience = %q, reason = %q, want a selected audience with no reader held for the hook", audience, reason)
	}
	var members int
	if err := e.pullEnv.owner.QueryRow(context.Background(), `SELECT count(*) FROM activity_audience_member WHERE activity_id = $1`, e.note).Scan(&members); err != nil || members != 0 {
		t.Fatalf("members = %d, %v; want none", members, err)
	}
}

// Each reader of a recap note answers for the deal's owner, a colleague who
// reads the whole deal and the admin. The author of a chosen recap is the
// system here, so the member who picked the message has no arm of their own.
func TestNoReaderOfARecapNoteSeesAHeldOne(t *testing.T) {
	t.Parallel()
	e := setupHeld(t)
	search := "discount"
	readers := map[string]func(context.Context, pgx.Tx) (int, error){
		"list":   func(ctx context.Context, tx pgx.Tx) (int, error) { return e.chatNotes(ctx, tx, nil) },
		"search": func(ctx context.Context, tx pgx.Tx) (int, error) { return e.chatNotes(ctx, tx, &search) },
		"one activity": func(ctx context.Context, tx pgx.Tx) (int, error) {
			_, err := e.store().GetActivityTx(ctx, tx, ids.ActivityID{UUID: e.note}, storekit.LiveOnly, activities.CustomColumns{})
			return foundOrNot(err)
		},
		"chat source": func(ctx context.Context, _ pgx.Tx) (int, error) {
			_, err := e.store().ChatSource(ctx, ids.ActivityID{UUID: e.note})
			return foundOrNot(err)
		},
		"audit trail": func(ctx context.Context, _ pgx.Tx) (int, error) {
			return e.auditRows(ctx)
		},
	}
	for name, read := range readers {
		for who, user := range map[string]ids.UUID{"the deal owner": e.owner, "an admin": e.admin} {
			var got int
			if err := e.as(t, user, func(ctx context.Context, tx pgx.Tx) (err error) { got, err = read(ctx, tx); return err }); err != nil {
				t.Fatalf("%s as %s: %v", name, who, err)
			}
			if got != 0 {
				t.Errorf("%s: %s reads %d rows of a held recap, want none", name, who, got)
			}
		}
	}
}

func foundOrNot(err error) (int, error) {
	if errors.Is(err, apperrors.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return 1, nil
}

func (e *heldEnv) chatNotes(ctx context.Context, tx pgx.Tx, query *string) (int, error) {
	kind := "note"
	rows, _, err := e.store().ListActivitiesIn(ctx, tx, activities.ListActivitiesInput{Kind: &kind, Query: query})
	found := 0
	for _, row := range rows {
		if row.SourceSystem != nil && *row.SourceSystem == provenance.ChatSummarySource {
			found++
		}
	}
	return found, err
}

// auditRows counts the audit entries that show the caller the recap's title.
func (e *heldEnv) auditRows(ctx context.Context) (int, error) {
	entity, id := "activity", e.note
	page, err := privacy.ListAuditLog(ctx, database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)), privacy.AuditFilter{EntityType: &entity, EntityID: &id})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return 0, nil
	}
	leaked := 0
	for _, entry := range page.Entries {
		if strings.Contains(string(entry.Before)+string(entry.After), "Two-year discount asked") {
			leaked++
		}
	}
	return leaked, err
}

// The next recap and the post back into the channel read notes as the engine
// does. Both look at workspace-audience notes only, so a held note stays out.
func TestAHeldRecapFeedsNeitherTheNextRecapNorTheChannel(t *testing.T) {
	t.Parallel()
	e := setupHeld(t)
	if got := e.previous(t, linkedAt.Add(48*time.Hour)); got != "" {
		t.Errorf("the next recap is sent %q of a held one, want none", got)
	}
	err := database.WithTx(context.Background(), e.pool, func(tx pgx.Tx) error {
		shared, err := sharedRow(context.Background(), tx, `a.id = $1`, `a.id`, e.note)
		if shared.ok {
			t.Errorf("a held recap was posted back as %q", shared.subject)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestOnlyAHumanWhoMayChangeCaptureSettingsReleasesAHeldRecap(t *testing.T) {
	t.Parallel()
	e := setupHeld(t)
	if err := e.release(t, e.capturer); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a member without the right released it: %v", err)
	}
	agent := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:x", UserID: e.admin,
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"capture_settings": {Read: true, Update: true}}},
	})
	if err := e.store().ReleaseHeldChatSummary(agent, ids.ActivityID{UUID: e.note}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent released it: %v", err)
	}
	if held, err := e.store().ListHeldChatSummaries(e.memberIn(t, e.capturer)); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a member without the right listed %d held recaps: %v", len(held), err)
	}
}

func TestReleasingAHeldRecapOpensItToItsRecordsReadersOnceAndIsAudited(t *testing.T) {
	t.Parallel()
	e := setupHeld(t)
	held, err := e.store().ListHeldChatSummaries(e.memberIn(t, e.admin))
	if err != nil || len(held) != 1 || held[0].ID != e.note || held[0].ChannelName == "" {
		t.Fatalf("held list = %+v, %v; want the recap by its channel", held, err)
	}
	if err := e.release(t, e.admin); err != nil {
		t.Fatal(err)
	}
	if err := e.release(t, e.admin); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a second release = %v, want not found", err)
	}
	var seen int
	if err := e.as(t, e.owner, func(ctx context.Context, tx pgx.Tx) (err error) { seen, err = e.chatNotes(ctx, tx, nil); return err }); err != nil || seen != 1 {
		t.Fatalf("after release the deal owner reads %d recaps, %v; want 1", seen, err)
	}
	var audited int
	if err := e.pullEnv.owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action IN ('hold', 'release')`, e.note).Scan(&audited); err != nil || audited != 2 {
		t.Fatalf("hold and release audit rows = %d, %v; want 2", audited, err)
	}
	e.exec(t, `UPDATE chat_link SET history_cursor = NULL WHERE id = $1`, e.link)
	e.pull(t)
	if held, _ := e.store().ListHeldChatSummaries(e.memberIn(t, e.admin)); len(held) != 0 {
		t.Errorf("a replayed pull held the released recap again: %+v", held)
	}
}

// A hold and its release put the audience back as it was, and never widen it.
func TestReleasingAHeldRecapRestoresTheAudienceItHadBeforeTheHold(t *testing.T) {
	t.Parallel()
	e := setupHeld(t)
	ctx := context.Background()
	e.exec(t, `UPDATE activity SET audience = 'participants', audience_reason = NULL WHERE id = $1`, e.note)
	err := database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		engine := principal.WithCorrelationID(principal.WithActor(ctx, chatLinksPrincipal), ids.NewV7())
		_, err := e.store().HoldChatSummaryTx(engine, tx, ids.ActivityID{UUID: e.note}, "vetting-unit")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.release(t, e.admin); err != nil {
		t.Fatal(err)
	}
	var audience string
	var reason *string
	if err := e.pullEnv.owner.QueryRow(ctx, `SELECT audience, audience_reason FROM activity WHERE id = $1`, e.note).Scan(&audience, &reason); err != nil {
		t.Fatal(err)
	}
	if audience != "participants" || reason != nil {
		t.Fatalf("after release audience = %q, reason = %v; want participants with no reason", audience, reason)
	}
}

// Filing a message again replays the note already there, and a member who may
// not read the deal learns nothing of it.
func TestAReplayedFilingShowsAMemberWhoCannotReadTheNoteNothing(t *testing.T) {
	t.Parallel()
	e := setupHeld(t)
	e.exec(t, `UPDATE activity SET audience = 'workspace', audience_reason = NULL WHERE id = $1`, e.note)
	outsider := e.outsider(t)
	note, err := e.filer.FileMessage(e.memberIn(t, outsider), chatlinks.RecordDeal, e.deal, "1", false)
	if err == nil {
		t.Fatalf("a member who cannot read the note was given it: %+v", note)
	}
}

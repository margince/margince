// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A mailbox whose sync fails is its owner's to reconnect. The failure reaches
// the owner's System view with what it costs, and no other seller's view.

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func captureRows(ctx context.Context, t *testing.T, e *integration.Env, scope, view string) []crmcontracts.WorklistItem {
	t.Helper()
	feed := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return integration.LaneDay })
	day, err := feed.WorklistView(ctx, view, scope, "", ids.Nil, 25, "")
	if err != nil {
		t.Fatalf("reading the %s %s view: %v", scope, view, err)
	}
	var rows []crmcontracts.WorklistItem
	for _, row := range day.Queue {
		if row.Source == crmcontracts.WorklistItemSourceCaptureHealth {
			rows = append(rows, row)
		}
	}
	return rows
}

// unreachableMailbox is a gmail connector whose provider never answers.
type unreachableMailbox struct{ plainSyncConnector }

func (unreachableMailbox) Sync(context.Context, connector.Auth, connector.Cursor, connector.Sink) (connector.Cursor, error) {
	return nil, connector.ErrUnreachable
}

// failMailboxSync connects Rep1's mailbox and runs one sync that fails, through
// the capture registry the sync worker uses.
func failMailboxSync(t *testing.T, e *integration.Env) {
	t.Helper()
	registry := capture.NewRegistry(e.DB(), capture.NewSink(e.DB()), backfillAuthority{}, keyvault.NewMemory())
	registry.Register(unreachableMailbox{plainSyncConnector{name: "gmail"}})
	human := context.Background()
	human = principal.WithCorrelationID(human, ids.NewV7())
	human = principal.WithActor(human, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.Rep1.String(), UserID: e.Rep1,
		TeamIDs: []ids.UUID{e.Team1}, SeatType: principal.SeatFull, Scopes: principal.NewScopeSet(principal.ScopeRead),
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{"activity": {Create: true, Read: true}}, RowScope: principal.RowScopeTeam,
		},
	})
	connection, err := registry.Connect(human, "gmail", connector.Auth("refresh"))
	if err != nil {
		t.Fatalf("connecting the mailbox: %v", err)
	}
	if err := registry.SyncOnce(human, connection); !errors.Is(err, connector.ErrUnreachable) {
		t.Fatalf("the failing sync answered %v, want unreachable", err)
	}
}

func TestAFailedMailboxSyncReachesItsOwnersSystemViewAndNoOtherSellers(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	failMailboxSync(t, e)
	owner := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	colleague := e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms)

	rows := captureRows(owner, t, e, "mine", "system")
	if len(rows) != 1 {
		t.Fatalf("the mailbox owner's System view holds %d capture rows, want the failing mailbox", len(rows))
	}
	got, kind := rows[0], ""
	if rows[0].Kind != nil {
		kind = *rows[0].Kind
	}
	if got.Category != crmcontracts.WorklistItemCategorySystem || got.Consequence != "mailbox_blind" || kind != "sync_failing" {
		t.Errorf("the row reads category %q, consequence %q, kind %q; want system, mailbox_blind, sync_failing",
			got.Category, got.Consequence, kind)
	}
	if today := captureRows(owner, t, e, "mine", "today"); len(today) != 0 {
		t.Errorf("the owner's Today view also holds %d capture rows; the System view owns them", len(today))
	}
	for _, scope := range []string{"mine", "team"} {
		if theirs := captureRows(colleague, t, e, scope, "system"); len(theirs) != 0 {
			t.Errorf("a teammate's %s System view holds the owner's mailbox failure", scope)
		}
	}
	if all := captureRows(e.Admin(), t, e, "all", "system"); len(all) != 0 {
		t.Error("an admin's whole-workspace System view holds another seller's mailbox failure")
	}
}

// A seller keeps seeing their own failing mailbox in Home's System issues, with or
// without the right to read job health. Only a reader with the right also sees the
// workspace-wide rows.
func homeSystemFor(ctx context.Context, t *testing.T, e *integration.Env) crmcontracts.HomeDeals {
	t.Helper()
	svc := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return integration.LaneDay })
	out, err := svc.HomeDeals(ctx)
	if err != nil {
		t.Fatalf("reading Home's deals: %v", err)
	}
	return out
}

func TestASellerKeepsTheirOwnMailboxIssueAndOnlyAnEntitledReaderSeesTheWorkspaceRows(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	failMailboxSync(t, e)
	e.WsExec(t, `INSERT INTO ai_task_run (source, occurrence_key, kind, actor_scope, actor_user_id, state, queued_at, started_at, finished_at)
		VALUES ('test', $1, 'site_triage', 'personal', $2, 'failed', now(), now(), now())`, ids.NewV7().String(), e.Rep1)

	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["job_health"] = principal.ObjectGrant{Read: true}
	cases := []struct {
		name  string
		perms principal.Permissions
		kinds []crmcontracts.HomeSystemIssueKind
	}{
		{"without the right", integration.AccountRepPerms, []crmcontracts.HomeSystemIssueKind{crmcontracts.HomeSystemIssueKindCapture}},
		{"with the right", perms, []crmcontracts.HomeSystemIssueKind{crmcontracts.HomeSystemIssueKindCapture, crmcontracts.HomeSystemIssueKindAiWork}},
	}
	for _, c := range cases {
		out := homeSystemFor(e.As(e.Rep1, []ids.UUID{e.Team1}, c.perms), t, e)
		if !out.System.Visible || len(out.System.Issues) != len(c.kinds) || out.Counts.SystemIssues != len(out.System.Issues) {
			t.Errorf("%s: visible=%v, %d issues, count %d, want %d issues and the same count",
				c.name, out.System.Visible, len(out.System.Issues), out.Counts.SystemIssues, len(c.kinds))
			continue
		}
		got := map[crmcontracts.HomeSystemIssueKind]bool{}
		for _, issue := range out.System.Issues {
			got[issue.Kind] = true
		}
		for _, kind := range c.kinds {
			if !got[kind] {
				t.Errorf("%s: no %s issue in %+v", c.name, kind, out.System.Issues)
			}
		}
	}
}

func systemIssueIDs(out crmcontracts.HomeDeals) map[string]crmcontracts.HomeSystemIssue {
	got := map[string]crmcontracts.HomeSystemIssue{}
	for _, issue := range out.System.Issues {
		got[issue.Id] = issue
	}
	return got
}

// A colleague's mailbox and a shared mailbox reach only a reader of job health.
func TestOnlyAJobHealthReaderSeesAColleaguesAndASharedMailboxInHomeSystemIssues(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	failMailboxSync(t, e)
	shared := e.WsScalar(t, `INSERT INTO capture_connection (provider, user_id, status, reader_team_id, mail_posture, account_label)
		VALUES ('gmail', NULL, 'reauth_required', $1, 'shared', 'team@example.test') RETURNING id::text`, e.Team1)
	entitledPerms := integration.AccountRepPerms
	entitledPerms.Objects = maps.Clone(entitledPerms.Objects)
	entitledPerms.Objects["job_health"] = principal.ObjectGrant{Read: true}

	seen := homeSystemFor(e.As(e.Rep2, []ids.UUID{e.Team1}, entitledPerms), t, e)
	if len(seen.System.Issues) != 2 || seen.Counts.SystemIssues != 2 || seen.System.State.State != crmcontracts.HomeSectionStateStateLoaded {
		t.Fatalf("the reader of job health got %d issues, count %d, state %s; want the colleague's and the shared mailbox",
			len(seen.System.Issues), seen.Counts.SystemIssues, seen.System.State.State)
	}
	if _, ok := systemIssueIDs(seen)[shared]; !ok {
		t.Errorf("the shared mailbox %s is not listed: %+v", shared, seen.System.Issues)
	}
	for _, issue := range seen.System.Issues {
		if issue.Kind != crmcontracts.HomeSystemIssueKindCapture || issue.Fix.Screen != crmcontracts.HomeSystemFixScreenSystemHealth {
			t.Errorf("issue %+v, want a capture issue fixed on System health", issue)
		}
	}
	plain := homeSystemFor(e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms), t, e)
	if len(plain.System.Issues) != 0 || plain.Counts.SystemIssues != 0 {
		t.Errorf("a reader without job health saw %+v", plain.System.Issues)
	}
	owner := homeSystemFor(e.As(e.Rep1, []ids.UUID{e.Team1}, entitledPerms), t, e)
	if len(owner.System.Issues) != 2 || owner.Counts.SystemIssues != 2 {
		t.Errorf("the owner with the right got %d issues, want their own mailbox once and the shared one", len(owner.System.Issues))
	}
}

// A colleague's paused booking page reaches only a reader of job health.
func TestOnlyAJobHealthReaderSeesAColleaguesPausedBookingPage(t *testing.T) {
	t.Parallel()
	h := newAliasHosts(t)
	if err := h.store.MarkBookingPageShared(h.ben); err != nil {
		t.Fatal(err)
	}
	seen := homeSystemFor(h.ada, t, h.e)
	if len(seen.System.Issues) != 1 || seen.System.Issues[0].Kind != crmcontracts.HomeSystemIssueKindBooking ||
		seen.System.Issues[0].Fix.Screen != crmcontracts.HomeSystemFixScreenSystemHealth || seen.Counts.SystemIssues != 1 {
		t.Fatalf("the reader of job health got %+v, want Ben's paused page", seen.System.Issues)
	}
	plain := homeSystemFor(h.e.As(h.e.AdminUser, nil, integration.AccountRepPerms), t, h.e)
	if len(plain.System.Issues) != 0 {
		t.Errorf("a reader without job health saw %+v", plain.System.Issues)
	}
}

// A colleague's failed AI run reaches a reader of job health without the
// record it was about. That record may be hidden from the reader.
func TestAColleaguesFailedAIRunReachesAJobHealthReaderWithoutItsSubject(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	run := e.WsScalar(t, `INSERT INTO ai_task_run (source, occurrence_key, kind, actor_scope, actor_user_id, state, queued_at, started_at, finished_at, summary, subject_label)
		VALUES ('test', $1, 'site_triage', 'personal', $2, 'failed', now(), now(), now(), 'Hidden Deal GmbH failed', 'Hidden Deal GmbH') RETURNING id::text`,
		ids.NewV7().String(), e.Rep1)
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["job_health"] = principal.ObjectGrant{Read: true}

	issue, ok := systemIssueIDs(homeSystemFor(e.As(e.Rep2, []ids.UUID{e.Team1}, perms), t, e))[run]
	if !ok {
		t.Fatalf("the colleague's failed run %s is not a System issue", run)
	}
	if issue.Kind != crmcontracts.HomeSystemIssueKindAiWork || issue.Title != nil {
		t.Errorf("issue %+v, want an AI work issue with no title", issue)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// An Outlook mailbox recovers the mail a sync left unread, as a Gmail one does.
// The sync queues a history import over the unread dates alone, read through
// the real Graph connector.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/capture/graph"
	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// stubGraphOAuth mints one access token for every refresh.
type stubGraphOAuth struct{}

func (stubGraphOAuth) Exchange(context.Context, string, string) (oauthflow.TokenGrant, error) {
	return oauthflow.TokenGrant{RefreshToken: "refresh-tok"}, nil
}

func (stubGraphOAuth) AccessToken(context.Context, string) (string, error) {
	return "access-tok", nil
}

func (stubGraphOAuth) Refresh(context.Context, string, []string) (oauthflow.TokenRefresh, error) {
	return oauthflow.TokenRefresh{AccessToken: "access-tok"}, nil
}

// listedGraph is a stubbed Outlook mailbox. It honours Graph's receivedDateTime
// filters on its delta rounds, tallies and listings. A sent note is filed in
// Sent Items and every other one in the Inbox. While down, every delta round
// fails.
type listedGraph struct {
	mu    sync.Mutex
	notes []gmailNote
	down  atomic.Bool
	base  string
}

func (g *listedGraph) deliver(notes ...gmailNote) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.notes = append(g.notes, notes...)
}

func folderOf(n gmailNote) string {
	if n.sent {
		return "sentitems"
	}
	return "inbox"
}

// inFilter answers whether mail received at matches "receivedDateTime ge A"
// with an optional "and receivedDateTime lt B".
func inFilter(filter string, at time.Time) bool {
	fields := strings.Fields(filter)
	for i := 0; i+2 < len(fields); i++ {
		bound, err := time.Parse(time.RFC3339Nano, fields[i+2])
		if fields[i] != "receivedDateTime" || err != nil {
			continue
		}
		if fields[i+1] == "ge" && at.Before(bound) || fields[i+1] == "lt" && !at.Before(bound) {
			return false
		}
	}
	return true
}

// matching answers the notes filed in folder ("" for any) under filter.
func (g *listedGraph) matching(folder, filter string) []gmailNote {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(g.notes), func(n gmailNote) bool {
		return folder != "" && folderOf(n) != folder || !inFilter(filter, n.at)
	})
}

func (g *listedGraph) byID(id string) (gmailNote, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	i := slices.IndexFunc(g.notes, func(n gmailNote) bool { return n.id == id })
	if i < 0 {
		return gmailNote{}, false
	}
	return g.notes[i], true
}

func graphEntries(notes []gmailNote) []map[string]any {
	out := make([]map[string]any, 0, len(notes))
	for _, n := range notes {
		out = append(out, map[string]any{
			"id": n.id, "parentFolderId": folderOf(n) + "-id", "receivedDateTime": n.at.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func (g *listedGraph) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/me")
	filter := r.URL.Query().Get("$filter")
	switch {
	case path == "":
		integration.WriteJSON(w, map[string]any{"mail": recoveryOwner})
	case strings.HasSuffix(path, "/$value"):
		parts := strings.Split(path, "/")
		note, ok := g.byID(parts[len(parts)-2])
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(strings.Join(note.headers(), "\r\n") + "\r\n\r\nHello."))
	case strings.HasSuffix(path, "/messages/delta"):
		g.delta(w, r, strings.Split(path, "/")[2], filter)
	case strings.HasPrefix(path, "/mailFolders/") && strings.HasSuffix(path, "/messages"):
		integration.WriteJSON(w, map[string]any{"@odata.count": len(g.matching(strings.Split(path, "/")[2], filter)), "value": []any{}})
	case strings.HasPrefix(path, "/mailFolders/"):
		folder := strings.TrimPrefix(path, "/mailFolders/")
		if folder != "inbox" && folder != "sentitems" && folder != "recoverableitemsdeletions" {
			http.NotFound(w, r)
			return
		}
		integration.WriteJSON(w, map[string]any{"id": folder + "-id"})
	case path == "/messages":
		integration.WriteJSON(w, map[string]any{"value": graphEntries(g.matching("", filter))})
	default:
		http.NotFound(w, r)
	}
}

// delta answers a folder's round: the filtered window on its first page, and
// nothing new after it.
func (g *listedGraph) delta(w http.ResponseWriter, r *http.Request, folder, filter string) {
	if g.down.Load() {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	link := g.base + r.URL.Path + "?$deltatoken=" + folder
	if r.URL.Query().Get("$deltatoken") != "" || folder == "recoverableitemsdeletions" {
		integration.WriteJSON(w, map[string]any{"value": []any{}, "@odata.deltaLink": link})
		return
	}
	integration.WriteJSON(w, map[string]any{"value": graphEntries(g.matching(folder, filter)), "@odata.deltaLink": link})
}

// newGraphRecoveryEnv connects an Outlook mailbox through the production
// capture registry and the real Graph connector, over the stub.
func newGraphRecoveryEnv(t *testing.T, connected time.Time) (recoveryEnv, *listedGraph) {
	t.Helper()
	e := testworkspace.SetupTwoTeams(t)
	seedCaptureRole(t, e)
	mailbox := &listedGraph{}
	srv := httptest.NewServer(http.HandlerFunc(mailbox.serve))
	t.Cleanup(srv.Close)
	mailbox.base = srv.URL
	now := connected
	clock := func() time.Time { return now }
	registry := compose.NewCaptureRegistry(e.Pool, newTestKeyvault(t, e), compose.CaptureConfig{Now: clock}).SetClock(clock)
	outlook := graph.New(stubGraphOAuth{}, graph.NewAPI(srv.Client(), srv.URL)).WithClock(clock)
	registry.Register(outlook)
	auth, err := graphconn.Seal("graph", graphconn.AuthState{
		RefreshToken: "refresh-tok", Owner: recoveryOwner, Scopes: graphconn.ScopeStrings(outlook.Descriptor().Scopes),
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := humanWithScopes(e, e.Rep1, []principal.Scope{principal.ScopeRead})
	connection, err := registry.Connect(owner, "graph", auth)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	return recoveryEnv{e: e, registry: registry, connection: connection, owner: owner, now: &now}, mailbox
}

// The first sync of an Outlook mailbox fails. The next one comes after its held
// starting point stopped binding, so it reads only the last week. The span
// between is recorded unread, and that sync queues a recovery over it.
// The recovery files the follow-up sent in the span and settles the reminder.
// It reads neither the mail before the span nor the week the sync read.
func TestAnOutlookSyncRecoversTheSpanItLeftUnread(t *testing.T) {
	t.Parallel()
	connected := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	r, mailbox := newGraphRecoveryEnv(t, connected)
	mailbox.down.Store(true)
	if err := r.registry.SyncOnce(r.owner, r.connection); err == nil {
		t.Fatal("the first sync read a mailbox that was down")
	}

	const buyer = "buyer@acme.example"
	contact, meeting := r.customerMet(t, buyer, connected.AddDate(0, 0, 90))
	followUp := gmailNote{
		id: "follow-up", from: "Rep <" + recoveryOwner + ">", to: "Buyer <" + buyer + ">",
		subject: "Good to meet you", at: connected.AddDate(0, 0, 91), sent: true,
	}
	beforeTheSpan := gmailNote{
		id: "before-the-span", from: "Rep <" + recoveryOwner + ">", to: "Buyer <" + buyer + ">",
		subject: "Ahead of the conference", at: connected.AddDate(0, 0, -20), sent: true,
	}
	resumed := connected.AddDate(0, 0, 100)
	lastWeek := gmailNote{
		id: "last-week", from: "Supplier <ops@supplier.example>", to: recoveryOwner,
		subject: "Order 1", at: resumed.AddDate(0, 0, -2),
	}
	mailbox.deliver(beforeTheSpan, followUp, lastWeek)
	mailbox.down.Store(false)
	*r.now = resumed
	r.sync(t)

	if r.activityOf(t, lastWeek).IsZero() || !r.activityOf(t, followUp).IsZero() {
		t.Fatal("the sync did not read only the last week; the case under test is one where it does")
	}
	spanStart, spanEnd := connected.AddDate(0, 0, -7), resumed.AddDate(0, 0, -7)
	queued := r.recoveries(t)
	if len(queued) != 1 || !queued[0].from.Equal(spanStart) || !queued[0].to.Equal(spanEnd) {
		t.Fatalf("the recoveries are %+v, want one over the unread span %s..%s", queued, spanStart, spanEnd)
	}
	if !r.owesFollowUp(t, meeting, resumed) {
		t.Fatal("before the recovery, Home did not ask for the follow-up the mailbox has not shown it")
	}
	before := r.captureState(t)

	r.page(t, queued[0].id)

	recovered := r.activityOf(t, followUp)
	if recovered.IsZero() {
		t.Fatal("the recovery did not file the follow-up the sync left unread")
	}
	if !r.activityOf(t, beforeTheSpan).IsZero() {
		t.Error("the recovery read mail from before the span")
	}
	if got := r.count(t, `SELECT scanned FROM capture_backfill WHERE id = $1`, queued[0].id); got != 1 {
		t.Errorf("the recovery scanned %d messages, want the one inside the span", got)
	}
	if got := r.count(t, `SELECT count(*) FROM activity_link WHERE activity_id = $1 AND contact_id = $2`, recovered, contact); got != 1 {
		t.Errorf("the follow-up is linked to its contact %d times, want once", got)
	}
	if r.owesFollowUp(t, meeting, resumed) {
		t.Error("Home still asks for a follow-up the recovery filed")
	}
	after := r.captureState(t)
	for id, shape := range before {
		if after[id] != shape {
			t.Errorf("the recovery changed mail the sync had already captured: %s became %s", shape, after[id])
		}
	}
	if row := r.connectionRow(t); row.UnreadFrom != nil || row.Recovering {
		t.Errorf("after the recovery the connection reads unread from %v, recovering %v; want neither", row.UnreadFrom, row.Recovering)
	}
}

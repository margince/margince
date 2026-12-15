// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package teams

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

func TestBotThreadRequiresCompleteStableReadsAndExplicitDeletion(t *testing.T) {
	changed, missing, deleted := false, false, false
	reads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer graph-fixture" {
			t.Error("Graph read borrowed another credential")
		}
		var response any
		switch r.URL.Path {
		case "/teams/TEAM":
			response = map[string]any{"id": "TEAM", "displayName": "Sales"}
		case "/teams/TEAM/installedApps":
			response = map[string]any{"value": []any{map[string]any{"teamsAppDefinition": map[string]any{"bot": map[string]string{"id": "APP"}}}}}
		case "/teams/TEAM/channels/CHANNEL":
			response = map[string]any{"id": "CHANNEL", "membershipType": "standard"}
		case "/teams/TEAM/members":
			response = map[string]any{"value": []any{map[string]string{"userId": "U1", "tenantId": "TENANT", "displayName": "Rita Rep", "email": "rita@example.test"}}}
		case "/teams/TEAM/channels/CHANNEL/messages/ROOT":
			if missing {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			reads++
			text := "The pilot requires Legal approval."
			if changed && reads%2 == 0 {
				text = "Legal approved the pilot."
			}
			parent := map[string]any{"id": "ROOT", "from": map[string]any{"user": map[string]string{"id": "U1"}}, "createdDateTime": "2026-11-01T09:00:00Z", "body": map[string]string{"contentType": "text", "content": text}}
			if deleted {
				parent["deletedDateTime"] = "2026-11-02T09:00:00Z"
			}
			response = parent
		case "/teams/TEAM/channels/CHANNEL/messages/ROOT/replies":
			if r.URL.Query().Get("$skiptoken") == "tail" {
				response = map[string]any{"value": []any{map[string]any{"id": "REPLY", "from": map[string]any{"user": map[string]string{"id": "U1"}}, "replyToId": "ROOT", "createdDateTime": "2026-11-01T10:00:00Z", "body": map[string]string{"contentType": "html", "content": "<p>Legal has <b>not</b> approved.</p>"}}}}
			} else {
				response = map[string]any{"value": []any{}, "@odata.nextLink": "https://graph.microsoft.com/v1.0/teams/TEAM/channels/CHANNEL/messages/ROOT/replies?$skiptoken=tail"}
			}
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	bot := NewBot(server.Client(), "graph-fixture", "connector-fixture", chatwire.BotCredential{Workspace: "TENANT", Member: "TEAM"})
	bot.graph.http.Base, bot.app = server.URL, "APP"
	ctx := context.Background()
	page, err := bot.Thread(ctx, "TEAM/CHANNEL", "ROOT", "")
	if err != nil || len(page.Messages) != 2 || page.Revision == "" || page.Next != "" {
		t.Fatalf("incomplete thread accepted: %+v %v", page, err)
	}
	for _, message := range page.Messages {
		if message.UserEmail != "rita@example.test" || message.UserName != "Rita Rep" {
			t.Fatalf("thread lost scoped author identity: %#v", message)
		}
	}
	if !strings.Contains(page.Messages[0].Text+page.Messages[1].Text, "not approved") {
		t.Fatal("lost the condition from the later replies page")
	}
	changed = true
	if _, err := bot.Thread(ctx, "TEAM/CHANNEL", "ROOT", ""); !errors.Is(err, chatwire.ErrUnreachable) {
		t.Fatalf("combined different thread versions: %v", err)
	}
	changed, missing = false, true
	if page, err := bot.Thread(ctx, "TEAM/CHANNEL", "ROOT", ""); err == nil || page.Deleted {
		t.Fatalf("missing source treated as deletion: %+v %v", page, err)
	}
	missing, deleted = false, true
	page, err = bot.Thread(ctx, "TEAM/CHANNEL", "ROOT", "")
	if err != nil || !page.Deleted {
		t.Fatalf("explicit tombstone missing: %+v %v", page, err)
	}
	for _, item := range page.Messages {
		if item.TS == "ROOT" && item.Text != "" {
			t.Fatal("deleted content left the provider boundary")
		}
	}
}

func TestGraphReplyCursorCannotReadAnotherSource(t *testing.T) {
	base := "/teams/TEAM/channels/CHANNEL/messages/ROOT/replies"
	for _, next := range []string{
		"https://other.test/v1.0" + base + "?$skiptoken=secret",
		"https://graph.microsoft.com/v1.0/teams/OTHER/channels/CHANNEL/messages/ROOT/replies?$skiptoken=secret",
		"https://graph.microsoft.com/v1.0/teams/TEAM/channels/CHANNEL/messages/OTHER/replies?$skiptoken=secret",
	} {
		if _, err := graphPagePath(base, next); err == nil {
			t.Fatalf("accepted foreign cursor %q", next)
		}
	}
}

func TestInstalledBotIdentityAcrossPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch {
		case r.URL.Path == "/teams/TEAM":
			body = `{"id":"TEAM"}`
		case r.URL.Path != "/teams/TEAM/installedApps":
			http.NotFound(w, r)
			return
		case r.URL.Query().Get("$skiptoken") == "next":
			body = `{"value":[{"teamsAppDefinition":{"bot":{"id":"BOT"}}}]}`
		default:
			if r.URL.Query().Get("$expand") != "teamsAppDefinition($expand=bot)" {
				t.Error("missing installed bot expansion")
			}
			body = `{"value":[{"teamsAppDefinition":{"azureADAppId":"SSO"}}],"@odata.nextLink":"https://graph.microsoft.com/v1.0/teams/TEAM/installedApps?$skiptoken=next"}`
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	for _, app := range []string{"", "SSO", "BOT"} {
		bot := NewBot(server.Client(), "graph", "", chatwire.BotCredential{Member: "TEAM"})
		bot.graph.http.Base, bot.app = server.URL, app
		_, err := bot.Me(context.Background())
		if app == "BOT" && err != nil || app != "BOT" && !errors.Is(err, chatwire.ErrNotMember) {
			t.Errorf("bot identity %q: %v", app, err)
		}
	}
}

func TestBotRootsCarryTheSubjectAndPreviewWithoutMovingTheRevision(t *testing.T) {
	root := func(subject string) map[string]any {
		row := map[string]any{
			"id": "ROOT", "createdDateTime": "2026-11-01T09:00:00Z", "lastModifiedDateTime": "2026-11-01T09:00:00Z",
			"body":    map[string]string{"contentType": "html", "content": "<p>Pilot <b>kickoff</b></p>"},
			"replies": []any{map[string]any{"id": "REPLY", "replyToId": "ROOT", "createdDateTime": "2026-11-01T10:00:00Z"}},
		}
		if subject != "" {
			row["subject"] = subject
		}
		return row
	}
	var subject string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var response any
		switch r.URL.Path {
		case "/teams/TEAM":
			response = map[string]any{"id": "TEAM", "displayName": "Sales"}
		case "/teams/TEAM/installedApps":
			response = map[string]any{"value": []any{map[string]any{"teamsAppDefinition": map[string]any{"bot": map[string]string{"id": "APP"}}}}}
		case "/teams/TEAM/channels/CHANNEL":
			response = map[string]any{"id": "CHANNEL", "membershipType": "standard"}
		case "/teams/TEAM/channels/CHANNEL/messages":
			response = map[string]any{"value": []any{root(subject)}}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	bot := NewBot(server.Client(), "graph-fixture", "connector-fixture", chatwire.BotCredential{Workspace: "TENANT", Member: "TEAM"})
	bot.graph.http.Base, bot.app = server.URL, "APP"
	read := func(typed string) chatwire.RootRef {
		t.Helper()
		subject = typed
		page, err := bot.Roots(context.Background(), "TEAM/CHANNEL", time.Time{}, "")
		if err != nil || len(page.Roots) != 1 {
			t.Fatalf("Roots = %+v, %v", page, err)
		}
		return page.Roots[0]
	}
	plain, titled := read(""), read("Pilot plan")
	if plain.Subject != "" || titled.Subject != "Pilot plan" {
		t.Errorf("subjects = %q and %q, want empty and the typed one", plain.Subject, titled.Subject)
	}
	if titled.Text != "Pilot kickoff" || titled.Replies != 1 || titled.MoreReplies {
		t.Errorf("root = %+v, want the plain text and one complete reply", titled)
	}
	if plain.Revision != titled.Revision {
		t.Error("a subject moved the revision, which would re-digest every thread that has one")
	}
}

func TestCountRepliesPagesThroughAndStopsWhenToldTo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := map[string]any{"value": []any{map[string]any{"id": "A", "createdDateTime": "2026-11-01T10:00:00Z"}}}
		if r.URL.Query().Get("$skiptoken") == "" {
			page["@odata.nextLink"] = "https://graph.microsoft.com/v1.0/teams/TEAM/channels/CHANNEL/messages/ROOT/replies?$skiptoken=2"
		} else {
			page["value"] = []any{map[string]any{"id": "B", "createdDateTime": "2026-11-02T10:00:00Z"}}
		}
		if err := json.NewEncoder(w).Encode(page); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	bot := NewBot(server.Client(), "graph-fixture", "connector-fixture", chatwire.BotCredential{Workspace: "TENANT", Member: "TEAM"})
	bot.graph.http.Base = server.URL
	got, err := bot.CountReplies(context.Background(), "TEAM/CHANNEL", "ROOT", func() bool { return true })
	if err != nil || !got.Complete || got.Replies != 2 || got.UpdatedAt.Day() != 2 {
		t.Fatalf("tally = %+v, %v; want two replies, complete, latest on day 2", got, err)
	}
	calls := 0
	got, err = bot.CountReplies(context.Background(), "TEAM/CHANNEL", "ROOT", func() bool { calls++; return calls == 1 })
	if err != nil || got.Complete || got.Replies != 1 {
		t.Fatalf("stopped tally = %+v, %v; want one reply, not complete", got, err)
	}
}

func TestCountRepliesRefusesBadInputAndBrokenPages(t *testing.T) {
	var mode string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch mode {
		case "fail":
			w.WriteHeader(http.StatusInternalServerError)
		case "foreign":
			if _, err := w.Write([]byte(`{"value":[],"@odata.nextLink":"https://other.test/v1.0/x?$skiptoken=1"}`)); err != nil {
				t.Error(err)
			}
		default:
			if _, err := w.Write([]byte(`{"value":[]}`)); err != nil {
				t.Error(err)
			}
		}
	}))
	defer server.Close()
	bot := NewBot(server.Client(), "graph-fixture", "connector-fixture", chatwire.BotCredential{Workspace: "TENANT", Member: "TEAM"})
	bot.graph.http.Base = server.URL
	yes := func() bool { return true }
	ctx := context.Background()
	if _, err := bot.CountReplies(ctx, "TEAM/CHANNEL", "", yes); !errors.Is(err, messaging.ErrInvalid) {
		t.Errorf("empty root: %v, want ErrInvalid", err)
	}
	if got, err := bot.CountReplies(ctx, "TEAM/CHANNEL", "ROOT", yes); err != nil || !got.Complete || got.Replies != 0 {
		t.Errorf("empty page: %+v, %v, want complete and zero", got, err)
	}
	mode = "fail"
	if _, err := bot.CountReplies(ctx, "TEAM/CHANNEL", "ROOT", yes); err == nil {
		t.Error("a failing page read succeeded")
	}
	mode = "foreign"
	if _, err := bot.CountReplies(ctx, "TEAM/CHANNEL", "ROOT", yes); err == nil {
		t.Error("a foreign continuation was followed")
	}
}

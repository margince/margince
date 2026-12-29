// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var started = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

// The lane's own fixture, so a broken one fails here and not in a paid run.
func laneFixture(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join("..", "..", "..", "e2e", "llm", "fakechat.json")
	if err := gatekit.DeclareInputs(os.Getenv, path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTheLaneFixtureServesANativeDispactTheAdminCanUse(t *testing.T) {
	chat, err := load(laneFixture(t), started)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	ctx := context.Background()
	bot := dispact.New(server.Client(), server.URL, "gwapp_e2e")
	me, err := bot.Me(ctx)
	if err != nil || !dispact.CanonicalAvailable(me) || me.TeamID != "e2e-team" {
		t.Fatalf("the bot: %+v %v", me, err)
	}
	canonical := dispact.NewCanonical(bot)
	for slug, private := range map[string]bool{"reply-renewal": true, "koerber-rollout": true, "vorort-ausbau": true, "lobby": false} {
		channel, err := canonical.Channel(ctx, slug)
		if err != nil || channel.IsPrivate != private || !channel.BotIsMember {
			t.Errorf("%s: %+v %v", slug, channel, err)
		}
	}
	located, err := canonical.LocateMessage(ctx, dispacttest.ChannelID("reply-renewal"), dispacttest.TS(2))
	if err != nil || located.Root != dispacttest.MessageID("reply-renewal", 1) {
		t.Fatalf("the reply in reply-renewal: %+v %v", located, err)
	}
	thread, err := canonical.Thread(ctx, dispacttest.ChannelID("reply-renewal"), located.Root, "")
	if err != nil || len(thread.Messages) != 2 {
		t.Fatalf("the renewal thread: %+v %v", thread, err)
	}
	for _, message := range thread.Messages {
		if !message.PostedAt.After(started.Add(undatedAfter)) {
			t.Errorf("message %d is posted at %s, so a link the lane makes would not read it", message.Seq, message.PostedAt)
		}
	}
	admin := dispact.NewParticipant(server.Client(), server.URL, "pat_e2e_admin", "e2e-team", "")
	if identity, err := admin.Identity(ctx); err != nil || identity.Member.Email != "admin@demo.test" {
		t.Fatalf("the admin's own account: %+v %v", identity, err)
	}
}

func TestAFixtureRefusesTheAddressesItNames(t *testing.T) {
	chat, err := load([]byte(`{"team":"t","members":[{"id":"U-1","email":"a@x","token":"pat"}],`+
		`"channels":[{"slug":"room","kind":"private"}],"refused":{"b@x":"not_in_audience"}}`), started)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	result, err := dispact.New(server.Client(), server.URL, "gwapp_e2e").AddMembers(context.Background(), "room", []string{"a@x", "b@x"})
	if err != nil || !slices.Equal(result.Added, []string{"a@x"}) || !slices.Equal(result.NotInAudience, []string{"b@x"}) {
		t.Fatalf("members = %+v, %v; want a added and b outside the audience", result, err)
	}
}

func TestAFixtureWithAnUnknownChannelKindIsRefused(t *testing.T) {
	bad := []byte(`{"team":"t","members":[{"id":"U","token":"pat_u"}],"channels":[{"slug":"x","kind":"secret"}]}`)
	if _, err := load(bad, started); err == nil {
		t.Fatal("a channel kind the fake does not know was accepted")
	}
	if _, err := load([]byte(`{"team":""}`), started); err == nil {
		t.Fatal("a fixture with no team was accepted")
	}
	if _, err := load([]byte(`not json`), started); err == nil {
		t.Fatal("a fixture that does not decode was accepted")
	}
}

func TestRunServesTheFixtureAndWritesItsAddress(t *testing.T) {
	dir := t.TempDir()
	fixturePath, ready := filepath.Join(dir, "chat.json"), filepath.Join(dir, "url")
	if err := os.WriteFile(fixturePath, laneFixture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), "127.0.0.1:0", filepath.Join(dir, "missing.json"), ready); err == nil {
		t.Fatal("a missing fixture started a server")
	}
	if err := run(context.Background(), "256.0.0.1:0", fixturePath, ready); err == nil {
		t.Fatal("an address that cannot be listened on started a server")
	}
	if err := run(context.Background(), "0.0.0.0:0", fixturePath, ready); err == nil {
		t.Fatal("an address beyond loopback started a server")
	}
	srv, listener, err := listen(t.Context(), "127.0.0.1:0", fixturePath, ready)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ready)
	if err != nil || strings.TrimSpace(string(raw)) != "http://"+listener.Addr().String() {
		t.Fatalf("the ready file holds %q (%v), want the listening address", raw, err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, srv, listener) }()
	me, err := dispact.New(http.DefaultClient, strings.TrimSpace(string(raw)), "gwapp_e2e").Me(context.Background())
	if err != nil || me.TeamID != "e2e-team" {
		t.Fatalf("the served bot: %+v %v", me, err)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatalf("a stopped server answered %v", err)
	}
}

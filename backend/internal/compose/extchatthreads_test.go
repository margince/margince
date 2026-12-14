// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// fakeThreads is the chat's boundary: a channel of roots served in pages of
// three, newest first, the way the provider pages them.
type fakeThreads struct {
	chatlinks.Chat
	channel string
	roots   []chatwire.RootRef
}

const fakePageSize = 3

func (f fakeThreads) Roots(_ context.Context, channel string, since time.Time, cursor string) (chatwire.RootPage, error) {
	if channel != f.channel {
		return chatwire.RootPage{}, chatwire.ErrNotMember
	}
	start, _ := strconv.Atoi(cursor)
	end := min(start+fakePageSize, len(f.roots))
	page := chatwire.RootPage{Roots: []chatwire.RootRef{}}
	for _, root := range f.roots[start:end] {
		if !since.IsZero() && !root.MoreReplies && root.UpdatedAt.Before(since) {
			return page, nil
		}
		page.Roots = append(page.Roots, root)
	}
	if end < len(f.roots) {
		page.Next = strconv.Itoa(end)
	}
	return page, nil
}

// Thread is never read: the door lists from the root page alone.
func (f fakeThreads) Thread(context.Context, string, string, string) (chatwire.ThreadPage, error) {
	return chatwire.ThreadPage{}, errors.New("the door read a whole thread")
}

func (f fakeThreads) Audience(context.Context, string) (messaging.Conversation, error) {
	return messaging.Conversation{}, nil
}

func chatThreadCore(chat fakeThreads) extensionCore {
	return extensionCore{
		unit:      "chat-unit",
		authority: func(ctx context.Context) (context.Context, error) { return humanReader(ctx), nil },
		audit:     &readAudit{},
		deps: extensionRuntimeBinding{chats: func(context.Context, string) (chatlinks.Session, error) {
			return chatlinks.Session{Provider: "teams", Chat: chat}, nil
		}},
	}
}

func humanReader(ctx context.Context) context.Context {
	return principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, ID: "human:x", Permissions: principal.Permissions{
		Objects: map[string]principal.ObjectGrant{"activity": {Read: true}}, RowScope: principal.RowScopeAll,
	}})
}

func sevenRoots(base time.Time) fakeThreads {
	f := fakeThreads{channel: "TEAM/CHANNEL"}
	for i := range 7 {
		f.roots = append(f.roots, chatwire.RootRef{ID: "R" + strconv.Itoa(i), UpdatedAt: base.Add(-time.Duration(i) * time.Hour), Replies: i})
	}
	return f
}

func TestChatThreadsPageThroughAChannelWithoutLosingOrRepeatingOne(t *testing.T) {
	core := chatThreadCore(sevenRoots(time.Now()))
	var seen []string
	cursor := ""
	for range 10 {
		q := extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/CHANNEL"}
		q.Limit, q.Cursor = 2, cursor
		page, err := core.ChatThreads().List(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		for _, thread := range page.Items {
			seen = append(seen, thread.RootID)
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	if got := strings.Join(seen, ","); got != "R0,R1,R2,R3,R4,R5,R6" {
		t.Fatalf("paged roots = %s, want all seven once, in order", got)
	}
}

func TestChatThreadsLeaveOutDeletedRootsAndThoseBeforeSince(t *testing.T) {
	base := time.Now()
	chat := sevenRoots(base)
	chat.roots[1].Deleted = true
	core := chatThreadCore(chat)
	page, err := core.ChatThreads().List(context.Background(), extension.ChatThreadQuery{
		Provider: "teams", Channel: "TEAM/CHANNEL", Since: base.Add(-150 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, thread := range page.Items {
		got = append(got, thread.RootID)
	}
	if strings.Join(got, ",") != "R0,R2" {
		t.Fatalf("roots = %v, want R0 and R2: R1 is deleted and R3 onward is older than since", got)
	}
}

func TestChatThreadsFlagAThreadWhosePageCarriedOnlySomeReplies(t *testing.T) {
	base := time.Now()
	chat := sevenRoots(base)
	chat.roots = chat.roots[:2]
	chat.roots[0].MoreReplies = true
	chat.roots[0].UpdatedAt = base.Add(-10 * time.Hour)
	page, err := chatThreadCore(chat).ChatThreads().List(context.Background(), extension.ChatThreadQuery{
		Provider: "teams", Channel: "TEAM/CHANNEL", Since: base.Add(-time.Hour),
	})
	if err != nil || len(page.Items) != 1 || !page.Items[0].MoreReplies || page.Items[0].RootID != "R0" {
		t.Fatalf("page = %+v, %v; want only R0, flagged, since it cannot be proved older than since", page, err)
	}
}

func TestChatThreadTextIsCutToTheFixedLength(t *testing.T) {
	chat := sevenRoots(time.Now())
	chat.roots = chat.roots[:1]
	chat.roots[0].Text = strings.Repeat("é", extension.ChatThreadTextCharacters+40)
	chat.roots[0].Subject = "Pilot"
	page, err := chatThreadCore(chat).ChatThreads().List(context.Background(), extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/CHANNEL"})
	if err != nil || len([]rune(page.Items[0].Text)) != extension.ChatThreadTextCharacters || page.Items[0].Subject != "Pilot" {
		t.Fatalf("page = %+v, %v; want a cut text and the subject", page, err)
	}
}

func TestChatThreadsRefuseWhatTheyShould(t *testing.T) {
	list := func(core extensionCore, q extension.ChatThreadQuery) error {
		_, err := core.ChatThreads().List(context.Background(), q)
		return err
	}
	good := extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/CHANNEL"}
	core := chatThreadCore(sevenRoots(time.Now()))

	tick := core
	tick.unattended = true
	if err := list(tick, good); !errors.Is(err, extension.ErrForbidden) {
		t.Errorf("a job tick: %v, want ErrForbidden", err)
	}
	if err := list(core, extension.ChatThreadQuery{Provider: "slack", Channel: "C"}); !errors.Is(err, extension.ErrInvalid) {
		t.Errorf("another provider: %v, want ErrInvalid", err)
	}
	if err := list(core, extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/OTHER"}); !errors.Is(err, extension.ErrNotFound) {
		t.Errorf("a channel the bot is not in: %v, want ErrNotFound", err)
	}
	bad := good
	bad.Cursor = "not-a-cursor!"
	if err := list(core, bad); !errors.Is(err, extension.ErrInvalid) {
		t.Errorf("a foreign cursor: %v, want ErrInvalid", err)
	}
	unbound := core
	unbound.deps.chats = func(context.Context, string) (chatlinks.Session, error) {
		return chatlinks.Session{}, chatlinks.ErrBotNotConnected
	}
	if err := list(unbound, good); !errors.Is(err, extension.ErrNotFound) {
		t.Errorf("no bot connected: %v, want ErrNotFound", err)
	}
	for range extensionReadsPerMinute {
		extensionReads.Allow(core.unit)
	}
	if err := list(core, good); !errors.Is(err, extension.ErrRateLimited) {
		t.Errorf("past the allowance: %v, want ErrRateLimited", err)
	}
}

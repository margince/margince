// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extchatthreads

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/pkg/extension"
)

// fakeThreads is the chat's boundary: a channel of roots served in pages of
// three, newest first, the way the provider pages them.
type fakeThreads struct {
	chatlinks.Chat
	channel string
	roots   []chatwire.RootRef
	reads   *int
}

const fakePageSize = 3

func (f fakeThreads) Roots(_ context.Context, channel string, since time.Time, cursor string) (chatwire.RootPage, error) {
	if channel != f.channel {
		return chatwire.RootPage{}, chatwire.ErrNotMember
	}
	*f.reads++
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

func sevenRoots(base time.Time) fakeThreads {
	f := fakeThreads{channel: "TEAM/CHANNEL", reads: new(int)}
	for i := range 7 {
		f.roots = append(f.roots, chatwire.RootRef{ID: "R" + strconv.Itoa(i), UpdatedAt: base.Add(-time.Duration(i) * time.Hour), Replies: i})
	}
	return f
}

func readsOf(chat fakeThreads, allowed int) Reads {
	spent := 0
	return Reads{
		Open: func(context.Context, string) (chatlinks.Session, error) {
			return chatlinks.Session{Provider: "teams", Chat: chat}, nil
		},
		Spend: func() bool { spent++; return spent <= allowed },
	}
}

func ids(page extension.Page[extension.ChatThread]) string {
	var got []string
	for _, thread := range page.Items {
		got = append(got, thread.RootID)
	}
	return strings.Join(got, ",")
}

var teams = extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/CHANNEL"}

func TestPagingThroughAChannelLosesAndRepeatsNone(t *testing.T) {
	reads := readsOf(sevenRoots(clocktest.Now(t)), 100)
	var seen []string
	q := teams
	for range 10 {
		page, err := list(context.Background(), reads, q, 2)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, ids(page))
		if q.Cursor = page.NextCursor; q.Cursor == "" {
			break
		}
	}
	if got := strings.Join(seen, ","); got != "R0,R1,R2,R3,R4,R5,R6" {
		t.Fatalf("paged roots = %s, want all seven once, in order", got)
	}
}

func TestDeletedRootsAndThoseBeforeSinceAreLeftOut(t *testing.T) {
	base := clocktest.Now(t)
	chat := sevenRoots(base)
	chat.roots[1].Deleted = true
	q := teams
	q.Since = base.Add(-150 * time.Minute)
	page, err := list(context.Background(), readsOf(chat, 100), q, 50)
	if err != nil || ids(page) != "R0,R2" {
		t.Fatalf("roots = %q, %v, want R0 and R2: R1 is deleted and R3 onward is older than since", ids(page), err)
	}
}

func TestAThreadWhosePageCarriedOnlySomeRepliesIsFlaggedAndKept(t *testing.T) {
	base := clocktest.Now(t)
	chat := sevenRoots(base)
	chat.roots = chat.roots[:2]
	chat.roots[0].MoreReplies = true
	chat.roots[0].UpdatedAt = base.Add(-10 * time.Hour)
	q := teams
	q.Since = base.Add(-time.Hour)
	page, err := list(context.Background(), readsOf(chat, 100), q, 50)
	if err != nil || ids(page) != "R0" || !page.Items[0].MoreReplies {
		t.Fatalf("page = %+v, %v; want only R0, flagged, since it cannot be proved older than since", page, err)
	}
}

func TestTextIsCutToTheFixedLengthAndCarriesTheSubject(t *testing.T) {
	chat := sevenRoots(clocktest.Now(t))
	chat.roots = chat.roots[:1]
	chat.roots[0].Text = strings.Repeat("é", extension.ChatThreadTextCharacters+40)
	chat.roots[0].Subject = "Pilot"
	page, err := list(context.Background(), readsOf(chat, 100), teams, 50)
	if err != nil || len([]rune(page.Items[0].Text)) != extension.ChatThreadTextCharacters || page.Items[0].Subject != "Pilot" {
		t.Fatalf("page = %+v, %v; want a cut text and the subject", page, err)
	}
}

func TestEveryProviderPageSpendsTheAllowanceAndTheCallReadsBoundedPages(t *testing.T) {
	chat := sevenRoots(clocktest.Now(t))
	for i := range chat.roots {
		chat.roots[i].Deleted = true
	}
	if _, err := list(context.Background(), readsOf(chat, 1), teams, 50); !errors.Is(err, extension.ErrRateLimited) {
		t.Errorf("a list needing a second page on a one-read allowance: %v, want ErrRateLimited", err)
	}
	for len(chat.roots) < 60 {
		chat.roots = append(chat.roots, chatwire.RootRef{Deleted: true})
	}
	*chat.reads = 0
	page, err := list(context.Background(), readsOf(chat, 1000), teams, 50)
	if err != nil || *chat.reads != MaxRootPages || page.NextCursor == "" {
		t.Errorf("reads = %d, cursor %q, %v; want %d provider pages and a cursor", *chat.reads, page.NextCursor, err, MaxRootPages)
	}
}

func TestRefusals(t *testing.T) {
	chat := sevenRoots(clocktest.Now(t))
	reads := readsOf(chat, 100)
	if _, err := list(context.Background(), reads, extension.ChatThreadQuery{Provider: "slack", Channel: "C"}, 50); !errors.Is(err, extension.ErrInvalid) {
		t.Errorf("another provider: %v, want ErrInvalid", err)
	}
	other := teams
	other.Channel = "TEAM/OTHER"
	if _, err := list(context.Background(), reads, other, 50); !errors.Is(err, extension.ErrNotFound) {
		t.Errorf("a channel the bot is not in: %v, want ErrNotFound", err)
	}
	foreign := teams
	foreign.Cursor = "not-a-cursor!"
	if _, err := list(context.Background(), reads, foreign, 50); err == nil {
		t.Error("a foreign cursor was accepted")
	}
	unbound := Reads{Open: func(context.Context, string) (chatlinks.Session, error) {
		return chatlinks.Session{}, chatlinks.ErrBotNotConnected
	}, Spend: reads.Spend}
	if _, err := list(context.Background(), unbound, teams, 50); !errors.Is(err, extension.ErrNotFound) {
		t.Errorf("no bot connected: %v, want ErrNotFound", err)
	}
}

// failingTx fails every statement, so the links read can be driven without a database.
type failingTx struct{ pgx.Tx }

func (failingTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("links unreadable")
}

func TestUnlinkedFailsWhenTheLinksCannotBeRead(t *testing.T) {
	reads := readsOf(sevenRoots(clocktest.Now(t)), 100)
	reads.Tx = failingTx{}
	q := teams
	q.Unlinked = true
	if _, err := list(context.Background(), reads, q, 50); err == nil {
		t.Error("a list whose link read failed succeeded")
	}
}

func TestFaultsOfTheChatAreMapped(t *testing.T) {
	reads := readsOf(sevenRoots(clocktest.Now(t)), 100)
	for name, c := range map[string]struct {
		open func(context.Context, string) (chatlinks.Session, error)
		want error
	}{
		"unwired": {nil, nil},
		"not a member": {func(context.Context, string) (chatlinks.Session, error) {
			return chatlinks.Session{}, chatwire.ErrNotMember
		}, extension.ErrNotFound},
		"invalid": {func(context.Context, string) (chatlinks.Session, error) {
			return chatlinks.Session{}, messaging.ErrInvalid
		}, extension.ErrInvalid},
		"other": {func(context.Context, string) (chatlinks.Session, error) {
			return chatlinks.Session{}, errors.New("boom")
		}, nil},
		"no reader": {func(context.Context, string) (chatlinks.Session, error) { return chatlinks.Session{}, nil }, extension.ErrNotFound},
	} {
		r := reads
		r.Open = c.open
		_, err := list(context.Background(), r, teams, 50)
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

func TestAMalformedCursorIsRefused(t *testing.T) {
	reads := readsOf(sevenRoots(clocktest.Now(t)), 100)
	q := teams
	raw, _ := storekit.EncodeOpaque(cursor{Version: 2})
	q.Cursor = raw
	if _, err := list(context.Background(), reads, q, 50); err == nil {
		t.Error("a cursor of another version was accepted")
	}
}

// pageAll lists the channel two threads at a time, running between before the
// second call.
func pageAll(t *testing.T, chat fakeThreads, between func()) string {
	t.Helper()
	reads := readsOf(chat, 100)
	var seen []string
	q := teams
	for call := range 20 {
		if call == 1 {
			between()
		}
		page, err := list(context.Background(), reads, q, 2)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, ids(page))
		if q.Cursor = page.NextCursor; q.Cursor == "" {
			break
		}
	}
	return strings.Join(seen, ",")
}

// reorder moves root i to the top of the channel with newer activity, in the
// slice the chat reads.
func reorder(chat fakeThreads, i int, at time.Time) {
	moved := chat.roots[i]
	moved.UpdatedAt = at
	rest := append([]chatwire.RootRef{}, chat.roots[:i]...)
	copy(chat.roots, append([]chatwire.RootRef{moved}, append(rest, chat.roots[i+1:]...)...))
}

func TestAReplyBetweenCallsLosesAndRepeatsNoThread(t *testing.T) {
	base := clocktest.Now(t)
	for name, moving := range map[string]int{"a given thread": 1, "an unread thread": 2} {
		chat := sevenRoots(base)
		got := pageAll(t, chat, func() { reorder(chat, moving, base.Add(time.Hour)) })
		seen := strings.Split(got, ",")
		slices.Sort(seen)
		if want := "R0,R1,R2,R3,R4,R5,R6"; strings.Join(seen, ",") != want {
			t.Errorf("%s moved: paged %s, want each of %s once", name, got, want)
		}
	}
}

func TestThreadsWithEqualActivityAreEachGivenOnce(t *testing.T) {
	base := clocktest.Now(t)
	chat := sevenRoots(base)
	for i := range chat.roots {
		chat.roots[i].UpdatedAt = base
	}
	reads := readsOf(chat, 100)
	var seen []string
	q := teams
	for range 10 {
		page, err := list(context.Background(), reads, q, 1)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, ids(page))
		if q.Cursor = page.NextCursor; q.Cursor == "" {
			break
		}
	}
	if got := strings.Join(seen, ","); got != "R0,R1,R2,R3,R4,R5,R6" {
		t.Errorf("paged %s, want all seven once", got)
	}
}

func TestALowerBoundOnAGivenThreadDoesNotHideTheNextOnes(t *testing.T) {
	base := clocktest.Now(t)
	chat := sevenRoots(base)
	chat.roots[1].MoreReplies = true
	chat.roots[1].UpdatedAt = base.Add(-100 * time.Hour)
	if got := pageAll(t, chat, func() {}); got != "R0,R1,R2,R3,R4,R5,R6" {
		t.Errorf("paged %s, want all seven once", got)
	}
}

func TestAProviderFaultOnARootPageIsReturned(t *testing.T) {
	chat := sevenRoots(clocktest.Now(t))
	chat.channel = "OTHER"
	reads := readsOf(chat, 100)
	if _, err := list(context.Background(), reads, teams, 50); !errors.Is(err, extension.ErrNotFound) {
		t.Errorf("a channel the page read refused: %v, want ErrNotFound", err)
	}
}

func TestTheSessionOpensOnTheUnitsHeldTransaction(t *testing.T) {
	var joined bool
	reads := readsOf(sevenRoots(clocktest.Now(t)), 5)
	reads.Tx = heldTx{}
	reads.Open = func(ctx context.Context, _ string) (chatlinks.Session, error) {
		joined = database.InTransaction(ctx)
		return chatlinks.Session{Provider: "teams", Chat: sevenRoots(clocktest.Now(t))}, nil
	}
	if _, _, err := open(context.Background(), reads); err != nil {
		t.Fatal(err)
	}
	if !joined {
		t.Fatal("the session opened on its own transaction, not the unit's")
	}
}

type heldTx struct{ pgx.Tx }

func TestExportChargesOnlyAdditionalPagesAndRecordsTheFilters(t *testing.T) {
	chat := sevenRoots(clocktest.Now(t))
	q := teams
	q.Since = chat.roots[6].UpdatedAt
	var records int
	audit := func(table string, rows int, filters []string) error {
		records++
		if table != "chat_thread" || rows != 2 || !slices.Equal(filters, []string{"channel", "since"}) {
			t.Errorf("unexpected export record: %q, %d, %v", table, rows, filters)
		}
		return nil
	}
	limit := 2
	page, err := readsOf(chat, 0).Export(t.Context(), q, &limit, audit)
	if err != nil || ids(page) != "R0,R1" || page.NextCursor == "" || records != 1 {
		t.Fatalf("first page = %+v, %v, audit entries %d", page, err, records)
	}
	if _, err := readsOf(chat, 0).Export(t.Context(), q, nil, audit); !errors.Is(err, extension.ErrRateLimited) || records != 1 {
		t.Errorf("second provider page without allowance: %v, audit entries %d", err, records)
	}
}

func TestExportWithholdsThePageOnFailure(t *testing.T) {
	refused := errors.New("audit unavailable")
	audit := func(string, int, []string) error { return refused }
	chat := sevenRoots(clocktest.Now(t))
	page, err := readsOf(chat, 10).Export(t.Context(), teams, nil, audit)
	if !errors.Is(err, refused) || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("failed audit returned %+v, %v", page, err)
	}
	if _, err := (Reads{}).Export(t.Context(), teams, nil, audit); err == nil || errors.Is(err, refused) {
		t.Errorf("unbound chat reached the audit or succeeded: %v", err)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extchatthreads

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/pkg/extension"
)

// countingThreads answers CountReplies with replyPages pages of ten replies.
type countingThreads struct {
	fakeThreads
	replyPages int
	calls      *int
	last       time.Time
	fail       error
}

func (c countingThreads) CountReplies(_ context.Context, _, _ string, more func() bool) (chatwire.ReplyTally, error) {
	out := chatwire.ReplyTally{}
	if c.fail != nil {
		return out, c.fail
	}
	for range c.replyPages {
		if !more() {
			return out, nil
		}
		*c.calls++
		out.Replies += 10
		out.UpdatedAt = c.last
	}
	out.Complete = true
	return out, nil
}

func partialThread(t *testing.T, pages int) (countingThreads, time.Time) {
	base := clocktest.Now(t)
	chat := sevenRoots(base)
	chat.roots = chat.roots[:1]
	chat.roots[0].MoreReplies = true
	chat.roots[0].Replies = 3
	return countingThreads{fakeThreads: chat, replyPages: pages, calls: new(int), last: base.Add(time.Hour)}, base
}

func exactList(t *testing.T, chat countingThreads, allowed int, exact bool) (extension.ChatThread, int) {
	t.Helper()
	reads := readsOf(chat.fakeThreads, allowed)
	open := reads.Open
	reads.Open = func(ctx context.Context, p string) (s chatlinks.Session, err error) {
		s, err = open(ctx, p)
		s.Chat = chat
		return s, err
	}
	q := teams
	q.ExactReplies = exact
	page, err := list(context.Background(), reads, q, 50)
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	return page.Items[0], *chat.calls
}

func TestExactRepliesOffKeepsTheLowerBound(t *testing.T) {
	chat, _ := partialThread(t, 3)
	got, calls := exactList(t, chat, 100, false)
	if !got.MoreReplies || got.Replies != 3 || calls != 0 {
		t.Fatalf("thread = %+v, calls %d; want the lower bound and no extra calls", got, calls)
	}
}

func TestExactRepliesPagesThroughAndChargesEveryCall(t *testing.T) {
	chat, base := partialThread(t, 3)
	got, calls := exactList(t, chat, 100, true)
	if got.MoreReplies || got.Replies != 30 || !got.UpdatedAt.Equal(base.Add(time.Hour)) || calls != 3 {
		t.Fatalf("thread = %+v, calls %d; want 30 exact replies from 3 charged calls", got, calls)
	}
}

func TestExactRepliesStopsAtTheCap(t *testing.T) {
	chat, _ := partialThread(t, MaxExactReads+5)
	got, calls := exactList(t, chat, 1000, true)
	if !got.MoreReplies || got.Replies != 3 || calls != MaxExactReads {
		t.Fatalf("thread = %+v, calls %d; want the lower bound after %d calls", got, calls, MaxExactReads)
	}
}

func TestExactRepliesStopsWhenTheAllowanceRunsOut(t *testing.T) {
	chat, _ := partialThread(t, 3)
	got, calls := exactList(t, chat, 3, true)
	if !got.MoreReplies || got.Replies != 3 || calls != 2 {
		t.Fatalf("thread = %+v, calls %d; want the lower bound after the 2 reads left", got, calls)
	}
}

func TestExactReadsThatUseTheAllowanceKeepTheCollectedThreads(t *testing.T) {
	base := clocktest.Now(t)
	fake := sevenRoots(base)
	fake.roots[0].MoreReplies = true
	chat := countingThreads{fakeThreads: fake, replyPages: 3, calls: new(int), last: base}
	reads := readsOf(chat.fakeThreads, 3)
	open := reads.Open
	reads.Open = func(ctx context.Context, p string) (chatlinks.Session, error) {
		s, err := open(ctx, p)
		s.Chat = chat
		return s, err
	}
	q := teams
	q.ExactReplies = true
	page, err := list(context.Background(), reads, q, 50)
	if err != nil || len(page.Items) != 3 || page.NextCursor == "" {
		t.Fatalf("page = %+v, %v; want 3 threads and a cursor, not ErrRateLimited", page, err)
	}
}

func TestExactRepliesWithoutACounterKeepsTheLowerBound(t *testing.T) {
	chat, _ := partialThread(t, 3)
	reads := readsOf(chat.fakeThreads, 100)
	q := teams
	q.ExactReplies = true
	page, err := list(context.Background(), reads, q, 50)
	if err != nil || len(page.Items) != 1 || !page.Items[0].MoreReplies || page.Items[0].Replies != 3 {
		t.Fatalf("page = %+v, %v; want the lower bound kept", page, err)
	}
}

func TestExactRepliesFaultsAreMapped(t *testing.T) {
	chat, _ := partialThread(t, 3)
	chat.fail = chatwire.ErrNotMember
	reads := readsOf(chat.fakeThreads, 100)
	reads.Open = func(context.Context, string) (chatlinks.Session, error) {
		return chatlinks.Session{Provider: "teams", Chat: chat}, nil
	}
	q := teams
	q.ExactReplies = true
	if _, err := list(context.Background(), reads, q, 50); !errors.Is(err, extension.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package extchatthreads lists the threads of a connected Teams channel for a
// unit. The chat is read through the session the channel links use, so the
// approved teams and the bot's own membership decide what exists. Nothing is
// stored.
package extchatthreads

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/pkg/extension"
)

// MaxRootPages bounds the provider pages one call reads, so a channel whose
// threads are all filtered out cannot hold a request open. A call that stops
// there returns what it found and a cursor.
const MaxRootPages = 10

// MaxExactReads bounds the extra provider calls one List spends on exact reply
// counts, so one query cannot exhaust the unit's allowance.
const MaxExactReads = 20

// Reads is what a list needs from the core.
type Reads struct {
	// Tx is the unit's own transaction, where the links are read.
	Tx pgx.Tx
	// Open opens the installation's chat session for a provider.
	Open func(context.Context, string) (chatlinks.Session, error)
	// Spend takes one read from the unit's allowance and says whether it had one.
	Spend func() bool
}

// cursor is where a list stopped: the provider's continuation and the ids
// already given from the page it names. Resuming by identity, not position or
// activity, lets a page that reorders between calls neither skip nor repeat a
// thread. Version marks a token this list minted.
type cursor struct {
	Version  int      `json:"v"`
	Provider string   `json:"p,omitempty"`
	Given    []string `json:"g,omitempty"`
}

func (c cursor) remaining(roots []chatwire.RootRef) []chatwire.RootRef {
	kept := []chatwire.RootRef{}
	for _, root := range roots {
		if !slices.Contains(c.Given, root.ID) {
			kept = append(kept, root)
		}
	}
	return kept
}

// given is the cursor after the roots were consumed from the page c names.
func (c cursor) given(roots []chatwire.RootRef) cursor {
	next := cursor{Provider: c.Provider, Given: slices.Clone(c.Given)}
	for _, root := range roots {
		next.Given = append(next.Given, root.ID)
	}
	return next
}

func (c cursor) encode() (string, error) {
	c.Version = 1
	return storekit.EncodeOpaque(c)
}

func decode(token string) (cursor, error) {
	if token == "" {
		return cursor{}, nil
	}
	c, err := storekit.DecodeOpaque[cursor](token)
	if err != nil {
		return cursor{}, err
	}
	if c.Version != 1 {
		return cursor{}, &storekit.MalformedCursorError{}
	}
	return c, nil
}

// Export runs after the core has authorized the read and charged the first page.
// No thread leaves the call unless the export has been recorded.
func (r Reads) Export(ctx context.Context, q extension.ChatThreadQuery, limit *int, audit func(string, int, []string) error) (extension.Page[extension.ChatThread], error) {
	want := extension.MaxReadPage / 2
	if limit != nil {
		want = *limit
	}
	spend := r.Spend
	prepaid := true
	r.Spend = func() bool {
		if prepaid {
			prepaid = false
			return true
		}
		return spend()
	}
	page, err := list(ctx, r, q, want)
	if err != nil {
		return extension.Page[extension.ChatThread]{}, err
	}
	filters := []string{"channel"}
	if !q.Since.IsZero() {
		filters = append(filters, "since")
	}
	if q.Unlinked {
		filters = append(filters, "unlinked")
	}
	if err := audit("chat_thread", len(page.Items), filters); err != nil {
		return extension.Page[extension.ChatThread]{}, err
	}
	return page, nil
}

// list answers one page of threads. Its errors are the published classes, a
// storekit cursor fault, or an unclassed fault for the caller to map.
func list(ctx context.Context, r Reads, q extension.ChatThreadQuery, want int) (extension.Page[extension.ChatThread], error) {
	none := extension.Page[extension.ChatThread]{}
	if q.Provider != extension.ChatProviderTeams || q.Channel == "" {
		return none, fmt.Errorf("%w: name provider %q and a channel", extension.ErrInvalid, extension.ChatProviderTeams)
	}
	at, err := decode(q.Cursor)
	if err != nil {
		return none, err
	}
	session, reader, err := open(ctx, r)
	if err != nil {
		return none, err
	}
	items, next, err := collect(ctx, r, session, reader, q, at, want)
	if err != nil {
		return none, err
	}
	return extension.Page[extension.ChatThread]{Items: items, NextCursor: next}, nil
}

// open opens the installation's Teams session. A chat that is not connected
// answers ErrNotFound, the answer for a channel the bot cannot see.
//
//nolint:ireturn // the reader is the chat's own boundary type, handed on unchanged.
func open(ctx context.Context, r Reads) (chatlinks.Session, chatwire.RootReader, error) {
	if r.Open == nil {
		return chatlinks.Session{}, nil, errors.New("extchatthreads: this role bound no chat, so a unit cannot list chat threads here")
	}
	// The session is resolved on the unit's own transaction: a second pooled
	// acquire while this one is held could wait on a saturated pool.
	session, err := r.Open(database.WithHeldTx(ctx, r.Tx), chatlinks.ProviderTeams)
	if errors.Is(err, chatlinks.ErrBotNotConnected) {
		return chatlinks.Session{}, nil, extension.ErrNotFound
	}
	if err != nil {
		return chatlinks.Session{}, nil, readRefusal(err)
	}
	reader, ok := session.Chat.(chatwire.RootReader)
	if !ok {
		return chatlinks.Session{}, nil, extension.ErrNotFound
	}
	return session, reader, nil
}

// readRefusal maps what the chat answers onto the published classes. A channel
// the bot is not in, or that is gone, reads as not found.
func readRefusal(err error) error {
	switch {
	case errors.Is(err, chatwire.ErrNotMember), errors.Is(err, chatwire.ErrChannelGone), errors.Is(err, messaging.ErrNotFound):
		return extension.ErrNotFound
	case errors.Is(err, messaging.ErrInvalid):
		return extension.ErrInvalid
	}
	return err
}

// collect reads provider pages from the cursor until want threads are found, the
// channel ends, or MaxRootPages pages were read. Every page spends the allowance.
func collect(ctx context.Context, r Reads, session chatlinks.Session, reader chatwire.RootReader, q extension.ChatThreadQuery, at cursor, want int) ([]extension.ChatThread, string, error) {
	items := []extension.ChatThread{}
	exactLeft := MaxExactReads
	for range MaxRootPages {
		if !r.Spend() {
			// Optional exact reads may have used the allowance, so keep what was found.
			if q.ExactReplies && len(items) > 0 {
				next, err := at.encode()
				return items, next, err
			}
			return nil, "", extension.ErrRateLimited
		}
		page, err := reader.Roots(ctx, q.Channel, q.Since, at.Provider)
		if err != nil {
			return nil, "", readRefusal(err)
		}
		roots := at.remaining(page.Roots)
		followed := map[string]bool{}
		if q.Unlinked {
			if followed, err = followedRoots(ctx, r, session, q.Channel, roots); err != nil {
				return nil, "", err
			}
		}
		for i, root := range roots {
			if len(items) == want {
				next, err := at.given(roots[:i]).encode()
				return items, next, err
			}
			thread, keep := threadOf(q, root, followed[root.ID])
			if keep && q.ExactReplies && thread.MoreReplies {
				if thread, keep, err = exactThread(ctx, r, reader, q, thread, &exactLeft); err != nil {
					return nil, "", err
				}
			}
			if keep {
				items = append(items, thread)
			}
		}
		if page.Next == "" {
			return items, "", nil
		}
		at = cursor{Provider: page.Next}
		if len(items) == want {
			break
		}
	}
	next, err := at.encode()
	return items, next, err
}

func followedRoots(ctx context.Context, r Reads, session chatlinks.Session, channel string, roots []chatwire.RootRef) (map[string]bool, error) {
	named := make([]string, 0, len(roots))
	for _, root := range roots {
		named = append(named, root.ID)
	}
	return chatlinks.FollowedRootsTx(ctx, r.Tx, session.ConnectionID, channel, named)
}

// threadOf turns one root into the published shape. A root whose page held only
// some of its replies keeps a lower bound and says so. Reading each whole
// thread would cost one provider call per root. Its last activity cannot be
// proved older than Since either, so it stays in the list.
func threadOf(q extension.ChatThreadQuery, root chatwire.RootRef, followed bool) (extension.ChatThread, bool) {
	if root.Deleted || followed {
		return extension.ChatThread{}, false
	}
	out := extension.ChatThread{
		RootID: root.ID, Subject: root.Subject, Text: textcut.Runes(root.Text, extension.ChatThreadTextCharacters),
		Replies: root.Replies, MoreReplies: root.MoreReplies, UpdatedAt: root.UpdatedAt,
	}
	return out, q.Since.IsZero() || root.MoreReplies || out.UpdatedAt.After(q.Since)
}

// exactThread recounts all reply pages of a thread while the cap and the
// allowance last. A read cut short leaves the lower bound and MoreReplies.
func exactThread(ctx context.Context, r Reads, reader chatwire.RootReader, q extension.ChatThreadQuery, t extension.ChatThread, left *int) (extension.ChatThread, bool, error) {
	counter, ok := reader.(chatwire.ReplyCounter)
	if !ok {
		return t, true, nil
	}
	tally, err := counter.CountReplies(ctx, q.Channel, t.RootID, func() bool {
		if *left <= 0 || !r.Spend() {
			*left = 0
			return false
		}
		*left--
		return true
	})
	if err != nil {
		return t, false, readRefusal(err)
	}
	if !tally.Complete {
		return t, true, nil
	}
	t.Replies, t.MoreReplies = tally.Replies, false
	if tally.UpdatedAt.After(t.UpdatedAt) {
		t.UpdatedAt = tally.UpdatedAt
	}
	return t, q.Since.IsZero() || t.UpdatedAt.After(q.Since), nil
}

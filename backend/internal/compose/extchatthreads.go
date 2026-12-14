// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The core's half of extension.ChatThreadRepo: a unit lists the threads of a
// channel the installation's bot is in. The chat is read through the same
// session the channel links use, so the approved teams and the bot's own
// membership decide what exists. Nothing is stored.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// maxChatRootPages bounds the provider pages one call reads, so a channel whose
// threads are all filtered out cannot hold a request open. A call that stops
// there returns what it found and a cursor.
const maxChatRootPages = 10

var errChatsUnwired = errors.New("compose: this role bound no chat, so a unit cannot list chat threads here")

// BindChats records how a unit's ChatThreads reach the installation's chat
// bot. A role that never calls it answers a unit's list with a refusal.
func (x *Extensions) BindChats(open func(context.Context, string) (chatlinks.Session, error)) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.runtime.chats = open
}

//nolint:ireturn // returning the published repo IS the seam: a unit holds extension.ChatThreadRepo, never a core type.
func (c extensionCore) ChatThreads() extension.ChatThreadRepo { return extensionChatThreads{core: c} }

type extensionChatThreads struct{ core extensionCore }

// chatThreadCursor is where a list stopped: the provider's continuation and how
// many roots of that page were already given.
type chatThreadCursor struct {
	Provider string `json:"p,omitempty"`
	Skip     int    `json:"s,omitempty"`
}

func (c chatThreadCursor) encode() string {
	raw, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeChatThreadCursor(s string) (chatThreadCursor, error) {
	var c chatThreadCursor
	if s == "" {
		return c, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Skip < 0 {
		return c, fmt.Errorf("%w: the cursor is not one this list gave", extension.ErrInvalid)
	}
	return c, nil
}

func (d extensionChatThreads) List(ctx context.Context, q extension.ChatThreadQuery) (extension.Page[extension.ChatThread], error) {
	none := extension.Page[extension.ChatThread]{}
	ctx, err := d.core.beginRead(ctx)
	if err != nil {
		return none, err
	}
	if q.Provider != extension.ChatProviderTeams || q.Channel == "" {
		return none, fmt.Errorf("%w: name provider %q and a channel", extension.ErrInvalid, extension.ChatProviderTeams)
	}
	limit, err := readLimit(q.Limit)
	if err != nil {
		return none, err
	}
	at, err := decodeChatThreadCursor(q.Cursor)
	if err != nil {
		return none, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return none, portRefusal(err)
	}
	session, reader, err := d.session(ctx)
	if err != nil {
		return none, err
	}
	want := extension.MaxReadPage / 2
	if limit != nil {
		want = *limit
	}
	items, next, err := d.collect(ctx, session, reader, q, at, want)
	if err != nil {
		return none, err
	}
	names := filterNames(nil, usedFilter{"channel", q.Channel}, usedFilter{"since", sinceName(q.Since)}, usedFilter{"unlinked", unlinkedName(q.Unlinked)})
	if err := d.core.auditBulkRead("chat_thread", len(items), names); err != nil {
		return none, portRefusal(err)
	}
	return extension.Page[extension.ChatThread]{Items: items, NextCursor: next}, nil
}

func sinceName(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return "set"
}

func unlinkedName(on bool) string {
	if on {
		return "set"
	}
	return ""
}

// session opens the installation's Teams session. A chat that is not connected
// answers ErrNotFound, the answer for a channel the bot cannot see.
func (d extensionChatThreads) session(ctx context.Context) (chatlinks.Session, chatwire.RootReader, error) {
	if d.core.deps.chats == nil {
		return chatlinks.Session{}, nil, errChatsUnwired
	}
	session, err := d.core.deps.chats(ctx, chatlinks.ProviderTeams)
	if errors.Is(err, chatlinks.ErrBotNotConnected) {
		return chatlinks.Session{}, nil, extension.ErrNotFound
	}
	if err != nil {
		return chatlinks.Session{}, nil, chatReadRefusal(err)
	}
	reader, ok := session.Chat.(chatwire.RootReader)
	if !ok {
		return chatlinks.Session{}, nil, extension.ErrNotFound
	}
	return session, reader, nil
}

// chatReadRefusal maps what the chat answers onto the published classes. A
// channel the bot is not in, or that is gone, reads as not found.
func chatReadRefusal(err error) error {
	switch {
	case errors.Is(err, chatwire.ErrNotMember), errors.Is(err, chatwire.ErrChannelGone), errors.Is(err, messaging.ErrNotFound):
		return extension.ErrNotFound
	case errors.Is(err, messaging.ErrInvalid):
		return extension.ErrInvalid
	}
	return portRefusal(err)
}

// collect reads provider pages from the cursor until want threads are found, the
// channel ends, or maxChatRootPages pages were read.
func (d extensionChatThreads) collect(ctx context.Context, session chatlinks.Session, reader chatwire.RootReader, q extension.ChatThreadQuery, at chatThreadCursor, want int) ([]extension.ChatThread, string, error) {
	items := []extension.ChatThread{}
	for range maxChatRootPages {
		page, err := reader.Roots(ctx, q.Channel, q.Since, at.Provider)
		if err != nil {
			return nil, "", chatReadRefusal(err)
		}
		if at.Skip > len(page.Roots) {
			return nil, "", fmt.Errorf("%w: the cursor is not one this list gave", extension.ErrInvalid)
		}
		roots := page.Roots[at.Skip:]
		followed := map[string]bool{}
		if q.Unlinked {
			if followed, err = d.followed(ctx, session, q.Channel, roots); err != nil {
				return nil, "", err
			}
		}
		for i, root := range roots {
			if len(items) == want {
				return items, chatThreadCursor{Provider: at.Provider, Skip: at.Skip + i}.encode(), nil
			}
			thread, keep, err := d.thread(ctx, reader, q, root, followed[root.ID])
			if err != nil {
				return nil, "", err
			}
			if keep {
				items = append(items, thread)
			}
		}
		if page.Next == "" {
			return items, "", nil
		}
		at = chatThreadCursor{Provider: page.Next}
		if len(items) == want {
			break
		}
	}
	return items, at.encode(), nil
}

func (d extensionChatThreads) followed(ctx context.Context, session chatlinks.Session, channel string, roots []chatwire.RootRef) (map[string]bool, error) {
	named := make([]string, 0, len(roots))
	for _, root := range roots {
		named = append(named, root.ID)
	}
	followed, err := chatlinks.FollowedRootsTx(ctx, d.core.tx, session.ConnectionID, channel, named)
	if err != nil {
		return nil, portRefusal(err)
	}
	return followed, nil
}

// thread turns one root into the published shape. A root with more replies than
// the page carried is read whole, so its count and last activity are exact.
func (d extensionChatThreads) thread(ctx context.Context, reader chatwire.RootReader, q extension.ChatThreadQuery, root chatwire.RootRef, followed bool) (extension.ChatThread, bool, error) {
	if root.Deleted || followed {
		return extension.ChatThread{}, false, nil
	}
	out := extension.ChatThread{
		RootID: root.ID, Subject: root.Subject, Text: cutChatText(root.Text),
		Replies: root.Replies, UpdatedAt: root.UpdatedAt,
	}
	if root.MoreReplies {
		whole, err := reader.Thread(ctx, q.Channel, root.ID, "")
		if errors.Is(err, chatwire.ErrChannelGone) || whole.Deleted {
			return extension.ChatThread{}, false, nil
		}
		if err != nil {
			return extension.ChatThread{}, false, chatReadRefusal(err)
		}
		out.Replies = max(len(whole.Messages)-1, 0)
		for _, message := range whole.Messages {
			out.UpdatedAt = latest(out.UpdatedAt, message.PostedAt, message.EditedAt)
		}
	}
	return out, q.Since.IsZero() || out.UpdatedAt.After(q.Since), nil
}

func latest(first time.Time, others ...time.Time) time.Time {
	for _, t := range others {
		if t.After(first) {
			first = t
		}
	}
	return first
}

func cutChatText(text string) string {
	runes := []rune(text)
	if len(runes) <= extension.ChatThreadTextCharacters {
		return text
	}
	return string(runes[:extension.ChatThreadTextCharacters])
}

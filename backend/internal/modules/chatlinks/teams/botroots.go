// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package teams

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

// Roots discovers canonical roots using provider continuation state.
func (b *Bot) Roots(ctx context.Context, id string, since time.Time, cursor string) (chatwire.RootPage, error) {
	if _, err := b.Channel(ctx, id); err != nil {
		return chatwire.RootPage{}, err
	}
	base, ok := channelPath(id)
	if !ok {
		return chatwire.RootPage{}, messaging.ErrInvalid
	}
	path, err := graphPagePath(base+"/messages", cursor)
	if err != nil {
		return chatwire.RootPage{}, err
	}
	if cursor == "" {
		path = strings.Replace(path, "$top=50", "$top=20", 1) + "&$expand=replies"
	}
	page, err := b.graphMessagePage(ctx, path)
	if err != nil {
		return chatwire.RootPage{}, err
	}
	out := chatwire.RootPage{Roots: []chatwire.RootRef{}, Next: page.Next}
	for _, row := range page.Messages {
		if row.ID == "" || row.Root != "" {
			return chatwire.RootPage{}, chatwire.ErrUnreachable
		}
		activity, complete, err := messageActivity(row)
		if err != nil {
			return chatwire.RootPage{}, err
		}
		// Graph orders roots by the whole reply chain. An incomplete expansion cannot prove an old cutoff.
		if complete && !since.IsZero() && activity.Before(since) {
			out.Next = ""
			break
		}
		revision, err := messageRevision(row)
		if err != nil {
			return chatwire.RootPage{}, err
		}
		if !complete {
			revision += ":" + since.UTC().Format(time.RFC3339Nano)
		}
		// A body too long to render leaves the preview empty, so discovery of the
		// other roots goes on.
		text, _ := row.normalized()
		out.Roots = append(out.Roots, chatwire.RootRef{
			ID: row.ID, Revision: revision, UpdatedAt: activity, Deleted: row.Deleted != nil,
			Subject: string(row.Subject), Text: text.Text, Replies: len(row.Replies), MoreReplies: !complete,
		})
	}
	return out, nil
}

//nolint:tagliatelle // Microsoft's provider protocol fixes these JSON field names.
type graphMessages struct {
	Messages []message `json:"value"`
	Next     string    `json:"@odata.nextLink"`
}

func (b *Bot) graphMessagePage(ctx context.Context, path string) (graphMessages, error) {
	raw, err := b.graph.http.Call(ctx, http.MethodGet, path, nil)
	if err != nil {
		return graphMessages{}, teamsBotFailure(err)
	}
	var page graphMessages
	if json.Unmarshal(raw, &page) != nil {
		return graphMessages{}, chatwire.ErrUnreachable
	}
	return page, nil
}

func graphPagePath(base, cursor string) (string, error) {
	if cursor == "" {
		return base + "?$top=50", nil
	}
	path, err := nextPath(cursor)
	if err != nil || !strings.HasPrefix(path, base+"?") {
		return "", messaging.ErrInvalid
	}
	return path, nil
}

func messageRevision(value message) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", chatwire.ErrUnreachable
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}

// Thread reads canonical thread state with explicit continuation and deletion evidence.
func (b *Bot) Thread(ctx context.Context, id, root, cursor string) (chatwire.ThreadPage, error) {
	if cursor != "" || root == "" {
		return chatwire.ThreadPage{}, messaging.ErrInvalid
	}
	if _, err := b.Channel(ctx, id); err != nil {
		return chatwire.ThreadPage{}, err
	}
	audience, err := b.graph.Conversation(ctx, id)
	if err != nil {
		return chatwire.ThreadPage{}, teamsBotFailure(err)
	}
	authors := map[string]messaging.Member{}
	for _, member := range audience.Members {
		authors[member.ID] = member
	}
	return chatwire.StableThread(ctx, func(ctx context.Context) (chatwire.ThreadPage, error) {
		return b.threadSnapshot(ctx, id, root, authors)
	})
}

func (b *Bot) threadSnapshot(ctx context.Context, id, root string, authors map[string]messaging.Member) (chatwire.ThreadPage, error) {
	first, _, err := b.completeThread(ctx, id, root)
	if err != nil {
		return chatwire.ThreadPage{}, err
	}
	out := chatwire.ThreadPage{Messages: []chatwire.Message{}}
	for _, row := range first {
		item, err := row.normalized()
		if err != nil {
			return chatwire.ThreadPage{}, err
		}
		author := authors[row.From.User.ID]
		name := row.From.User.Name
		if author.Name != "" {
			name = author.Name
		}
		out.Deleted = out.Deleted || row.ID == root && item.Deleted
		out.Messages = append(out.Messages, chatwire.Message{Subject: string(row.Subject), NativeID: item.ID, ChannelID: id, RootID: root, TS: item.ID, ThreadTS: root, Text: item.Text, PostedAt: item.At, EditedAt: row.Modified, Deleted: item.Deleted, IsBot: row.From.Application.ID != "", UserName: name, UserEmail: author.Email})
	}
	return out, nil
}

func (b *Bot) completeThread(ctx context.Context, id, root string) ([]message, string, error) {
	base, ok := channelPath(id)
	if !ok {
		return nil, "", messaging.ErrInvalid
	}
	base += "/messages/" + url.PathEscape(root)
	raw, err := b.graph.http.Call(ctx, http.MethodGet, base, nil)
	if err != nil {
		return nil, "", teamsBotFailure(err)
	}
	var parent message
	if json.Unmarshal(raw, &parent) != nil || parent.ID != root || parent.Root != "" {
		return nil, "", chatwire.ErrUnreachable
	}
	if parent.Deleted != nil {
		revision, err := messageRevision(parent)
		return []message{parent}, revision, err
	}
	return b.completeReplies(ctx, base, root, parent)
}

func (b *Bot) completeReplies(ctx context.Context, base, root string, parent message) ([]message, string, error) {
	rows := []message{parent}
	seen := map[string]bool{root: true}
	path := base + "/replies?$top=50"
	runes := utf8.RuneCountInString(parent.Body.Text)
	for range 100 {
		page, err := b.graphMessagePage(ctx, path)
		if err != nil {
			return nil, "", err
		}
		for _, row := range page.Messages {
			if row.ID == "" || row.Root != root || seen[row.ID] {
				return nil, "", chatwire.ErrUnreachable
			}
			seen[row.ID] = true
			runes += utf8.RuneCountInString(row.Body.Text)
			rows = append(rows, row)
			if len(rows) > 1000 || runes > 120000 {
				return nil, "", chatwire.ErrThreadTooLong
			}
		}
		if page.Next == "" {
			slices.SortFunc(rows, func(a, b message) int { return strings.Compare(a.ID, b.ID) })
			encoded, err := json.Marshal(rows)
			if err != nil {
				return nil, "", chatwire.ErrUnreachable
			}
			digest := sha256.Sum256(encoded)
			return rows, hex.EncodeToString(digest[:]), nil
		}
		next, err := graphPagePath(base+"/replies", page.Next)
		if err != nil || next == path {
			return nil, "", chatwire.ErrUnreachable
		}
		path = next
	}
	return nil, "", chatwire.ErrThreadTooLong
}

// CountReplies reads the reply pages of one root, asking more before each call.
func (b *Bot) CountReplies(ctx context.Context, id, root string, more func() bool) (chatwire.ReplyTally, error) {
	base, ok := channelPath(id)
	if !ok || root == "" {
		return chatwire.ReplyTally{}, messaging.ErrInvalid
	}
	base += "/messages/" + url.PathEscape(root)
	path := base + "/replies?$top=50"
	out := chatwire.ReplyTally{}
	for range 100 {
		if !more() {
			return out, nil
		}
		page, err := b.graphMessagePage(ctx, path)
		if err != nil {
			return chatwire.ReplyTally{}, err
		}
		for _, row := range page.Messages {
			out.Replies++
			for _, at := range []time.Time{row.At, row.Modified} {
				out.UpdatedAt = laterOf(out.UpdatedAt, at)
			}
			if row.Deleted != nil {
				out.UpdatedAt = laterOf(out.UpdatedAt, *row.Deleted)
			}
		}
		if page.Next == "" {
			out.Complete = true
			return out, nil
		}
		next, err := graphPagePath(base+"/replies", page.Next)
		if err != nil || next == path {
			return chatwire.ReplyTally{}, chatwire.ErrUnreachable
		}
		path = next
	}
	return out, nil
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func messageActivity(row message) (time.Time, bool, error) {
	at := row.Modified
	if row.At.After(at) {
		at = row.At
	}
	if row.Deleted != nil && row.Deleted.After(at) {
		at = *row.Deleted
	}
	for _, raw := range row.Replies {
		var reply message
		if json.Unmarshal(raw, &reply) != nil || reply.ID == "" {
			return time.Time{}, false, chatwire.ErrUnreachable
		}
		if reply.Deleted != nil && reply.Deleted.After(at) {
			at = *reply.Deleted
		}
		if reply.Modified.After(at) {
			at = reply.Modified
		}
		if reply.At.After(at) {
			at = reply.At
		}
	}
	return at, row.RepliesNext == "", nil
}

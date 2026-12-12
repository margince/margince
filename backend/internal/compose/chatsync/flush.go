// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// The chat_link_flush job: one link's pending items become one post. A post
// that lost an item to a narrowed audience is rewritten, and the card is kept
// current. Every activity line is read through sharedActivity again right
// before it is sent.

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Window is how long events gather before they post together.
const Window = 2 * time.Minute

// chatRateLimitWait is how long a flush waits when the chat names no time.
const chatRateLimitWait = 30 * time.Second

// NewFlusher builds the flush of a worker role.
func NewFlusher(pool *pgxpool.Pool, rbac identity.RbacObjects, chats chatlinks.Chats, store *chatlinks.Store, origin string, log *slog.Logger) *Flusher {
	return &Flusher{Pool: pool, Rbac: rbac, Store: store, Chats: chats, Origin: origin, Log: log}
}

// Flusher sends one link's flush.
type Flusher struct {
	previewOnly bool
	Lane        ai.Completer
	Pool        *pgxpool.Pool
	Store       *chatlinks.Store
	Chats       chatlinks.Chats
	Origin      string
	Log         *slog.Logger
	// Rbac is the vocabulary an outbound audience's readers are judged under.
	Rbac identity.RbacObjects
}

// Flush sends what the link has pending. ctx carries the job's workspace; the
// flush acts as the chat engine's system actor. A rate limit or more pending
// work answers a River snooze.
func (w *Flusher) Flush(ctx context.Context, linkID ids.UUID) error {
	ctx = chatJobContext(ctx)
	pending, err := w.Store.PendingFor(ctx, linkID)
	if errors.Is(err, chatlinks.ErrLinkNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if pending.Link.Status != chatlinks.StatusActive {
		return nil
	}
	session, err := chatlinks.OpenProvider(ctx, w.Chats, pending.Link.Provider)
	if errors.Is(err, chatlinks.ErrBotNotConnected) {
		return nil
	}
	if err != nil {
		return err
	}
	if session.ConnectionID != pending.Link.ConnectionID {
		// The bot was disconnected and another connected: its team is not
		// the one this channel lives in, so the link pauses.
		return w.Store.MarkChannelGone(ctx, pending.Link.ID)
	}
	if err := w.send(ctx, session, pending); err != nil {
		return errors.Join(w.answerFailure(ctx, pending, err), w.Store.RecordPostResult(ctx, linkID, postFailureReason(err)))
	}
	if pending.Link.NeedsPostingReview() {
		return nil
	}
	if err := w.Store.RecordPostResult(ctx, linkID, ""); err != nil {
		return err
	}
	more, err := w.Store.HasPending(ctx, pending.Link.ID)
	if err != nil {
		return err
	}
	if more {
		return river.JobSnooze(Window)
	}
	return nil
}

// send keeps the card current, rewrites narrowed posts, and posts what is
// pending. The order puts the card before the first update.
func (w *Flusher) send(ctx context.Context, session chatlinks.Session, pending chatlinks.Pending) error {
	if _, err := chatlinks.LinkedChannel(ctx, session.Chat, pending.Link); err != nil {
		return err
	}
	record, err := readRecord(ctx, w.Pool, pending.Link)
	if err != nil {
		return err
	}
	if err := w.refreshEnabledCard(ctx, session.Chat, pending.Link, record); err != nil {
		return err
	}
	for _, rewrite := range pending.Rewrites {
		if _, native := session.Chat.(chatwire.RootReader); native {
			if err := w.rewriteNative(ctx, session.Chat, pending.Link, record, rewrite.MessageID, rewrite.Items); err != nil {
				return err
			}
			continue
		}
		lines, unfiled, err := w.lines(ctx, pending.Link, record, rewrite.Items)
		if err != nil {
			return err
		}
		if err := session.Chat.Update(ctx, pending.Link.ChannelSlug, rewrite.MessageID, chatPostText(record, lines, w.Origin).Markdown()); err != nil {
			return err
		}
		if err := w.Store.MarkRewritten(ctx, pending.Link.ID, rewrite.MessageID, unfiled); err != nil {
			return err
		}
	}
	if pending.Link.PostDisabled || pending.Link.NeedsPostingReview() {
		return nil
	}
	return w.post(ctx, session.Chat, pending, record)
}

func (w *Flusher) post(ctx context.Context, chat chatlinks.Chat, pending chatlinks.Pending, record chatRecord) error {
	if _, native := chat.(chatwire.RootReader); native {
		return w.postNative(ctx, chat, pending, record)
	}
	lines, unfiled, err := w.lines(ctx, pending.Link, record, pending.Items)
	if err != nil || len(pending.Items) == 0 {
		return err
	}
	carried := make([]ids.UUID, 0, len(pending.Items))
	for _, item := range pending.Items {
		carried = append(carried, item.ID)
	}
	// The first filed item names the post, so a retry after a lost answer
	// reuses the same client_msg_id and the chat posts it once. An unfiled item
	// never names it: once reopened, its own post must not repeat that key.
	postID := firstFiled(pending.Items, unfiled)
	if len(lines) == 0 {
		return w.Store.MarkPosted(ctx, pending.Link.ID, postID, "", carried, unfiled)
	}
	posted, err := chat.Post(ctx, pending.Link.ChannelSlug, chatPostText(record, lines, w.Origin).Markdown(), postID.String(), pending.Link.RootID)
	if err != nil {
		return err
	}
	return w.Store.MarkPosted(ctx, pending.Link.ID, postID, posted.ID, carried, unfiled)
}

// firstFiled is the first item that is not unfiled, or the first item when
// every one is.
func firstFiled(items, unfiled []chatlinks.Item) ids.UUID {
	skip := map[ids.UUID]bool{}
	for _, item := range unfiled {
		skip[item.ID] = true
	}
	for _, item := range items {
		if !skip[item.ID] {
			return item.ID
		}
	}
	return items[0].ID
}

// lines renders each item, reading an activity through linkSource. An
// activity the workspace may no longer read is withdrawn instead of shown. One
// no longer filed on the link's record is returned as unfiled.
// This path cannot read who is in the channel, so it cannot judge an email for
// Important changes (materialemail.go) and leaves it to CRM History.
func (w *Flusher) lines(ctx context.Context, link chatlinks.Link, record chatRecord, items []chatlinks.Item) ([]postLine, []chatlinks.Item, error) {
	out := make([]postLine, 0, len(items))
	var unfiled []chatlinks.Item
	seenLines := map[postLine]bool{}
	for _, item := range channelTransitions(items) {
		var shared sharedText
		if item.ActivityID != nil {
			var err error
			if shared, err = w.linkSource(ctx, link, *item.ActivityID); err != nil {
				return nil, nil, err
			}
			if !shared.ok {
				if err := w.Store.Withdraw(ctx, *item.ActivityID); err != nil {
					return nil, nil, err
				}
				continue
			}
			if unfiledSource(item, shared) {
				unfiled = append(unfiled, item)
				continue
			}
		}
		// A link with no view of its audience gets no summary made for it. An
		// email or WhatsApp message is never posted as its text.
		if summarizedOnly(shared) {
			continue
		}
		line := postLine{text: chatItemLine(item, shared)}
		if line.text == "" {
			continue
		}
		if item.ActivityID != nil {
			line.target = w.historyLink(record, *item.ActivityID)
		} else {
			line.target = w.changeLink(record, item)
			if seenLines[line] {
				continue
			}
			seenLines[line] = true
		}
		out = append(out, line)
	}
	return out, unfiled, nil
}

// linkSource reads an activity as sharedActivity does, and whether it is still
// filed on the link's record.
func (w *Flusher) linkSource(ctx context.Context, link chatlinks.Link, id ids.UUID) (sharedText, error) {
	var out sharedText
	err := database.WithTx(ctx, w.Pool, func(tx pgx.Tx) error {
		var err error
		if out, err = sharedActivity(ctx, tx, id); err != nil || !out.ok {
			return err
		}
		out.filed, err = filedOnLink(ctx, tx, link, id)
		return err
	})
	return out, err
}

// refreshCard posts the card once and edits it only when a fact it shows
// changed. A card deleted in the chat is posted again.
func (w *Flusher) refreshCard(ctx context.Context, chat chatlinks.Chat, link chatlinks.Link, record chatRecord) error {
	if link.RootID != "" || link.CardPaused {
		return nil
	}
	text := chatCardText(record, w.Origin, link.Provider)
	fingerprint := chatFingerprint(text.Markdown())
	if link.CardMessageID != "" && fingerprint == link.CardFingerprint {
		return nil
	}
	if link.CardMessageID != "" {
		err := w.updateReviewed(ctx, chat, link, link.CardMessageID, text)
		if err == nil {
			return w.Store.SetCard(ctx, link.ID, link.CardMessageID, fingerprint)
		}
		if !errors.Is(err, dispact.ErrChannelGone) {
			return err
		}
	}
	key := "card:" + link.ID.String() + ":" + fingerprint
	if link.CardGeneration != "" {
		key += ":" + link.CardGeneration
	}
	posted, err := w.postReviewed(ctx, chat, link, text, key, "")
	if err != nil {
		return err
	}
	return w.Store.SetCard(ctx, link.ID, posted.ID, fingerprint)
}

// answerFailure decides what a chat failure does. A refused token parks the
// bot until an admin replaces it. A gone channel pauses the link. A rate limit
// waits, and anything else retries on River's ladder.
func (w *Flusher) answerFailure(ctx context.Context, pending chatlinks.Pending, err error) error {
	var limited *connector.RateLimitedError
	switch {
	// Only a person reviewing the channel clears this, so a retry cannot help;
	// the recorded audience_changed is the whole answer.
	case errors.Is(err, chatlinks.ErrAudienceNeedsReview):
		return nil
	case errors.Is(err, chatlinks.ErrChannelIdentityNeedsReview):
		return w.Store.MarkIdentityNeedsReview(ctx, pending.Link.ID)
	case errors.Is(err, dispact.ErrTokenRejected):
		return capture.StopPollingChannelConnection(ctx, w.Pool, pending.Link.ConnectionID,
			capture.ChannelPollStoppedByBadToken, "the chat refused the bot token")
	case errors.Is(err, dispact.ErrChannelGone), errors.Is(err, dispact.ErrNotMember):
		return w.Store.MarkChannelGone(ctx, pending.Link.ID)
	case errors.As(err, &limited):
		wait := limited.RetryAfter
		if wait <= 0 {
			wait = chatRateLimitWait
		}
		return river.JobSnooze(wait)
	}
	return err
}

// FlushJob is the args of the flush job, which compose declares.
type FlushJob interface {
	river.JobArgs
	Link() ids.UUID
}

// Worker runs the flush job. Bind is compose's one workspace binder, so the
// args' own WorkspaceID is the binding.
type Worker[T FlushJob] struct {
	Flusher *Flusher
}

// Work implements River's worker for the flush.
func (w *Worker[T]) Work(ctx context.Context, job *river.Job[T]) error {
	bound := ctx
	return jobs.FaultContext(bound, w.Flusher.Flush(bound, job.Args.Link()))
}

func (w *Flusher) refreshEnabledCard(ctx context.Context, chat chatlinks.Chat, link chatlinks.Link, record chatRecord) error {
	if link.PostDisabled || link.NeedsPostingReview() {
		return nil
	}
	return w.refreshCard(ctx, chat, link, record)
}

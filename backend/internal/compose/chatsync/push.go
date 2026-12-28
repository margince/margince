// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// The push receiver: Dispact signs a notice when a linked channel has new
// talk, and the notice queues the same chat_pull the sweep queues. A notice
// carries no text, so the pull still reads the history after the link's
// cursor. Each valid notice is marked, and the sweep reads a pushed
// connection hourly instead of every minute (SweepDue).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/webhooks"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The notice rules agreed with Dispact.
const (
	// noticeSkew is how far a notice's timestamp may be off this clock.
	noticeSkew = 5 * time.Minute
	// noticeIDsHeld is how long a webhook-id is refused a second time.
	// Dispact retries a notice for 24 hours under the same id.
	noticeIDsHeld = 24 * time.Hour
	// releaseTimeout bounds giving a failed notice's id back.
	releaseTimeout = 5 * time.Second
)

// The pull cadence. While a connection has had a valid notice within
// PushFresh, the sweep reads it every PushedPullEvery; otherwise every tick.
const (
	PushFresh       = time.Hour
	PushedPullEvery = time.Hour
)

// EventBots answers the live Dispact bot and the secret its notices are
// signed with.
type EventBots interface {
	LiveBotEvents(ctx context.Context, provider string) (capture.LiveBot, string, error)
}

// EventLinks is the slice of the link store a notice acts through.
type EventLinks interface {
	PullLinks(ctx context.Context, connectionID ids.UUID) ([]chatlinks.Link, error)
	MarkChannelGone(ctx context.Context, linkID ids.UUID) error
}

// Replays holds each id once for its time to live; FirstUse is false for an
// id already held, and Release frees one.
type Replays interface {
	FirstUse(ctx context.Context, key string, ttl time.Duration) (bool, error)
	Release(ctx context.Context, key string) error
}

// Marks keeps the last moment under a key; Last answers the zero time when
// none is held.
type Marks interface {
	Mark(ctx context.Context, key string, at time.Time, ttl time.Duration) error
	Last(ctx context.Context, key string) (time.Time, error)
}

// PullEnqueuer queues the chat_pull of one connection. It is unique by its
// args, so ten notices while one pull waits make no second pull.
type PullEnqueuer func(ctx context.Context, connection ids.UUID) error

// Receiver verifies Dispact's notices and acts on them.
type RootNotices interface {
	InvalidateNativeRoot(context.Context, ids.UUID, string, chatwire.RootRef) error
}

type Receiver struct {
	Roots   RootNotices
	Bots    EventBots
	Links   EventLinks
	Replays Replays
	Marks   Marks
	Pull    PullEnqueuer
	Now     func() time.Time
	Log     *slog.Logger
}

// noticeKey is where a connection's last valid notice is marked.
func noticeKey(connection ids.UUID) string { return "chat-notice|" + connection.String() }

// sweepKey is where the sweep marks its last pull of a pushed connection.
func sweepKey(connection ids.UUID) string { return "chat-sweep|" + connection.String() }

// Receive implements chatlinks.EventReceiver. ctx carries the installation's
// workspace, which the session middleware binds on every request. Every
// rejection answers alike, so a stranger cannot learn whether push is set up;
// the log keeps the cause.
func (r *Receiver) Receive(ctx context.Context, d chatlinks.Delivery) (connectorsapi.DispactChannelEventReceipt, error) {
	receipt, err := r.receiveNotice(principal.WithActor(ctx, chatLinksPrincipal), d)
	if errors.Is(err, chatlinks.ErrEventRejected) {
		r.Log.InfoContext(ctx, "chat links: a Dispact notice was rejected", "webhook_id", d.ID, "err", err)
	}
	return receipt, err
}

func (r *Receiver) receiveNotice(ctx context.Context, d chatlinks.Delivery) (connectorsapi.DispactChannelEventReceipt, error) {
	var none connectorsapi.DispactChannelEventReceipt
	bot, secret, err := r.Bots.LiveBotEvents(ctx, chatlinks.ProviderDispact)
	if errors.Is(err, capture.ErrNoConnection) || errors.Is(err, capture.ErrNoEventsSecret) {
		return none, fmt.Errorf("%w: no Dispact bot with an events secret is connected: %w", chatlinks.ErrEventRejected, err)
	}
	if err != nil {
		return none, fmt.Errorf("chat links: reading the events secret: %w", err)
	}
	if err := r.verify(secret, d); err != nil {
		return none, err
	}
	notice, err := parseNotice(d.Body)
	if err != nil {
		return none, err
	}
	isCheck := notice.Type == connectorsapi.DispactChannelEventTypeUrlVerification
	if !isCheck && optional.OrEmpty(notice.WorkspaceId) != bot.TeamID {
		return none, fmt.Errorf("%w: the notice is for another team", chatlinks.ErrEventRejected)
	}
	key := "dispact-notice|" + bot.ConnectionID.String() + "|" + d.ID
	err = r.spend(ctx, key)
	if errors.Is(err, chatlinks.ErrEventReplayed) {
		// Dispact sends an id again only when it saw no 2xx, so the first
		// answer was lost. A 2xx ends its retries; the first take stands.
		if isCheck {
			return connectorsapi.DispactChannelEventReceipt{Challenge: notice.Challenge}, nil
		}
		return connectorsapi.DispactChannelEventReceipt{Status: new(connectorsapi.DispactChannelEventReceiptStatusAlreadyTaken)}, nil
	}
	if err != nil {
		return none, err
	}
	if isCheck {
		return connectorsapi.DispactChannelEventReceipt{Challenge: notice.Challenge}, nil
	}
	receipt, err := r.act(ctx, bot.ConnectionID, notice)
	if err != nil {
		// The notice took no effect, so Dispact's retry under the same id must
		// be taken rather than refused as a replay.
		r.release(ctx, key)
	}
	return receipt, err
}

// parseNotice reads a signed body. It refuses an unknown type, or a notice
// without the fields its type needs. This runs before the id is spent or the
// push is marked fresh.
func parseNotice(body []byte) (connectorsapi.DispactChannelEvent, error) {
	var notice connectorsapi.DispactChannelEvent
	if err := json.Unmarshal(body, &notice); err != nil {
		return notice, fmt.Errorf("%w: %w", chatlinks.ErrEventMalformed, err)
	}
	switch {
	case !notice.Type.Valid():
		return notice, fmt.Errorf("%w: unknown type %q", chatlinks.ErrEventMalformed, notice.Type)
	case notice.Type == connectorsapi.DispactChannelEventTypeUrlVerification:
		if optional.OrEmpty(notice.Challenge) == "" {
			return notice, fmt.Errorf("%w: a URL check with no challenge", chatlinks.ErrEventMalformed)
		}
	case optional.OrEmpty(notice.WorkspaceId) == "" || optional.OrEmpty(notice.ChannelSlug) == "":
		return notice, fmt.Errorf("%w: a notice names its workspace_id and channel_slug", chatlinks.ErrEventMalformed)
	}
	return notice, nil
}

// verify holds the Standard Webhooks rules: a signature made with the secret,
// and a timestamp within noticeSkew of this clock.
func (r *Receiver) verify(secret string, d chatlinks.Delivery) error {
	ts, err := strconv.ParseInt(d.Timestamp, 10, 64)
	if err != nil || d.ID == "" {
		return fmt.Errorf("%w: webhook-id and a unix webhook-timestamp are required", chatlinks.ErrEventRejected)
	}
	if off := r.Now().Sub(time.Unix(ts, 0)).Abs(); off > noticeSkew {
		return fmt.Errorf("%w: the timestamp is %s off", chatlinks.ErrEventRejected, off)
	}
	ok, err := webhooks.Verify(secret, d.ID, ts, d.Body, d.Signature)
	if err != nil {
		return fmt.Errorf("chat links: the sealed events secret cannot sign: %w", err)
	}
	if !ok {
		return fmt.Errorf("%w: no signature matches", chatlinks.ErrEventRejected)
	}
	return nil
}

// spend holds the webhook-id for noticeIDsHeld, so a replayed notice is
// refused. A store that cannot answer refuses the notice, and Dispact retries.
func (r *Receiver) spend(ctx context.Context, key string) error {
	first, err := r.Replays.FirstUse(ctx, key, noticeIDsHeld)
	if err != nil {
		return fmt.Errorf("%w: %w", chatlinks.ErrEventsUnavailable, err)
	}
	if !first {
		return chatlinks.ErrEventReplayed
	}
	return nil
}

// release frees a spent id whose notice failed. A release that fails leaves
// the retry refused, and the hourly sweep pull reads the channel instead. It
// outlives a caller that hung up, within releaseTimeout.
func (r *Receiver) release(ctx context.Context, key string) {
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if err := r.Replays.Release(detached, key); err != nil {
		r.Log.WarnContext(ctx, "chat links: a failed notice's id was not released; its retry will be refused", "err", err)
	}
}

// act marks the notice, then queues the pull or pauses the archived
// channel's link. The mark comes first, so a pull that is running already
// sees it when it ends and runs once more (PullWorker).
func (r *Receiver) act(ctx context.Context, connection ids.UUID, notice connectorsapi.DispactChannelEvent) (connectorsapi.DispactChannelEventReceipt, error) {
	if err := r.Marks.Mark(ctx, noticeKey(connection), r.Now(), PushFresh); err != nil {
		r.Log.WarnContext(ctx, "chat links: the notice was not marked; the sweep keeps reading every minute", "err", err)
	}
	channel := optional.OrEmpty(notice.ChannelId)
	if channel == "" {
		channel = optional.OrEmpty(notice.ChannelSlug)
	}
	_, found, err := r.linkOf(ctx, connection, channel)
	if err != nil {
		return connectorsapi.DispactChannelEventReceipt{}, err
	}
	if !found {
		return receipt(connectorsapi.DispactChannelEventReceiptStatusIgnored), nil
	}
	switch notice.Type {
	case connectorsapi.DispactChannelEventTypeChannelArchived:
		if err := r.pauseArchivedChannel(ctx, connection, channel); err != nil {
			return connectorsapi.DispactChannelEventReceipt{}, err
		}
		return receipt(connectorsapi.DispactChannelEventReceiptStatusLinkPaused), nil
	case connectorsapi.DispactChannelEventTypeMessageCreated, connectorsapi.DispactChannelEventTypeThreadReplied,
		connectorsapi.DispactChannelEventTypeMessageUpdated, connectorsapi.DispactChannelEventTypeMessageDeleted:
		if err := r.invalidateNoticeRoot(ctx, connection, channel, notice); err != nil {
			return connectorsapi.DispactChannelEventReceipt{}, err
		}
		if err := r.Pull(ctx, connection); err != nil {
			return connectorsapi.DispactChannelEventReceipt{}, fmt.Errorf("%w: queueing the pull: %w", chatlinks.ErrEventsUnavailable, err)
		}
		return receipt(connectorsapi.DispactChannelEventReceiptStatusPullQueued), nil
	default:
		return receipt(connectorsapi.DispactChannelEventReceiptStatusIgnored), nil
	}
}

// pauseArchivedChannel marks every link of the connection to the archived channel as gone.
func (r *Receiver) pauseArchivedChannel(ctx context.Context, connection ids.UUID, channel string) error {
	links, err := r.Links.PullLinks(ctx, connection)
	if err != nil {
		return err
	}
	for _, linked := range links {
		if linked.ChannelSlug == channel {
			if err := r.Links.MarkChannelGone(ctx, linked.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// invalidateNoticeRoot invalidates the native thread root a message notice
// names, under the notice's event id or else a fresh revision.
func (r *Receiver) invalidateNoticeRoot(ctx context.Context, connection ids.UUID, channel string, notice connectorsapi.DispactChannelEvent) error {
	if r.Roots == nil || optional.OrEmpty(notice.ChannelId) == "" || optional.OrEmpty(notice.RootMessageId) == "" {
		return nil
	}
	root := chatwire.RootRef{ID: optional.OrEmpty(notice.RootMessageId), Revision: optional.OrEmpty(notice.EventId), Deleted: notice.Type == connectorsapi.DispactChannelEventTypeMessageDeleted && optional.OrEmpty(notice.MessageId) == optional.OrEmpty(notice.RootMessageId)}
	if root.Revision == "" {
		root.Revision = ids.NewV7().String()
	}
	return r.Roots.InvalidateNativeRoot(ctx, connection, channel, root)
}

// linkOf finds the active link of slug among the connection's own links, so
// a notice can only ever reach this bot's channels.
func (r *Receiver) linkOf(ctx context.Context, connection ids.UUID, slug string) (chatlinks.Link, bool, error) {
	links, err := r.Links.PullLinks(ctx, connection)
	if err != nil {
		return chatlinks.Link{}, false, fmt.Errorf("chat links: reading the bot's links: %w", err)
	}
	for _, link := range links {
		if slug != "" && link.ChannelSlug == slug {
			return link, true, nil
		}
	}
	return chatlinks.Link{}, false, nil
}

func receipt(status connectorsapi.DispactChannelEventReceiptStatus) connectorsapi.DispactChannelEventReceipt {
	return connectorsapi.DispactChannelEventReceipt{Status: &status}
}

// SweepDue decides whether chat_pull_sweep reads a connection now. A
// connection with no valid notice within PushFresh is read on every tick. A
// pushed one is read once PushedPullEvery has passed since the sweep last
// read it. A push that stops therefore falls back to polling within PushFresh.
func SweepDue(now, lastNotice, lastSweep time.Time) bool {
	if now.Sub(lastNotice) >= PushFresh {
		return true
	}
	return now.Sub(lastSweep) >= PushedPullEvery
}

// LiveEventBots reads the live bot's events secret through a vault the api
// learns from a later option, so it is read per notice.
type LiveEventBots struct {
	DB    *database.DB
	Vault func() keyvault.Vault
}

// LiveBotEvents implements EventBots.
func (b LiveEventBots) LiveBotEvents(ctx context.Context, provider string) (capture.LiveBot, string, error) {
	vault := b.Vault()
	if vault == nil {
		return capture.LiveBot{}, "", capture.ErrNoEventsSecret
	}
	return capture.NewRegistry(b.DB, nil, nil, vault).LiveBotEvents(ctx, provider)
}

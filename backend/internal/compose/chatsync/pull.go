// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// The chat_pull job: each active link of one bot connection reads its
// channel's history after its cursor. It cuts the talk into episodes and
// judges each closed one in order. A relevant episode is filed as a note; the cursor then
// moves to the episode's last message, so nothing is judged twice. The first
// open episode stops the pull, and the next tick reads it again.

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// pullPages caps the history pages one link reads per tick.
const pullPages = 5

// Puller judges the talk of one bot connection's linked channels.
type Puller struct {
	Reconfirm       ReconfirmationWriter
	NotificationURL string
	Pool            *pgxpool.Pool
	Store           *chatlinks.Store
	Chats           chatlinks.Chats
	Activities      *activities.Store
	// Contacts resolves a chat author's address to a contact, so a restricted or
	// erased subject's talk is left out of the summary.
	Contacts *contacts.Store
	// Lane is the chat_summary lane; nil files nothing.
	Lane ai.Completer
	// Recap is the extension hooks over the recap; the zero value has none.
	Recap RecapHooks
	Now   func() time.Time
	// Zone is where a day ends for the end-of-day rule.
	Zone *time.Location
	Log  *slog.Logger
	// Rbac is the vocabulary a summary's readers are judged under.
	Rbac identity.RbacObjects
}

// Pull reads every active link of the connection. ctx carries the job's
// workspace; the pull acts as the chat engine's system actor. One link's gone
// or archived channel pauses that link and the others go on. The archive is
// read here because its notice may never arrive.
func (p *Puller) Pull(ctx context.Context, connectionID ids.UUID) error {
	ctx = chatJobContext(ctx)
	if p.NotificationURL != "" {
		if err := p.retireChannelWatches(ctx, connectionID); err != nil {
			p.Log.WarnContext(ctx, "channel notification retirement deferred", "connection_id", connectionID, "error", err)
		}
	}

	session, links, err := p.pullSession(ctx, connectionID)
	if errors.Is(err, chatlinks.ErrBotNotConnected) {
		return nil
	}
	if err != nil {
		return err
	}
	if session.ConnectionID != connectionID {
		return nil
	}

	for _, link := range links {
		if watchErr := p.maintainChannelWatch(ctx, session, link); watchErr != nil {
			p.Log.WarnContext(ctx, "channel notification maintenance deferred; polling continues", "link_id", link.ID, "error", watchErr)
		}
		_, err := chatlinks.LinkedChannel(ctx, session.Chat, link)
		reader, native := session.Chat.(chatwire.RootReader)
		switch {
		case err != nil:
		case native:
			err = p.pullNativeLink(ctx, session, link, reader)
		case link.BackfillRequested:
			err = p.backfill(ctx, session, link)
		default:
			err = p.pullLink(ctx, session, link)
		}
		if err == nil {
			continue
		}
		if stop := p.answerFailure(ctx, link, err); errors.Is(stop, errModelDeferred) {
			return nil
		} else if stop != nil {
			return stop
		}
	}
	return p.unreadBackfill(ctx, connectionID, links)
}

func (p *Puller) pullSession(ctx context.Context, connection ids.UUID) (chatlinks.Session, []chatlinks.Link, error) {
	var session chatlinks.Session
	if _, native := p.Chats.(chatlinks.ProviderChats); !native {
		var err error
		session, err = p.Chats.Open(ctx)
		if err != nil {
			return session, nil, err
		}
	}
	links, err := p.Store.PullLinks(ctx, connection)
	if err != nil || len(links) == 0 {
		return session, links, err
	}
	if _, native := p.Chats.(chatlinks.ProviderChats); native {
		session, err = chatlinks.OpenProvider(ctx, p.Chats, links[0].Provider)
	}
	return session, links, err
}

// errPullAgain asks the worker to run the pull once more soon.
var errPullAgain = errors.New("chat pull: a link asking for the talk so far came in during the pull")

// unreadBackfill answers errPullAgain when a link that asks for the talk so far
// was made after this pull read its links. Its own queued pull was then
// folded into this one, which is unique per bot.
func (p *Puller) unreadBackfill(ctx context.Context, connectionID ids.UUID, read []chatlinks.Link) error {
	links, err := p.Store.PullLinks(ctx, connectionID)
	if err != nil {
		return err
	}
	seen := make(map[ids.UUID]bool, len(read))
	for _, link := range read {
		seen[link.ID] = true
	}
	for _, link := range links {
		if link.BackfillRequested && !seen[link.ID] {
			return errPullAgain
		}
	}
	return nil
}

// errModelDeferred stops a pull whose model asked it to wait; the next tick
// tries again from the same cursor.
var errModelDeferred = errors.New("chat pull: the model deferred the call")

// pullLink judges the closed episodes after the link's cursor. Talk from
// before the link was made is never judged here: only a backfill asked for
// at link time reads it.
func (p *Puller) pullLink(ctx context.Context, session chatlinks.Session, link chatlinks.Link) error {
	read, err := readHistory(ctx, session.Chat, link, pullPages, func(m chatwire.Message) bool {
		return judged(m) && postedSinceLink(m, link)
	})
	if err != nil {
		return err
	}
	episodes := groupEpisodes(read.kept, p.Now(), p.Zone)
	cutByPageCap(episodes, read.ended)
	cursor := link.HistoryCursor
	for _, ep := range episodes {
		if !ep.closed {
			return nil
		}
		if err := p.judge(ctx, session, link, ep); errors.Is(err, chatlinks.ErrLinkNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		next := ep.lastSeq()
		if moved, err := p.Store.AdvanceHistory(ctx, link.ID, cursor, next, false); err != nil || !moved {
			return err
		}
		cursor = &next
	}
	if read.highest > seqOf(cursor) {
		_, err = p.Store.AdvanceHistory(ctx, link.ID, cursor, read.highest, false)
	}
	return err
}

// postedSinceLink says whether m was posted once the link existed. Talk from
// before it reaches a record only through the backfill asked for at link time.
func postedSinceLink(m chatwire.Message, link chatlinks.Link) bool {
	return !m.PostedAt.Before(readWindowStart(link, link.CreatedAt))
}

// cutByPageCap reopens the last episode of a read that stopped at the page
// cap, because its talk may go on in the next page. An episode that alone
// fills the whole read is closed instead. Filing it in parts is the only way a
// link moves past one very long day.
func cutByPageCap(episodes []episode, ended bool) {
	switch n := len(episodes); {
	case ended || n == 0:
	case n == 1:
		episodes[0].closed = true
	default:
		episodes[n-1].closed = false
	}
}

// restricted answers which of the author addresses the summary must withhold.
func (p *Puller) restricted(ctx context.Context, emails []string) (map[string]bool, error) {
	return lookupRestricted(ctx, p.Pool, p.Contacts, emails)
}

// judge summarises one closed episode and files it when it matters. An
// episode no model can judge, or whose answer was refused, is passed over.
// The cursor moves on, so a channel never waits for a model.
func (p *Puller) judge(ctx context.Context, session chatlinks.Session, link chatlinks.Link, ep episode) error {
	record, err := readRecord(ctx, p.Pool, link)
	if err != nil {
		return err
	}
	reply, err := summariser{recap: p.Recap, lane: p.Lane, pool: p.Pool, rbac: p.Rbac, restricted: p.restricted}.summarise(ctx, link, record, ep.messages, false)
	switch {
	case errors.Is(err, errNoModel):
		p.Log.InfoContext(ctx, "chat episode passed over", "link", link.ID.String(), "first_seq", ep.firstSeq(), "reason", "no_model")
		return nil
	case errors.Is(err, errUnmatchableAuthor):
		p.Log.InfoContext(ctx, "chat episode passed over", "link", link.ID.String(), "first_seq", ep.firstSeq(), "reason", "restricted_author")
		return nil
	case errors.Is(err, ai.ErrOutputRejected):
		p.Log.WarnContext(ctx, "chat episode passed over", "link", link.ID.String(), "first_seq", ep.firstSeq(), "reason", "answer_rejected")
		return nil
	case err != nil:
		return err
	case !reply.Relevant:
		return nil
	}
	said := talkOf(ep.key(link.ChannelSlug), ep.url(session.Address, link.ChannelSlug), ep.messages)
	_, err = fileNote(principal.WithCorrelationID(ctx, ids.NewV7()),
		filing{reconfirm: p.Reconfirm, pool: p.Pool, store: p.Store, acts: p.Activities, link: link}, said, reply)
	if errors.Is(err, errSummaryKeyTaken) {
		p.Log.WarnContext(ctx, "chat episode passed over", "link", link.ID.String(), "first_seq", ep.firstSeq(), "reason", "key_taken")
		return nil
	}
	return err
}

// answerFailure decides what one link's failure does to the pull. It answers
// nil to go on with the next link. A refused token parks the bot and a rate
// limit or a model deferral stops the pull until the next tick.
func (p *Puller) answerFailure(ctx context.Context, link chatlinks.Link, err error) error {
	var limited *connector.RateLimitedError
	var bare *dispact.StatusError
	switch {
	case errors.Is(err, chatlinks.ErrChannelIdentityNeedsReview):
		return p.Store.MarkIdentityNeedsReview(ctx, link.ID)
	case errors.As(err, &bare):
		// A bare status may come from a proxy in front of the chat, and a paused
		// link is never read again. Only the chat's own answer pauses a link.
		p.Log.WarnContext(ctx, "chat pull: the chat answered a bare status; the link stays active", "link", link.ID.String(), "err", err)
		return nil
	case errors.Is(err, dispact.ErrTokenRejected):
		return capture.StopPollingChannelConnection(ctx, p.Pool, link.ConnectionID,
			capture.ChannelPollStoppedByBadToken, "the chat refused the bot token")
	case errors.Is(err, dispact.ErrChannelGone), errors.Is(err, dispact.ErrNotMember):
		return p.Store.MarkChannelGone(ctx, link.ID)
	case errors.As(err, &limited):
		wait := limited.RetryAfter
		if wait <= 0 {
			wait = chatRateLimitWait
		}
		return river.JobSnooze(wait)
	case ai.IsDeferral(err):
		p.Log.InfoContext(ctx, "chat pull waits for the model", "link", link.ID.String())
		return errModelDeferred
	}
	p.Log.WarnContext(ctx, "chat pull failed for a link", "link", link.ID.String(), "err", err)
	return nil
}

// historyRead is what one pull read of a channel: the messages kept, oldest
// first, and the highest seq seen, kept or not.
type historyRead struct {
	kept    []chatwire.Message
	highest int64
	ended   bool
}

// readHistory reads up to pages pages after the link's cursor.
func readHistory(ctx context.Context, chat chatlinks.Chat, link chatlinks.Link, pages int, keep func(chatwire.Message) bool) (historyRead, error) {
	out := historyRead{highest: seqOf(link.HistoryCursor)}
	after := out.highest
	for range pages {
		page, err := chat.History(ctx, link.ChannelSlug, after, dispact.HistoryPageLimit)
		if err != nil {
			return historyRead{}, err
		}
		for _, m := range page.Messages {
			out.highest = max(out.highest, m.Seq)
			if keep(m) {
				out.kept = append(out.kept, m)
			}
		}
		if page.NextCursor == nil || len(page.Messages) == 0 {
			out.ended = true
			return out, nil
		}
		after = *page.NextCursor
	}
	return out, nil
}

func seqOf(cursor *int64) int64 {
	if cursor == nil {
		return 0
	}
	return *cursor
}

func readWindowStart(link chatlinks.Link, since time.Time) time.Time {
	if link.ReadSince != nil && link.ReadSince.After(since) {
		return *link.ReadSince
	}
	return since
}

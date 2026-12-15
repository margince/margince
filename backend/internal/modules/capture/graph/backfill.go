// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The bounded backfill (ADR-0063): Graph enumerates a mailbox backward from a
// date boundary via /me/messages $filter=receivedDateTime ge. The walk keeps to
// the history folder list (HistoryFolders), and the estimate is the provider's
// @odata.count over the same folders. The page walk uses the same GetMIME and
// capture path as incremental sync, so a message both paths see lands once.

package graph

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"

	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/modules/capture/orderedfetch"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// backfillPageSize bounds one BackfillPage call ($top); the engine commits
// cursor and counters between pages, so this is also the resume granularity.
const backfillPageSize = 100

var _ connector.GapBackfiller = (*Connector)(nil)

// maxBackfillFetchWorkers is Microsoft's limit of concurrent requests per
// mailbox. Live sync and a send need requests of their own, so the built-in
// two leave room for both; a setting may use all four.
const maxBackfillFetchWorkers = 4

// failedInARowEndsPage ends a page whose messages keep failing one after
// another: a run of them is almost always the database, not the messages.
const failedInARowEndsPage = 5

// endsPage reports a failure that belongs to the page, not to one message.
func endsPage(ctx context.Context, err error) bool {
	return ctx.Err() != nil ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, connector.ErrRateLimited) || errors.Is(err, connector.ErrAuthRejected) ||
		errors.Is(err, connector.ErrUnreachable) || errors.Is(err, connector.ErrCursorGone)
}

// faultOf names the message when a fetch got an HTTP answer in the 5xx range.
// That is the one error that can be the message's own, when the provider
// answers for it every time. A transport failure carries no answer and stays
// an outage.
func faultOf(id string, err error) error {
	var pe *connector.ProviderError
	if errors.As(err, &pe) && pe.Status >= 500 && errors.Is(err, connector.ErrUnreachable) {
		return &connector.MessageFaultError{ID: id, Err: err}
	}
	return err
}

// stalledFault says the error is a fetch fault of a message the engine
// asked the page to walk past.
func stalledFault(err error, skipIDs []string) bool {
	var mf *connector.MessageFaultError
	return errors.As(err, &mf) && slices.Contains(skipIDs, mf.ID)
}

// walk answers the page's page size and its walk, tuned by the installation.
func (c *Connector) walk() (pageSize int, walk orderedfetch.Walk[[]byte]) {
	pageSize, workers, lookahead := c.tuning.Resolve(backfillPageSize, backfillWalk.Workers)
	walk = backfillWalk
	walk.Workers = min(workers, maxBackfillFetchWorkers)
	walk.Lookahead = max(lookahead, walk.Workers)
	return pageSize, walk
}

// EstimateBackfill asks the provider how many messages the window holds.
//
// Graph answers an exact `$count` for each folder. It is a floor only when the
// listing of Archive's subfolders stopped short, so some went uncounted.
func (c *Connector) EstimateBackfill(ctx context.Context, auth connector.Auth, after time.Time) (connector.BackfillEstimate, error) {
	st, err := graphconn.Read(connectorName, auth)
	if err != nil {
		return connector.BackfillEstimate{}, err
	}
	return authorized(ctx, c, st, func(refreshed oauthflow.TokenRefresh) (connector.BackfillEstimate, error) {
		folders, partial, err := c.historyFolderRefs(ctx, refreshed.AccessToken)
		if err != nil {
			return connector.BackfillEstimate{}, err
		}
		est := connector.BackfillEstimate{Floor: partial}
		for _, folder := range folders {
			count, err := c.api.CountAfter(ctx, refreshed.AccessToken, after, folder.ID)
			if err != nil {
				return connector.BackfillEstimate{}, err
			}
			est.Messages += count
			est.Folders = append(est.Folders, connector.FolderCount{Name: folderLabel(folder.Name), Count: count})
		}
		return est, nil
	})
}

// BackfillPage pulls one page of the window, oldest-boundary inclusive,
// through the same capture path as incremental sync. The page token is the
// provider's own @odata.nextLink (the client refuses one that points off the
// Graph API).
func (c *Connector) BackfillPage(ctx context.Context, auth connector.Auth, after time.Time, pageToken string, sink connector.Sink) (connector.BackfillPageResult, error) {
	return c.readPage(ctx, auth, func(ctx context.Context, access, token string, size int) ([]MessageRef, string, error) {
		return c.api.ListAfter(ctx, access, after, token, size)
	}, pageToken, sink)
}

// BackfillGapPage pulls one page of the mail received from after up to before,
// through the same walk as BackfillPage.
func (c *Connector) BackfillGapPage(
	ctx context.Context, auth connector.Auth, after, before time.Time, pageToken string, sink connector.Sink,
) (connector.BackfillPageResult, error) {
	return c.readPage(ctx, auth, func(ctx context.Context, access, token string, size int) ([]MessageRef, string, error) {
		return c.api.ListBetween(ctx, access, after, before, token, size)
	}, pageToken, sink)
}

// pageLister lists one page of what a run reads.
type pageLister func(ctx context.Context, access, pageToken string, pageSize int) ([]MessageRef, string, error)

func (c *Connector) readPage(
	ctx context.Context, auth connector.Auth, list pageLister, pageToken string, sink connector.Sink,
) (connector.BackfillPageResult, error) {
	st, err := graphconn.Read(connectorName, auth)
	if err != nil {
		return connector.BackfillPageResult{}, err
	}
	return authorized(ctx, c, st, func(refreshed oauthflow.TokenRefresh) (connector.BackfillPageResult, error) {
		return c.backfillPageWith(ctx, refreshed.AccessToken, st.Owner, list, pageToken, sink)
	})
}

// backfillPageWith is one page of list under one access token.
func (c *Connector) backfillPageWith(
	ctx context.Context, access, owner string, list pageLister, pageToken string, sink connector.Sink,
) (connector.BackfillPageResult, error) {
	// The listing spans the whole mailbox, so the page resolves the history
	// folders' opaque ids first and steps over mail filed anywhere else. Sent
	// Items is also the proof the owner sent a message. Without it the page
	// would store its mail as unattested for good, so a failure stops the page.
	folders, err := c.historyFolderIDs(ctx, access, owner)
	if err != nil {
		return connector.BackfillPageResult{}, err
	}
	if folders, err = c.withoutMovedPicks(ctx, access, folders); err != nil {
		return connector.BackfillPageResult{}, err
	}
	pageSize, walk := c.walk()
	skipIDs := connector.BackfillSkipFrom(ctx)
	walk.Halts = func(err error) bool { return !errors.Is(err, connector.ErrSkip) && !stalledFault(err, skipIDs) }
	msgs, next, err := list(ctx, access, pageToken, pageSize)
	if err != nil {
		return connector.BackfillPageResult{}, err
	}
	res := connector.BackfillPageResult{NextToken: next}
	// The engine hears the tally per message. Scanned counts messages walked so
	// far, because a page that dies mid-walk is retried from its committed
	// token. Mail outside the history folders is not counted, as in the estimate.
	progress := connector.BackfillProgressFrom(ctx)
	var walked []MessageRef
	failedInRow := 0
	for _, msg := range msgs {
		if _, synced := folders[msg.ParentFolderID]; synced {
			walked = append(walked, msg)
		}
	}
	err = walk.InOrder(ctx, len(walked),
		func(ctx context.Context, i int) ([]byte, error) {
			// Through the folder the listing found it in, so a message moved to
			// Junk Email since is refused by Graph instead of read.
			raw, err := c.api.GetMIME(ctx, access, walked[i].ParentFolderID, walked[i].ID)
			return raw, faultOf(walked[i].ID, err)
		},
		func(i int, raw []byte, err error) error {
			msg := walked[i]
			captured, err := c.backfillOne(ctx, raw, err, msg, sink, owner, folders[msg.ParentFolderID] == folderSent)
			switch {
			case err == nil:
				failedInRow = 0
			case endsPage(ctx, err) && (ctx.Err() != nil || !stalledFault(err, skipIDs)):
				return err
			default:
				// One message the capture refuses is walked past and counted;
				// a run of them ends the page, as in the Gmail walk.
				failedInRow++
				if failedInRow >= failedInARowEndsPage {
					return err
				}
				res.Failed++
				slog.WarnContext(ctx, "graph: backfill walked past a message it could not capture",
					"message", msg.ID, "error_class", "internal", "err", err)
			}
			res.Scanned++
			if captured {
				res.Captured++
			} else if err == nil {
				res.Skipped++
			}
			progress.Observed(ctx, res.Scanned, res.Captured, res.Skipped+res.Failed)
			return nil
		})
	if err != nil {
		return connector.BackfillPageResult{}, err
	}
	return res, nil
}

// historyFolderList is the standing folders plus the installation's extras.
// A pick replaces the extras, so the preview and the walk read what was ticked.
func (c *Connector) historyFolderList(ctx context.Context) []string {
	if len(connector.BackfillFoldersFrom(ctx)) > 0 {
		return syncedFolders[:]
	}
	if c.historyFolders == nil {
		return HistoryFolders(nil)
	}
	return c.historyFolders
}

// historyFolderRefs lists the folders the preview counts and the walk reads, in
// history order, each as its opaque id and its well-known name. Archive's
// subfolders follow it under their path, because Graph files a message in the
// subfolder, not in Archive. An extra folder the mailbox lacks is left out.
// A missing synced folder stops the page, since Sent Items proves the owner sent mail.
// Its bool says the subfolder listing stopped short, so some went unlisted.
func (c *Connector) historyFolderRefs(ctx context.Context, access string) ([]connector.NamedContainer, bool, error) {
	var out []connector.NamedContainer
	partial := false
	for _, folder := range c.historyFolderList(ctx) {
		id, err := c.api.FolderID(ctx, access, folder)
		if errors.Is(err, errFolderAbsent) && !slices.Contains(syncedFolders[:], folder) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		out = append(out, connector.NamedContainer{ID: id, Name: folder})
		if folder != FolderArchive {
			continue
		}
		children, cut, err := c.api.ListChildFolders(ctx, access, id)
		if err != nil {
			return nil, false, err
		}
		partial = partial || cut
		for _, child := range children {
			out = append(out, connector.NamedContainer{ID: child.ID, Name: FolderArchive + "/" + child.Name})
		}
	}
	picked, err := c.pickedRefs(ctx, access)
	return append(out, picked...), partial, err
}

// pickedLabel prefixes a picked folder's path so no folder name can pass for
// a well-known one: Sent Items attests that the owner sent a message.
const pickedLabel = "folder:"

// pickedRefs looks each picked folder up again, as it may have moved since the
// preview. One deleted since, or moved under an excluded folder, is walked past
// with a warning; the rest holds.
func (c *Connector) pickedRefs(ctx context.Context, access string) ([]connector.NamedContainer, error) {
	var out []connector.NamedContainer
	for _, picked := range connector.BackfillFoldersFrom(ctx) {
		id, err := c.api.FolderID(ctx, access, picked.ID)
		if errors.Is(err, errFolderAbsent) {
			slog.WarnContext(ctx, "graph: a picked history folder no longer exists", "folder", picked.Path)
			continue
		}
		if err != nil {
			return nil, err
		}
		moved, err := c.underExcluded(ctx, access, id)
		if err != nil {
			return nil, err
		}
		if moved {
			slog.WarnContext(ctx, "graph: a picked history folder now sits under an excluded folder", "folder", picked.Path)
			continue
		}
		out = append(out, connector.NamedContainer{ID: id, Name: pickedLabel + picked.Path})
	}
	return out, nil
}

// folderLabel is what the preview calls a folder: the well-known names read as
// the owner knows them, and a subfolder keeps its path.
func folderLabel(name string) string {
	switch name {
	case folderInbox:
		return "Inbox"
	case folderSent:
		return "Sent Items"
	}
	if path, ok := strings.CutPrefix(name, pickedLabel); ok {
		return path
	}
	if rest, ok := strings.CutPrefix(name, FolderArchive); ok {
		return "Archive" + rest
	}
	return name
}

// folderListingBudget bounds a listing no single caller owns, so a stalled
// Graph call cannot hold every waiter of the mailbox.
const folderListingBudget = 2 * time.Minute

// subtreeTTL bounds how long a page reuses a mailbox's resolved folders. It
// outlasts an import's pages and still picks up a folder made since.
const subtreeTTL = 15 * time.Minute

// subtreeCache holds the resolved history folders of each mailbox. The lock
// guards only the map; a listing runs outside it, one at a time per mailbox.
type subtreeCache struct {
	mu     sync.Mutex
	by     map[string]cachedSubtree
	flight singleflight.Group
}

type cachedSubtree struct {
	ids map[string]string
	at  time.Time
}

// errFoldersIncomplete stops a page whose folder listing ran out of budget, so
// the import never finishes without the messages of the folders it missed.
var errFoldersIncomplete = errors.New("graph: the Archive subfolder listing is incomplete")

// historyFolderIDs maps each history folder's opaque id to its name, resolved
// once per mailbox for subtreeTTL. An incomplete listing is an error and is not
// kept.
func (c *Connector) historyFolderIDs(ctx context.Context, access, owner string) (map[string]string, error) {
	cache := c.subtrees
	if cache == nil {
		cache = &subtreeCache{}
	}
	if ids, ok := cache.fresh(owner, c.now()); ok {
		return ids, nil
	}
	v, err, _ := cache.flight.Do(owner, func() (any, error) {
		// A caller that waited out a finished listing finds it kept here.
		if ids, ok := cache.fresh(owner, c.now()); ok {
			return ids, nil
		}
		// Waiters share this listing, so one caller's cancel must not fail them.
		listCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), folderListingBudget)
		defer stop()
		list, partial, err := c.historyFolderRefs(listCtx, access)
		if err != nil {
			return nil, err
		}
		if partial {
			return nil, errFoldersIncomplete
		}
		out := make(map[string]string, len(list))
		for _, folder := range list {
			out[folder.ID] = folder.Name
		}
		cache.store(owner, out, c.now())
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(map[string]string), nil //nolint:forcetypeassert // Do returns what the func above returned
}

func (s *subtreeCache) fresh(owner string, now time.Time) (map[string]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hit, ok := s.by[owner]
	return hit.ids, ok && now.Sub(hit.at) < subtreeTTL
}

// store keeps the result and drops every expired entry, so the map stays bounded.
func (s *subtreeCache) store(owner string, ids map[string]string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.by == nil {
		s.by = map[string]cachedSubtree{}
	}
	for k, v := range s.by {
		if now.Sub(v.at) >= subtreeTTL {
			delete(s.by, k)
		}
	}
	s.by[owner] = cachedSubtree{ids: ids, at: now}
}

// backfillOne settles one listed message from its fetched MIME. Its bool is the
// page's tally: captured, or skipped for an ordinary reason a message yields no
// row.
func (c *Connector) backfillOne(ctx context.Context, raw []byte, fetchErr error, msg MessageRef, sink connector.Sink, owner string, sentByOwner bool) (bool, error) {
	if errors.Is(fetchErr, connector.ErrSkip) {
		// A message the provider refuses to hand over: deleted between the
		// listing and the fetch, or an oversized MIME blob that truncated
		// would not be honest evidence. Both are per-message drops, counted
		// and stepped over the same way the incremental pull does —
		// returning either here would fail the page, and the engine would
		// retry from its committed token straight back onto the same
		// message, forever.
		return false, nil
	}
	if fetchErr != nil {
		// Stop the page without advancing, so a retry resumes from the
		// committed token. Whether there IS a retry is the engine's call on
		// the class this error carries: a rate limit or an unreachable
		// provider is waited out, anything else ends the run.
		return false, fetchErr
	}
	return captureOne(ctx, raw, sink, c.bounces, owner, msg.ParentFolderID, msg.ID, sentByOwner, msg.ReceivedAt)
}

// backfillWalk fetches a few messages of a page at once and captures them in
// the page's order. Microsoft allows four concurrent requests per mailbox. Two
// leave one for live sync and one for a send. A fetch reserves twice the MIME cap, since
// reading grows its buffer past what it keeps, from a budget every walk in the
// process shares.
var backfillWalk = orderedfetch.Walk[[]byte]{
	Workers: 2, Lookahead: 4,
	Budget: semaphore.NewWeighted(8 * 2 * maxMIMELen), Reserve: 2 * maxMIMELen,
	Retained: func(raw []byte) int64 { return int64(cap(raw)) },
	// Every fetch error but a refused message ends the page (backfillOne).
	// So none is worth the rest of the look-ahead, a rate limit least of all.
	Halts: func(err error) bool { return !errors.Is(err, connector.ErrSkip) },
}

func (a *httpAPI) ListAfter(ctx context.Context, accessToken string, after time.Time, pageToken string, pageSize int) ([]MessageRef, string, error) {
	return a.listFiltered(ctx, accessToken, receivedAfterFilter(after), pageToken, pageSize)
}

func (a *httpAPI) ListBetween(ctx context.Context, accessToken string, after, before time.Time, pageToken string, pageSize int) ([]MessageRef, string, error) {
	return a.listFiltered(ctx, accessToken, receivedBetweenFilter(after, before), pageToken, pageSize)
}

// listFiltered pages /messages under filter. A nextLink already carries it.
func (a *httpAPI) listFiltered(ctx context.Context, accessToken, filter, pageToken string, pageSize int) ([]MessageRef, string, error) {
	u := pageToken
	if u == "" {
		q := url.Values{
			paramFilter: {filter},
			paramSelect: {"id,parentFolderId,receivedDateTime"},
			paramTop:    {strconv.Itoa(a.pageSize(pageSize))},
		}
		u = a.root() + "/messages?" + q.Encode()
	} else if err := a.sameMailbox(u); err != nil {
		return nil, "", err
	}
	var out struct {
		Value []struct {
			ID             string    `json:"id"`
			ParentFolderID string    `json:"parentFolderId"`   //nolint:tagliatelle // Microsoft's wire format; must match to decode
			ReceivedAt     time.Time `json:"receivedDateTime"` //nolint:tagliatelle // Microsoft's wire format; must match to decode
		} `json:"value"`
		NextLink string `json:"@odata.nextLink"` //nolint:tagliatelle // Microsoft's wire format; must match to decode
	}
	if _, err := a.get(ctx, accessToken, u, nil, &out); err != nil {
		return nil, "", err
	}
	msgs := make([]MessageRef, 0, len(out.Value))
	for _, m := range out.Value {
		if m.ParentFolderID == "" {
			// Every Graph message lives in a folder, so a listed one naming none
			// is a truncated answer. A guess either way is wrong. Attested, an
			// empty id would match an unresolved folder. Unattested, its natural
			// key would discard for good evidence the owner did produce.
			return nil, "", fmt.Errorf("graph: message %s listed without a parent folder: %w", m.ID, ErrUnreachable)
		}
		msgs = append(msgs, MessageRef{ID: m.ID, ParentFolderID: m.ParentFolderID, ReceivedAt: m.ReceivedAt.UTC()})
	}
	return msgs, out.NextLink, nil
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The bounded backfill (ADR-0063): Gmail enumerates a mailbox backward from
// a date boundary via messages.list q=after:. The estimate is the provider's
// resultSizeEstimate — an estimate by name and by nature; the page walk uses
// the same GetRaw + capture discipline as incremental sync, so a message the
// two paths both see lands once (the capture key dedupes).

package gmail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/capturemetrics"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// backfillPageSize bounds one provider listing; checkpoints retain its remaining ids.
const backfillPageSize = 100

// MaxBackfillPageSize is Gmail's ceiling for one listing, and so the largest
// page a setting may ask for. A saved cursor is checked against it, not the
// current page size, so lowering the size never strands a run in flight.
const MaxBackfillPageSize = 500

var (
	_ connector.Backfiller    = (*Connector)(nil)
	_ connector.GapBackfiller = (*Connector)(nil)
)

// afterQuery renders Gmail's after: operator. Gmail treats the date in the
// mailbox's own timezone and the operator is inclusive-day; the window
// boundary is a product parameter measured in months, so day-grain slack is
// noise.
func afterQuery(after time.Time) string {
	return "after:" + after.Format("2006/01/02")
}

// gapQuery bounds a listing to a span in whole seconds, widened outward so the
// span's fractional edges are inside it. Gmail reads epoch seconds as instants,
// where a date would shift by the mailbox's timezone.
func gapQuery(after, before time.Time) string {
	end := before.Truncate(time.Second)
	if end.Before(before) {
		end = end.Add(time.Second)
	}
	return fmt.Sprintf("after:%d before:%d", after.Unix(), end.Unix())
}

// EstimateBackfill asks the provider how many messages the window holds, and
// whether that number is the total or a floor.
func (c *Connector) EstimateBackfill(ctx context.Context, auth connector.Auth, after time.Time) (connector.BackfillEstimate, error) {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return connector.BackfillEstimate{}, fmt.Errorf("gmail: malformed auth state: %w", err)
	}
	return authorized(ctx, c, st, func(ctx context.Context, access string) (connector.BackfillEstimate, error) {
		count, floor, err := c.api.EstimateAfter(ctx, access, afterQuery(after))
		if err != nil {
			return connector.BackfillEstimate{}, err
		}
		return connector.BackfillEstimate{Messages: count, Floor: floor}, nil
	})
}

// BackfillPage pulls one page of the window, oldest-boundary inclusive,
// through the same capture path as incremental sync.
func (c *Connector) BackfillPage(ctx context.Context, auth connector.Auth, after time.Time, pageToken string, sink connector.Sink) (connector.BackfillPageResult, error) {
	return c.queryPage(ctx, auth, afterQuery(after), pageToken, sink)
}

// BackfillGapPage pulls one page of the mail received from after up to before,
// through the same walk as BackfillPage.
func (c *Connector) BackfillGapPage(
	ctx context.Context, auth connector.Auth, after, before time.Time, pageToken string, sink connector.Sink,
) (connector.BackfillPageResult, error) {
	return c.queryPage(ctx, auth, gapQuery(after, before), pageToken, sink)
}

func (c *Connector) queryPage(
	ctx context.Context, auth connector.Auth, query, pageToken string, sink connector.Sink,
) (connector.BackfillPageResult, error) {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return connector.BackfillPageResult{}, fmt.Errorf("gmail: malformed auth state: %w", err)
	}
	return authorized(ctx, c, st, func(ctx context.Context, access string) (connector.BackfillPageResult, error) {
		return c.backfillPageWith(ctx, access, st.Owner, query, pageToken, sink)
	})
}

// backfillPageWith is one page of the query's listing under one access token.
//
// It walks the page in two passes, fetching a few messages at once and settling
// them in the page's order (backfillpool.go). The first reads headers only, and
// asks the Sink whether it would keep the message out anyway. The second
// downloads and captures only what may be kept.
func (c *Connector) backfillPageWith(
	ctx context.Context, access, owner, query, pageToken string, sink connector.Sink,
) (connector.BackfillPageResult, error) {
	gate := &rateGate{}
	page, err := c.listHistoryPage(ctx, access, query, pageToken, gate)
	if err != nil {
		return connector.BackfillPageResult{}, err
	}
	w := &pageWalk{
		c: c, ctx: ctx, access: access, owner: owner, sink: sink, gate: gate,
		ids: page.IDs, settled: make(map[string]bool), progress: connector.BackfillProgressFrom(ctx),
		res: connector.BackfillPageResult{NextToken: *page.Next, Scanned: len(page.IDs)},
	}
	if err := w.saveCheckpoint(ctx); err != nil {
		return connector.BackfillPageResult{}, err
	}
	if err := w.walk(); err != nil {
		if w.failedInRow == 0 {
			err = errors.Join(err, w.saveCheckpoint(ctx))
		}
		return connector.BackfillPageResult{}, err
	}
	if err := w.saveCheckpoint(ctx); err != nil {
		return connector.BackfillPageResult{}, err
	}
	return w.res, nil
}

// pageWalk is one page's walk and its tally.
type pageWalk struct {
	c        *Connector
	ctx      context.Context //nolint:containedctx // one page's walk, created and finished inside BackfillPage
	access   string
	owner    string
	sink     connector.Sink
	gate     *rateGate
	ids      []string
	settled  map[string]bool
	progress connector.BackfillReporter
	res      connector.BackfillPageResult

	savedAt     int
	finished    int
	failedInRow int
}

// walk runs both passes.
func (w *pageWalk) walk() error {
	keep := w.ids
	if judge, ok := w.sink.(connector.PreStoreJudge); ok {
		if headers, ok := w.c.api.(HeaderFetcher); ok {
			var err error
			if keep, err = w.judgeWhereItPays(headers, judge); err != nil {
				return err
			}
		}
	}
	return inOrder(w.ctx, w.c.tuning, len(keep),
		func(ctx context.Context, i int) (Message, error) {
			return w.getRaw(ctx, keep[i])
		},
		func(i int, msg Message, err error) error {
			msgCtx, message := capturemetrics.BeginMessage(w.ctx)
			if errors.Is(err, ErrMessageGone) {
				// Deleted or moved since this page was listed — nothing to fetch.
				// A routine 404 across a months-long window must not stall the run.
				return w.settleMessage(message, keep[i], false, nil)
			}
			if err != nil {
				return w.settleMessage(message, keep[i], false, err)
			}
			captured, err := captureOne(msgCtx, msg, w.sink, w.c.bounces, w.owner)
			return w.settleMessage(message, keep[i], captured, err)
		}, w.c.rawMemory, rawFetchReservation)
}

// judgeHeaders reads every message's headers and answers the ids that still
// need a full download. A message whose headers settle it — gone, a draft,
// spam, or kept out by the Sink's own gates — is counted here and not fetched.
// Anything the headers cannot settle the same way the full message would is
// downloaded in full and judged there, as before.
func (w *pageWalk) judgeHeaders(headers HeaderFetcher, judge connector.PreStoreJudge, ids []string) ([]string, error) {
	keep := make([]string, 0, len(ids))
	err := inOrder(w.ctx, w.c.tuning, len(ids),
		func(ctx context.Context, i int) (Message, error) {
			return w.getHeaders(ctx, headers, ids[i])
		},
		func(i int, msg Message, err error) error {
			id := ids[i]
			msgCtx, message := capturemetrics.BeginMessage(w.ctx)
			if errors.Is(err, ErrMessageGone) {
				return w.settleMessage(message, id, false, nil)
			}
			if err != nil {
				if endsPage(w.ctx, err) {
					return w.settleMessage(message, id, false, err)
				}
				keep = append(keep, id)
				return nil
			}
			drop, err := dropFromHeaders(msgCtx, msg, judge, w.owner)
			if w.ctx.Err() != nil {
				return w.ctx.Err()
			}
			if err != nil || !drop {
				// Not settled by its headers: the full download judges it, and a
				// fault here costs only the download this pass would have saved.
				keep = append(keep, id)
				return nil //nolint:nilerr // the full path decides and reports for itself
			}
			return w.settleMessage(message, id, false, nil)
		}, w.c.rawMemory, headerFetchReservation)
	return keep, err
}

// headerSample is how many of a page's messages the header pass judges before
// it decides whether judging the rest is worth the quota.
const headerSample = 10

// judgeWhereItPays runs the header pass on a sample of the page. It runs it on
// the rest only when the sample dropped enough to pay for it. Each header read
// costs quota whether or not it saves a download, and that quota bounds an
// import. The same gates judge every message: one the header pass keeps is
// judged in full when it is stored.
func (w *pageWalk) judgeWhereItPays(headers HeaderFetcher, judge connector.PreStoreJudge) ([]string, error) {
	sample := w.ids[:min(headerSample, len(w.ids))]
	kept, err := w.judgeHeaders(headers, judge, sample)
	if err != nil {
		return nil, err
	}
	rest := w.ids[len(sample):]
	if !headerPassPays(len(sample), len(sample)-len(kept)) {
		return append(kept, rest...), nil
	}
	restKept, err := w.judgeHeaders(headers, judge, rest)
	return append(kept, restKept...), err
}

// headerPassPays is whether reading headers for every message costs less quota
// than the downloads its drops save, at the rate the sample dropped.
func headerPassPays(judged, dropped int) bool {
	header := getQuotaCost("/messages/id", url.Values{paramFormat: {formatMetadata}})
	raw := getQuotaCost("/messages/id", url.Values{paramFormat: {formatRaw}})
	return dropped*raw > judged*header
}

// dropFromHeaders answers whether a message can be skipped on its headers
// alone. It applies exactly the checks captureOne applies before storing, in
// the same order, and drops only where those checks drop without needing the
// body: a draft or spam label, or the Sink's pre-store gates. A message the
// skip rules would drop is NOT dropped here, because that path also records a
// bounce from the full message; it is downloaded and judged in full.
func dropFromHeaders(ctx context.Context, fetched Message, judge connector.PreStoreJudge, owner string) (bool, error) {
	if refusedUnread(fetched) {
		return true, nil
	}
	msg, err := mailmap.Parse(fetched.RFC822, owner)
	if err != nil {
		return false, nil //nolint:nilerr // the full download parses it again and decides
	}
	if unsentOwnMail(fetched, msg) {
		return true, nil
	}
	if _, drop := msg.SkipReason(); drop {
		return false, nil
	}
	rec := msg.AttestSentByOwner(fetched.FiledAsSent).ToRecord(connectorName, nil)
	rec.Containers = labelContainers(fetched.Labels)
	rec.ProviderReceivedAt = fetched.ReceivedAt
	return judge.DropBeforeStore(ctx, rec)
}

// settle counts one finished message. A failure that ends the page is
// returned; a failure of this message alone is counted as failed and walked
// past, unless too many fail in a row.
func (w *pageWalk) settle(id string, captured bool, err error) error {
	switch {
	case err == nil && captured:
		w.res.Captured++
		w.failedInRow = 0
	case err == nil:
		w.res.Skipped++
		w.failedInRow = 0
	case endsPage(w.ctx, err):
		return err
	default:
		if w.failedInRow == 0 {
			if checkpointErr := w.saveCheckpoint(w.ctx); checkpointErr != nil {
				return checkpointErr
			}
		}
		w.failedInRow++
		if w.failedInRow >= failedInARowEndsPage {
			return err
		}
		w.res.Failed++
		slog.WarnContext(w.ctx, "gmail: backfill walked past a message it could not capture",
			"message", id, "error_class", "internal", "err", err)
	}
	w.finished++
	w.settled[id] = true
	if w.failedInRow == 0 && w.finished-w.savedAt >= checkpointEvery {
		if err := w.saveCheckpoint(w.ctx); err != nil {
			return err
		}
	}
	// The live tally has no failed column: a failed message shows as skipped
	// until the page commits, and the commit files it under failed.
	w.progress.Observed(w.ctx, w.finished, w.res.Captured, w.res.Skipped+w.res.Failed)
	return nil
}

// paramFormat names the message format a get asks for; the two this connector
// sends are a header read and the full raw message.
const (
	paramFormat    = "format"
	formatMetadata = "metadata"
	formatRaw      = "RAW"
)

// paramMaxResults is Gmail's page-size query parameter.
const paramMaxResults = "maxResults"

const (
	// estimatePageSize is Gmail's max ids per messages.list page.
	estimatePageSize = 500
	// estimateMaxPages bounds the count so a very large mailbox cannot turn a
	// preview into a long scan: up to 500 × 40 = 20,000 messages are counted
	// exactly; beyond that the returned number is a FLOOR.
	//
	// Honest-but-low is a stated property now rather than an apology: the cap
	// is reported alongside the count, so a surface says "at least 20,000"
	// instead of a precise-looking number that is short by multiples. Raising
	// the cap was the other way out and buys the wrong thing — two hundred
	// provider calls inside a preview a human is waiting on, worst on exactly
	// the busy mailboxes where it binds — while what the consent argument
	// needs is knowing WHAT will be read, not counting it.
	estimateMaxPages = 40
)

// EstimateAfter counts the messages matching the query by paging their ids —
// metadata only, no bodies — up to a page cap. Gmail's own resultSizeEstimate
// is notoriously unreliable (off by multiples: a 1,300-message window can read
// as ~200), which is exactly the "made-up number" a user distrusts; an exact
// id count is a few cheap calls and honest. The count also feeds the spend
// preview, so its accuracy is a consent property, not just cosmetics.
func (a *httpAPI) EstimateAfter(ctx context.Context, accessToken, query string) (count int, floor bool, err error) {
	total, pageToken := 0, ""
	for range estimateMaxPages {
		ids, next, err := a.ListAfter(ctx, accessToken, query, pageToken, estimatePageSize)
		if err != nil {
			return 0, false, err
		}
		total += len(ids)
		if next == "" {
			return total, false, nil
		}
		pageToken = next
	}
	// The cap bound on a very large mailbox: the window holds at least this
	// many and the rest was not counted. Said rather than left to look exact —
	// the live meter is the source of truth once the import runs.
	return total, true, nil
}

// ListAfter returns one page of message ids matching the query.
func (a *httpAPI) ListAfter(ctx context.Context, accessToken, query, pageToken string, pageSize int) ([]string, string, error) {
	var out struct {
		Messages boundedJSONList[struct {
			ID string `json:"id"`
		}] `json:"messages"`
		NextPageToken string `json:"nextPageToken"` //nolint:tagliatelle // Google names this field
	}
	q := url.Values{"q": {query}, paramMaxResults: {strconv.Itoa(pageSize)}, includeSpamTrash: {"false"}}
	if pageToken != "" {
		q.Set("pageToken", pageToken)
	}
	if status, err := a.get(ctx, accessToken, "/messages", q, &out, maxJSONResponseBytes); err != nil {
		if pageTokenRejected(status, pageToken, err) {
			return nil, "", ErrPageTokenRejected
		}
		return nil, "", err
	}
	ids := make([]string, 0, len(out.Messages))
	for _, m := range out.Messages {
		ids = append(ids, m.ID)
	}
	return ids, out.NextPageToken, nil
}

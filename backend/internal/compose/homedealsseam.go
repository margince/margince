// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The deal rows of GET /home/deals. One transaction, joined to the read's
// snapshot, and a fixed number of statements however many deals the reader
// owns. The stored standing is read through its one reader, which checks every
// cited record against the actual reader.

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/briefs"
	"github.com/margince/margince/backend/internal/compose/capturehealth"
	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/mailcoverage"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// homeOptionalBudget is how long one statement of an optional part may run.
const homeOptionalBudget = 4 * time.Second

// homeDealSource binds Home's deal rows to the modules that own the facts.
type homeDealSource struct {
	pool     *pgxpool.Pool
	deals    *deals.Store
	stored   *dealstatus.StoredStandings
	coverage mailcoverage.Reader
	names    attentionNames
	now      func() time.Time
}

var _ attention.HomeDealSource = homeDealSource{}

func newHomeDealSource(pool *pgxpool.Pool, now func() time.Time) homeDealSource {
	db := InstallationDB(pool)
	dealStore := deals.NewStore(db, DealsInstallation())
	return homeDealSource{
		pool: pool, deals: dealStore,
		// Reading takes neither the rules nor the owner's seat, only the store.
		stored:   dealstatus.NewStoredStandings(nil, dealStore, nil),
		coverage: capturehealth.MailCoverage(db), names: newAttentionNames(db), now: now,
	}
}

// homeFacts is everything the rows are built from, read before any row is made.
type homeFacts struct {
	mailCovered   bool
	refresh       *briefapi.HomeDealsRefreshState
	noPublication bool
	priorities    attention.HomePriorities
	progress      *[]briefapi.HomeMilestone
	reader        ids.UUID
	now           time.Time
	loc           *time.Location
	// zones are the deal owners' zones. A deal's standing is reckoned in its
	// owner's day for every reader. loc is the reader's own.
	zones    dealstatus.DealZones
	language string
	deals    []deals.HomeDeal
	stored   map[ids.UUID]dealstatus.StoredRead
	sources  map[ids.UUID]activities.HomeSource
	// withheld is when the source a standing rests on happened, by deal, when
	// the reader may not open it. Nil when that read failed.
	withheld map[ids.UUID]time.Time
	// asked is the colleague with an open review of a deal's hidden mail, by deal.
	asked    map[ids.UUID]activities.HomeHolder
	contacts map[ids.UUID]contacts.HomeContact
	guards   map[ids.UUID]consent.ChannelGuards
	touches  map[ids.UUID]commonapi.Activity
	// lastExchange is when the newest call, mail or meeting happened on each
	// deal, by anyone and in either direction. Nil when that read failed.
	lastExchange map[ids.UUID]time.Time
	users        map[ids.UUID]string
	brief        *time.Time
	// sent is the last morning email the relay accepted, with the advice it
	// named for each deal. Nil when there was none.
	sent *briefs.SubmittedMail
	// marks are the reader's set-asides by deal, which hold a "Not right".
	marks    map[ids.UUID]dealstatus.SetAsideMark
	reviewed bool
	partial  bool
}

// HomeDeals reads every open deal the reader owns or whose account they own.
func (h homeDealSource) HomeDeals(ctx context.Context) (attention.HomeDealsRead, error) {
	return h.readerDeals(ctx, nil)
}

func (h homeDealSource) readerDeals(ctx context.Context, only []ids.UUID) (attention.HomeDealsRead, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return attention.HomeDealsRead{}, auth.RequireMember(ctx)
	}
	// A nil filter asks for the reader's portfolio. An empty filter asks for nothing.
	if only != nil && len(only) == 0 {
		return attention.HomeDealsRead{Rows: []commonapi.HomeDealRow{}}, nil
	}
	var out attention.HomeDealsRead
	err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
		var err error
		out, err = h.read(ctx, tx, actor.UserID, only)
		return err
	})
	return out, err
}

func (h homeDealSource) HomeRow(ctx context.Context, dealID ids.UUID) (*commonapi.HomeDealRow, error) {
	rows, err := h.HomeRows(ctx, []ids.UUID{dealID})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (h homeDealSource) HomeRows(ctx context.Context, dealIDs []ids.UUID) ([]commonapi.HomeDealRow, error) {
	if dealIDs == nil {
		dealIDs = []ids.UUID{}
	}
	out, err := h.readerDeals(ctx, dealIDs)
	return out.Rows, err
}

// read builds the rows of the reader's deals, or of the deals named in only.
func (h homeDealSource) read(ctx context.Context, tx pgx.Tx, reader ids.UUID, only []ids.UUID) (attention.HomeDealsRead, error) {
	f, base, failed, err := h.facts(ctx, tx, reader, only, false)
	if err != nil {
		return attention.HomeDealsRead{}, err
	}
	rows, total, masked, unpriced := buildHomeRows(f)
	var workNext []briefapi.HomeWorkNext
	if only == nil {
		workNext = f.priorities.WorkNext(rows, f.lastExchange, f.now)
	}
	return attention.HomeDealsRead{
		Review: &f.priorities.Review, Progress: f.progress, Rows: rows, Currency: base, TotalMinor: total, MaskedLeftOut: masked, Unpriced: unpriced,
		MailCovered: f.mailCovered, RefreshState: f.refresh, NoPublication: f.noPublication, BriefGeneratedAt: f.brief, Failed: failed, WorkNext: workNext,
	}, nil
}

// RowTx reads the one deal's row as the list shows it, in the caller's
// transaction. It answers nil for a deal the reader does not list. The row's
// rank is 0. The reader's screen keeps the place in the whole list.
// It leaves out three parts that need the whole list or the reader's brief.
// They are the new-since-brief flag, the partial mail coverage flag and the
// colleague's newest touch. The screen keeps those of the row it already holds.
func (h homeDealSource) RowTx(ctx context.Context, tx pgx.Tx, reader, deal ids.UUID) (*commonapi.HomeDealRow, error) {
	f, _, _, err := h.facts(ctx, tx, reader, []ids.UUID{deal}, true)
	if err != nil || len(f.deals) == 0 {
		return nil, err
	}
	row := homeRowOf(f, f.deals[0])
	return &row, nil
}

// homeHoldersPart is the optional read that carries the reader's "Not right"
// marks.
const homeHoldersPart = "holders"

// homeNotRight reads, by deal, the reason the reader called a row's advice not
// right, only while the row still gives that advice. The personal review then
// keeps a "Not right" as long as the list does. It reads the whole row: the
// colleague's newest touch can change the advice, and with it the match.
func homeNotRight(pool *pgxpool.Pool) func(context.Context, pgx.Tx, ids.UUID, time.Time, []ids.UUID) (map[ids.UUID]sellerday.Dismissal, error) {
	return func(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, dealIDs []ids.UUID) (map[ids.UUID]sellerday.Dismissal, error) {
		out := map[ids.UUID]sellerday.Dismissal{}
		if len(dealIDs) == 0 {
			return out, nil
		}
		f, _, failed, err := newHomeDealSource(pool, func() time.Time { return now }).facts(ctx, tx, reader, dealIDs, false)
		if err != nil {
			return nil, err
		}
		if slices.Contains(failed, homeHoldersPart) {
			return nil, errors.New("the reader's \"Not right\" marks could not be read")
		}
		for _, d := range f.deals {
			if row := homeRowOf(f, d); row.NotRight != nil {
				original, _, _ := homeStanding(f, d, false)
				mark := sellerday.Dismissal{Reason: string(row.NotRight.Reason)}
				if _, visible := f.sources[original.Source.ActivityID]; visible {
					mark.Source = original.Source.ActivityID
				}
				out[d.ID] = mark
			}
		}
		return out, nil
	}
}

// facts reads everything the rows are built from: every deal the reader lists,
// or only those named. Lean leaves out the parts RowTx does not show.
func (h homeDealSource) facts(ctx context.Context, tx pgx.Tx, reader ids.UUID, only []ids.UUID, lean bool) (homeFacts, string, []string, error) {
	f := homeFacts{reader: reader, now: h.now().UTC()}
	base, err := identity.BaseCurrencyShownTx(ctx, tx)
	if err != nil {
		return f, "", nil, err
	}
	if f.loc, err = dayrule.Zone(ctx, tx, occurredday.Personal, reader); err != nil {
		return f, "", nil, err
	}
	f.language = string(identity.ReaderLanguageForRecord(ctx, tx))
	if f.deals, err = h.listHomeDeals(ctx, tx, reader, base, only); err != nil {
		if only == nil && errors.Is(err, apperrors.ErrPermissionDenied) {
			failed := []string{"deals"}
			h.readOptional(ctx, tx, nil, &f, &failed, homeReadParts{progress: true})
			return f, base, failed, nil
		}
		return f, "", nil, err
	}
	dealIDs := make([]ids.UUID, 0, len(f.deals))
	for _, d := range f.deals {
		dealIDs = append(dealIDs, d.ID)
	}
	if f.zones, err = dealstatus.HomeDealZones(ctx, tx, f.deals); err != nil {
		return f, "", nil, err
	}
	if len(dealIDs) > 0 {
		if f.stored, err = h.stored.ReadWithTimesAsTx(ctx, tx, dealIDs); err != nil {
			return f, "", nil, err
		}
	}
	var failed []string
	h.readOptional(ctx, tx, dealIDs, &f, &failed, homeReadParts{details: !lean, progress: only == nil})
	return f, base, failed, nil
}

func (h homeDealSource) listHomeDeals(ctx context.Context, tx pgx.Tx, reader ids.UUID, base string, only []ids.UUID) ([]deals.HomeDeal, error) {
	if only == nil {
		return h.deals.HomeDealsTx(ctx, tx, reader, base)
	}
	return h.deals.HomeDealsByIDTx(ctx, tx, reader, base, only)
}

type homeReadParts struct{ details, progress bool }

// readOptional reads what makes a row richer. Each part runs in its own
// savepoint, so one that fails costs its own fields and no deal row.
func (h homeDealSource) readOptional(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, f *homeFacts, failed *[]string, parts homeReadParts) {
	part := func(name string, fn func() error) {
		err := database.WithDegradableRead(ctx, homeOptionalBudget, func(context.Context) error { return fn() })
		if err != nil {
			slog.WarnContext(ctx, "a part of the Home deal rows failed", "part", name, "error", err)
			*failed = append(*failed, name)
		}
	}
	f.priorities = attention.PersonalPriorities(homereview.Result{}, false)
	err := database.WithDegradableRead(ctx, homeOptionalBudget, func(context.Context) error { return f.readPriorities(ctx, tx, parts) })
	if err != nil {
		slog.WarnContext(ctx, "retrying the Home reads separately", "error", err)
		part("review", func() error { return f.readPriorities(ctx, tx, homeReadParts{}) })
		if parts.details {
			part("brief", func() error {
				brief, err := briefs.HomeBriefTx(ctx, tx, f.reader, f.now)
				f.brief, f.sent, f.mailCovered = brief.GeneratedAt, brief.Sent, brief.MailCovered
				return err
			})
		}
		if parts.progress {
			part("progress", func() error { return f.readProgress(ctx, tx) })
		}
	}
	if parts.details {
		part("mail_coverage", func() error {
			state := mailcoverage.Read(ctx, h.coverage, nil, f.now).State
			f.partial = state == commonapi.MailCaptureCoverageStatePartial ||
				state == commonapi.MailCaptureCoverageStateUnavailable
			return nil
		})
	}
	if parts.progress {
		f.priorities.ReconcileDeals(f.deals, f.now)
	}
	part("sources", func() (err error) {
		f.sources, err = reviewSources(ctx, tx, &f.priorities, homeCited(*f), f.now)
		return err
	})
	if len(dealIDs) == 0 {
		return
	}
	f.reviewed = true
	part(homeHoldersPart, func() (err error) {
		if f.withheld, err = activities.HomeWithheldSourcesTx(ctx, tx, homeWithheld(*f)); err != nil {
			return err
		}
		if f.asked, err = activities.HomeReviewHoldersTx(ctx, tx, dealIDs, f.reader); err != nil {
			return err
		}
		f.marks, f.reviewed, err = dealstatus.MovePreferencesTx(ctx, tx, dealIDs)
		return err
	})
	if parts.details {
		part("colleague_contact", func() (err error) {
			f.touches, f.lastExchange, err = h.colleagueTouches(ctx, tx, dealIDs, f.now, f.reader)
			return err
		})
	}
	part("contacts", func() (err error) {
		f.contacts, err = contacts.HomeContactsTx(ctx, tx, homeContactsNamed(*f))
		if err != nil {
			return err
		}
		f.guards, err = consent.ContactChannelGuardsTx(ctx, tx, homeKeysOf(f.contacts), f.now)
		return err
	})
	part("names", func() (err error) {
		f.users, err = h.names.Labels(ctx, entityUser, homePartiesNamed(*f))
		return err
	})
}

// colleagueTouches reads each deal's newest exchange written by somebody else,
// among the reader's three newest interactions on it.
func (h homeDealSource) colleagueTouches(
	ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, now time.Time, reader ids.UUID,
) (map[ids.UUID]commonapi.Activity, map[ids.UUID]time.Time, error) {
	limit := 3
	lists, err := activities.ListActivitiesByDealTx(ctx, tx, dealIDs, activities.ListActivitiesInput{
		Kinds: relstrength.InteractionKinds(), InteractionsAsOf: &now, Limit: &limit, AuthorsOnly: true,
	})
	if err != nil {
		return nil, nil, err
	}
	out := map[ids.UUID]commonapi.Activity{}
	newest := map[ids.UUID]time.Time{}
	for id, list := range lists {
		for _, a := range list.Activities {
			if a.OccurredAt.After(newest[id]) {
				newest[id] = a.OccurredAt
			}
		}
		for _, a := range list.Activities {
			if by, ok := homeColleagueBy(a, reader); ok && by != reader {
				out[id] = a
				break
			}
		}
	}
	return out, newest, nil
}

// CurrentTaskTx is the task Home's row of the deal cites now. That is the task
// the stored standing shows at this moment. Failing that, it is the dated task
// a Suggested or Review state holds back. It answers false when the row cites
// no task. It reads
// the same stored standing, at the same moment and in the deal owner's zone, as the row.
func (h homeDealSource) CurrentTaskTx(ctx context.Context, tx pgx.Tx, reader, deal ids.UUID) (ids.UUID, bool, error) {
	base, err := identity.BaseCurrencyOf(ctx, tx)
	if err != nil {
		return ids.UUID{}, false, err
	}
	home, err := h.deals.HomeDealTx(ctx, tx, reader, base, deal)
	if err != nil {
		return ids.UUID{}, false, err
	}
	var owner *ids.UUID
	if home != nil {
		owner = home.OwnerID
	}
	zones, err := dealstatus.LoadDealZones(ctx, tx, owner)
	if err != nil {
		return ids.UUID{}, false, err
	}
	loc := zones.For(owner)
	stored, err := h.stored.ReadWithTimesAsTx(ctx, tx, []ids.UUID{deal})
	if err != nil {
		return ids.UUID{}, false, err
	}
	read, ok := stored[deal]
	if !ok {
		return ids.UUID{}, false, nil
	}
	shown := dealstatus.StateAt(h.now().UTC(), loc, read.Stored)
	if isTaskSource(shown.Source) {
		return shown.Source.ActivityID, true, nil
	}
	if p := read.Pending; p != nil && p.Source.ActivityID != nil && (shown.State == dealstatus.StateSuggested || shown.State == dealstatus.StateReview) &&
		p.Source.Kind == dealstatus.SourceTask {
		return *p.Source.ActivityID, true, nil
	}
	return ids.UUID{}, false, nil
}

func isTaskSource(s dealstatus.Source) bool {
	return !s.ActivityID.IsZero() && s.Kind == dealstatus.SourceTask
}

func (f *homeFacts) readPriorities(ctx context.Context, tx pgx.Tx, parts homeReadParts) error {
	var batch pgx.Batch
	var brief briefs.HomeBrief
	var review sellerday.Read
	var events []briefapi.HomeMilestone
	if parts.details {
		var covered []ids.UUID
		if parts.progress {
			covered = make([]ids.UUID, 0, len(f.deals))
			for _, deal := range f.deals {
				if deal.OwnerID != nil && *deal.OwnerID == f.reader {
					covered = append(covered, deal.ID)
				}
			}
		}
		if err := brief.Queue(ctx, &batch, f.reader, f.now, covered); err != nil {
			return err
		}
	}
	review.Queue(ctx, &batch, f.now, true)
	if parts.progress {
		if err := queueHomeMilestones(ctx, tx, &batch, f.now, &events); err != nil {
			return err
		}
	}
	if batch.Len() == 0 {
		return nil
	}
	if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
		return err
	}
	f.brief, f.sent, f.mailCovered = brief.GeneratedAt, brief.Sent, brief.MailCovered
	if parts.progress {
		f.progress = &events
	}
	priorities, err := homePrioritiesFor(ctx, tx, review)
	if err != nil {
		return err
	}
	if priorities.Review.Coverage == briefapi.HomeReviewCoveragePending && priorities.Review.NextReview == nil {
		var at time.Time
		err := database.WithDegradableRead(ctx, homeOptionalBudget, func(ctx context.Context) error {
			var err error
			at, err = review.NextCheck(ctx, tx, f.now)
			return err
		})
		if err != nil {
			slog.WarnContext(ctx, "Home review schedule unavailable", "reason", "next_check")
		} else if !at.IsZero() {
			priorities.Review.NextReview = &at
		}
	}
	state := briefapi.HomeDealsRefreshState(review.RefreshState())
	f.refresh = &state
	f.noPublication = parts.details && !brief.HasOrder && priorities.Review.AsOf == nil
	f.priorities = priorities
	return nil
}

func homePrioritiesFor(ctx context.Context, tx pgx.Tx, review sellerday.Read) (attention.HomePriorities, error) {
	result, found, err := review.Display(ctx, tx)
	priorities := attention.PersonalPriorities(result, found)
	if err == nil && review.Granted() && (!found || !review.Current()) {
		priorities.Review.Coverage = briefapi.HomeReviewCoveragePending
	}
	return priorities, err
}

func (h homeDealSource) HomeVersion(ctx context.Context) (string, error) {
	return sellerday.HomeVersion(ctx, h.pool, h.now())
}

func (f *homeFacts) readProgress(ctx context.Context, tx pgx.Tx) error {
	var events []briefapi.HomeMilestone
	var batch pgx.Batch
	if err := queueHomeMilestones(ctx, tx, &batch, f.now, &events); err != nil {
		return err
	}
	if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
		return err
	}
	f.progress = &events
	return nil
}

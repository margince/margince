// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// GET /home/deals: what Home shows on first paint, in one snapshot. The deal
// rows come from the stored standing through HomeDealSource. The other work and
// today's meetings come from the same ranked day the Worklist reads, sorted into
// Home's sections. The read writes nothing and calls no model.

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// HomeDealsRead is what the deal source answers: the finished rows in the
// order Home lists them, the header values, and the optional parts that failed.
type HomeDealsRead struct {
	PanelReadAt   time.Time
	TaskOwners    map[ids.UUID]ids.UUID
	MailCovered   bool
	RefreshState  *briefapi.HomeDealsRefreshState
	NoPublication bool
	Review        *briefapi.HomeReview
	Progress      *[]briefapi.HomeMilestone
	Rows          []commonapi.HomeDealRow
	// Currency is the base currency TotalMinor is stated in.
	Currency string
	// TotalMinor sums the amounts the reader may see, each in the base currency.
	TotalMinor int64
	// MaskedLeftOut says an amount a mask withholds is not in TotalMinor.
	MaskedLeftOut bool
	// Unpriced counts the deals with a visible amount that has no rate into the
	// base currency. They are not in TotalMinor.
	Unpriced int
	// BriefGeneratedAt is when the reader's newest brief run was generated.
	BriefGeneratedAt *time.Time
	// Failed names the optional sources that did not answer. Rows are still whole.
	Failed []string
	// WorkNext is up to three deals to work next. Empty when a buyer signal is left.
	WorkNext []briefapi.HomeWorkNext
}

// HomeDealSource reads the deal rows of one reader.
type HomeDealSource interface {
	HomeDeals(ctx context.Context) (HomeDealsRead, error)
	// HomeRows reads the row of each named deal the reader may read.
	HomeRows(ctx context.Context, dealIDs []ids.UUID) ([]commonapi.HomeDealRow, error)
}

// HomeVersionSource answers the version of everything the reader's Home reads,
// in one statement. Two reads with the same version would build the same Home.
type HomeVersionSource interface {
	HomeVersion(ctx context.Context) (string, error)
}

// GetHomeDeals answers what Home shows on first paint. A request that holds the
// current version gets 304 after that one statement, with no build. The browser
// asks this way every minute while the tab is open.
func (h Handlers) GetHomeDeals(w http.ResponseWriter, r *http.Request) {
	version, versioned := h.svc.homeVersion(r.Context())
	if versioned && httperr.WriteVersionHit(w, r, version) {
		return
	}
	out, err := h.svc.HomeDeals(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	// A failed priority read marks the deal section partial. A role can
	// permanently lack another list without making the plan unreadable.
	if versioned && !changesBeforeBackstop(out) && out.Sections.Deals.State == briefapi.HomeSectionStateStateLoaded {
		httperr.WriteJSONVersioned(w, version, out)
		return
	}
	httperr.WriteJSONTagged(w, r, out)
}

// homeVersion is the version of the reader's Home, quoted as an ETag. It
// answers false when the source cannot say, and the read then builds as before.
func (s *Service) homeVersion(ctx context.Context) (string, bool) {
	source, ok := s.homeDeals.(HomeVersionSource)
	if !ok || auth.RequireMember(ctx) != nil {
		return "", false
	}
	version, err := source.HomeVersion(ctx)
	if err != nil || version == "" {
		slog.WarnContext(ctx, "the version of Home could not be read, so Home is built", "error", err)
		return "", false
	}
	return `W/"home-` + version + `"`, true
}

// HomeDayBudget bounds the combined daily work read.
const HomeDayBudget = 4 * laneBudget

// HomeDeals reads the first paint of Home.
func (s *Service) HomeDeals(ctx context.Context) (briefapi.HomeDeals, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return briefapi.HomeDeals{}, err
	}
	var out briefapi.HomeDeals
	err := s.inSnapshot(ctx, ReadHomeDeals, func(ctx context.Context) error {
		var err error
		out, err = s.homeDealsIn(ctx)
		return err
	})
	if err == nil {
		err = ctx.Err()
	}
	return out, err
}

func (s *Service) homeDealsIn(ctx context.Context) (briefapi.HomeDeals, error) {
	asOf := s.now().UTC()
	// The reader's own day, as their own list measures it.
	loc, err := s.forReader().location(ctx)
	if err != nil {
		return briefapi.HomeDeals{}, err
	}
	dealsRead, dealsErr := s.readHomeDeals(ctx)
	if dealsErr != nil {
		slog.WarnContext(ctx, "the Home deal rows failed", "error", dealsErr)
	}
	if dealsErr != nil || slices.Contains(dealsRead.Failed, "review") {
		dealsRead.Review = s.independentReview(ctx)
	}
	owned, represented, shownContacts := homeDealRowsCover(dealsRead.Rows)
	page := contacts.LeadCardWindow{ShownContacts: shownContacts}
	for id := range leadDecisions(dealsRead.Review) {
		page.Reviewed = append(page.Reviewed, id)
	}
	leadRows, leadsErr := s.readHomeLeads(ctx, &page)
	if leadsErr != nil {
		slog.WarnContext(ctx, "the Home lead rows failed", "error", leadsErr)
	}
	day, dayErr := s.readHomeDay(ctx, dealsRead.MailCovered)
	instructions := homeTaskInstructions(day.Queue, dealsRead.Rows)
	leads := homeLeadSection(leadRows, homeLeadDay{instructions: instructions, represented: represented, asOf: asOf, loc: loc, brief: dealsRead.BriefGeneratedAt, review: dealsRead.Review})
	if leadsErr == nil {
		addHiddenLeadCounts(&leads, page)
	}
	if s.addReviewedOffers(ctx, &day, dealsRead.Review, asOf, loc) && !slices.Contains(dealsRead.Failed, "review") {
		dealsRead.Failed = append(dealsRead.Failed, "review")
	}
	carryReviewMoves(dealsRead.Rows, day.Queue)
	other, meetings, systemRows := sortHomeDay(day.Queue, owned, represented)
	entitled := mayReadSystemIssues(ctx)
	system := systemIssuesOf(systemRows, entitled)
	var workspaceFailed []string
	system.Issues, workspaceFailed = s.ownMessagingIssues(ctx, system.Issues)
	if entitled {
		more, failed := s.workspaceIssues(ctx, asOf, ownCaptureSeats(system.Issues))
		system.Issues, workspaceFailed = append(system.Issues, more...), append(workspaceFailed, failed...)
	}
	systemFailed := failedSystemSources(day, workspaceFailed)
	system.State = sectionOf(len(system.Issues), dayErr, systemFailed, false)
	out := briefapi.HomeDeals{
		AsOf: asOf, RefreshState: dealsRead.RefreshState, Review: dealsRead.Review, Progress: dealsRead.Progress,
		BriefGeneratedAt: dealsRead.BriefGeneratedAt,
		Header: briefapi.HomeDealsHeader{
			OpenDeals: len(dealsRead.Rows), AmountTotalMinor: dealsRead.TotalMinor,
			Currency: dealsRead.Currency, MaskedAmountsLeftOut: dealsRead.MaskedLeftOut, UnpricedDeals: dealsRead.Unpriced,
		},
		Deals:     nonNil(dealsRead.Rows),
		Leads:     leads,
		OtherWork: nonNil(other),
		Meetings:  nonNil(meetings),
		System:    system,
	}
	workNext := nonNil(dealsRead.WorkNext)
	out.WorkNext = &workNext
	out.Sections = briefapi.HomeDealsSections{
		Deals:     sectionOf(len(dealsRead.Rows), dealsErr, dealsRead.Failed, false),
		Leads:     sectionOf(len(leads.Rows), leadsErr, nil, false),
		OtherWork: sectionOf(len(other), dayErr, unavailableNames(day), hasLaterWork(day.Queue, asOf, loc)),
		Meetings:  sectionOf(len(meetings), dayErr, nil, false),
	}
	out.Plan = s.homePlan(ctx, &out, leadRows, dealsRead.NoPublication && dealsErr == nil && !slices.Contains(dealsRead.Failed, "review"))
	checks := planChecks(out.Plan.Items)
	hadOther := len(out.OtherWork) > 0
	linkRequestTasks(&out, checks, loc)
	steps, pins := mergeHomeSteps(out.OtherWork, out.Deals, represented, checks)
	if len(steps) == 0 && hadOther {
		out.Sections.OtherWork = sectionOf(0, dayErr, unavailableNames(day), hasLaterWork(day.Queue, asOf, loc))
	}
	out.OtherWork = steps
	out.Counts = homeCounts(out.Deals, steps, len(system.Issues), leads.Rows, asOf, loc)
	order := homeOrder(out, pins...)
	out.PriorityOrder = &order
	countSeparateTasks(&out, checks)
	slog.DebugContext(ctx, "Home plan assembled", "mode", out.Plan.Mode, "items", len(out.Plan.Items))
	return out, nil
}

// homeDealRowsCover reads what the deal rows already show: the deals, the tasks
// they put on today, and the contacts they name.
func homeDealRowsCover(rows []commonapi.HomeDealRow) (map[ids.UUID]bool, map[string]bool, []ids.UUID) {
	owned := map[ids.UUID]bool{}
	represented := map[string]bool{}
	var shownContacts []ids.UUID
	for _, row := range rows {
		owned[ids.UUID(row.Id)] = true
		if row.CountsForToday && row.Action != nil && row.Action.TaskId != nil {
			represented[row.Action.TaskId.String()] = true
		}
		if row.Contact != nil {
			shownContacts = append(shownContacts, ids.UUID(row.Contact.Id))
		}
	}
	return owned, represented, shownContacts
}

// readHomeDeals asks the deal source, as a lane the page can lose.
func (s *Service) readHomeDeals(ctx context.Context) (HomeDealsRead, error) {
	if s.homeDeals == nil {
		return HomeDealsRead{}, errHomeDealsUnbound
	}
	defer timeStage(ctx, "home_deal_rows")()
	var read HomeDealsRead
	err := s.degradable(ctx, "home_deals", laneBudget, func(ctx context.Context) error {
		var err error
		read, err = s.homeDeals.HomeDeals(ctx)
		return err
	})
	if err != nil {
		return HomeDealsRead{}, err
	}
	return read, nil
}

// readHomeDay reads the reader's ranked day without a page, as a lane the page
// can lose. The deal rows are not in it, so a failed lane here never empties them.
func (s *Service) readHomeDay(ctx context.Context, mailCovered bool) (briefapi.Worklist, error) {
	defer timeStage(ctx, "home_other_work")()
	whole := s.forOtherWork()
	if mailCovered {
		whole.waiting = nil
	}
	var day briefapi.Worklist
	err := s.degradable(ctx, "home_day", HomeDayBudget, func(ctx context.Context) error {
		var err error
		day, err = whole.worklistIn(ctx, scopeMine, "", ids.UUID{}, worklistMaxPage, "")
		return err
	})
	return day, err
}

// noBriefing is the night's queue left unread. The deal rows carry the brief.
type noBriefing struct{}

func (noBriefing) Queue(context.Context, time.Time) ([]BriefEntry, bool, time.Time, error) {
	return nil, false, time.Time{}, nil
}

// forOtherWork is the service narrowed to the lanes the Home read puts into
// Other work. Deal-shaped lanes (the brief, at-risk, decay,
// awaiting replies, the horizon) are not read, because a deal row already
// carries them. Each is left unbound on a copy, so the shared service and
// GET /worklist are untouched.
func (s *Service) forOtherWork() Service {
	whole := *s.ShapedForHome()
	whole.homeAllRows = true
	whole.briefing = noBriefing{}
	whole.atRisk = nil
	whole.decay = nil

	whole.awaiting = nil
	whole.horizon = nil
	whole.recipientSuggestions = nil
	whole.dealMoves = nil
	whole.skipReceipts = true
	return whole
}

// A represented task disappears from Other work. Its deal needs the
// same current decision even when the morning review has not run.
func carryReviewMoves(deals []commonapi.HomeDealRow, queue []briefapi.WorklistItem) {
	byTask := map[string]*commonapi.HomeDealAction{}
	for _, row := range deals {
		if MayCarryConversation(row) {
			byTask[row.Action.TaskId.String()] = row.Action
		}
	}
	for _, row := range queue {
		action := byTask[row.Id]
		if action != nil && row.Source == sourceTask && row.Move != nil && row.Move.Basis != nil && row.Move.TaskId != nil && row.Move.TaskId.String() == row.Id {
			action.FollowUpMove = row.Move
			action.TaskSubject = row.Title
		}
	}
}

// MayCarryConversation keeps an internal check or a delivery problem from becoming a buyer reply.
func MayCarryConversation(row commonapi.HomeDealRow) bool {
	return row.Action != nil && row.Action.TaskId != nil && (row.PrivateCheck == nil || !*row.PrivateCheck) && row.PauseEndsAt == nil && row.Source.DeliveryIssue == nil
}

func addHiddenLeadCounts(leads *briefapi.HomeLeads, page contacts.LeadCardWindow) {
	if page.Folded > 0 {
		if leads.Folded == nil {
			leads.Folded = &briefapi.HomeLeadsFolded{}
		}
		leads.Folded.Count += page.Folded
	}
	if page.Dormant > 0 {
		if leads.DormantCount == nil {
			leads.DormantCount = new(int)
		}
		*leads.DormantCount += page.Dormant
	}
}

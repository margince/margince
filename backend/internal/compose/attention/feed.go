// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/compose/worklistsnap"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// needsYouPage is how many decisions one read carries.
//
// The surface decides ONE item at a time and pulls the next as each is
// answered, so this is a prefetch depth rather than a ceiling on the day's work:
// the reader reaches every decision, a page at a time, and the count beside the
// lane always reports the true total.
//
// An earlier version capped the lane at nine with no way to continue while
// reporting ninety beside it. Nothing was reachable past the ninth, and the two
// numbers on screen contradicted each other.
const needsYouPage = 10

// batchScanDepth is how many staged decisions the RANKED queue reads.
//
// Deeper than needsYouPage on purpose, and for a reason that only applies to
// the queue: a batch row states how many decisions it stands for, and a count
// taken from a page of ten would say "10" over a pile of a hundred and fifty.
// The lane feed's page is a prefetch for a surface that answers one at a time;
// this is a census for a row that answers a group.
//
// Whether the read reached every approval is judged against the engine's exact
// count (Counts.ApprovalsOpen), never against this depth.
const batchScanDepth = 200

// plannedCap bounds today's agreed work for the same reason. Higher than the
// decision lane because reading a task costs less than deciding one.
const plannedCap = 12

// upcomingCap bounds the work due AFTER today, and upcomingHorizonDays how far
// ahead it looks.
//
// Small on purpose. The lane's job is still today: a handful of "due tomorrow"
// rows tell a reader what is landing, where a full fortnight of them would bury
// the work that is actually owed now under a calendar.
const (
	upcomingCap         = 6
	upcomingHorizonDays = 14
)

// doneCap bounds the receipts. They are the least urgent thing on the surface
// and the easiest to let run long, so this is deliberately the shortest window
// on the page rather than a scrollback.
const doneCap = 8

// unansweredLookbackDays is how far back the lane of meetings owing an outcome
// reaches, and it exists because the answer to "how did it go" does not expire
// at midnight.
//
// That lane once opened at the start of the reader's own day, which made the
// question survivable only for the hours left in it: a meeting at 17:00 was
// asked about for seven hours, one at 23:30 for thirty minutes, and at local
// midnight every unanswered meeting fell out of the window still carrying
// `meeting_status` NULL. Nothing re-raised it, because nothing else reads that
// column looking for work — so the record simply stayed wrong.
//
// A fortnight rather than forever: an unbounded lookback would, on the first
// read after this ships, hand a reader every meeting their installation has
// ever left unanswered, which is a queue nobody can clear and so a queue
// nobody reads.
const unansweredLookbackDays = 14

// Clock is the read's instant, injected so the lane boundaries a test asserts
// are the ones it set.
type Clock func() time.Time

// Service assembles the feed. Every dependency is an interface a compose seam
// binds to the owning module, so this package imports no module directly.
type Service struct {
	handledReceipts Receipts
	approvals       Approvals
	duplicates      Duplicates
	// suggestions is OPTIONAL: an unbound feed shows none (suggestionlane.go).
	suggestions DealSuggestions
	// tagSuggestions is OPTIONAL the same way (tagsuggestionlane.go).
	tagSuggestions TagSuggestions
	tasks          Tasks
	receipts       Receipts
	handledWindow  HandledWindow
	receiptDetails ReceiptDetails
	briefing       Briefing
	// commitments is OPTIONAL: nil means no commitments lane, and Assemble
	// leaves the field unset rather than sending an empty array.
	commitments Commitments
	// atRisk is OPTIONAL for the reason commitments is: absent lane, not empty.
	atRisk AtRisk
	// waiting and its mirror awaiting are OPTIONAL: without the mail stream
	// nobody can say who is waiting, which differs from saying nobody is.
	waiting  Waiting
	awaiting Awaiting
	// decay is OPTIONAL for the same reason, and says nothing about atRisk:
	// an installation can warn about deals without deriving relationships.
	decay    Decay
	meetings Meetings
	// meetingsAwaitingOutcome is the counterpart lane, and OPTIONAL separately:
	// an installation can prepare a rep for their day without asking them to
	// close off what already happened.
	meetingsAwaitingOutcome MeetingsAwaitingOutcome
	horizon                 MeetingHorizon
	// zone resolves the installation timezone the day boundary is measured in;
	// nil is UTC, for the reason WithZone gives.
	zone Zone
	// personalZone resolves the acting reader's own zone, for their own list.
	personalZone Zone
	failed       FailedEffects
	// dsrs is OPTIONAL like the lanes above it, and withheld-by-grant on top:
	// even where it is bound, only a DSR admin's read succeeds.
	dsrs DSRs
	// noticeCases is OPTIONAL and withheld-by-grant exactly as dsrs is — the
	// same privacy_request object gates both reads.
	noticeCases NoticeCases
	// contactCases is optional; unbound, no contact case reaches the lane.
	contactCases ContactCases
	// captureHealth is OPTIONAL like the lanes above it, and per-user on top:
	// the seam refuses a principal with no human behind it, and the lane
	// renders that as withheld.
	captureHealth CaptureHealth
	// aiWork and bookingHealth are optional and per-user, as captureHealth is.
	aiWork        AIWork
	bookingHealth BookingHealth
	// pins is OPTIONAL like the lanes above it: nil means this feed applies no
	// reader override, and the day ranks as it did before pinning existed.
	pins Pins
	// walks is OPTIONAL like pins above it: nil means this feed freezes no
	// walk, and every page is an offset into a freshly ranked day.
	walks   Walks
	backlog backlogState
	// snapshots composes this feed's ~40 lane reads into ONE transaction, and
	// is OPTIONAL for the reason snapshot.go's inSnapshot gives: unbound is
	// what this feed did before, which is what a unit test wants.
	snapshots Snapshots
	// walk is the frozen walk THIS request resumes, resolved before the day is
	// read and carried on a per-request copy. Nil on a first page.
	walk *worklistsnap.Snapshot
	// view is the work view this request answers, on a per-request copy.
	// Empty on the shared service and on a read that named no view.
	view string
	// omitDecay skips the relationship decay lane for a Worklist read that did
	// not ask for it, on a per-request copy. A pinned decay row still reads it,
	// except in a Done check.
	omitDecay bool
	// homeShape answers only what Home draws (cut).
	homeShape bool
	// homeAllRows answers every ranked row, with no page and no cursor, for the
	// read that sorts the day into Home's sections (homedeals.go).
	homeAllRows bool
	// homeDeals reads the deal rows of GET /home/deals. Nil answers that section as failed.
	homeDeals HomeDealSource
	// pinned is this request's reader's own pins, resolved once by readingPins
	// onto a copy of the service. Nil on the shared service.
	pinned map[RowRef]bool
	// marked is the Done store, and on a request's copy what its reader marked.
	marked doneState
	// bounces is OPTIONAL and per-user exactly as the two above it.
	bounces Bounces
	// undelivered is OPTIONAL and per-user for the same reasons: mail that
	// never left, beside mail that arrived and was refused.
	undelivered Undelivered
	// automations is OPTIONAL and role-withheld exactly as dsrs is.
	automations AutomationHealth
	// notices is OPTIONAL and per-user exactly as captureHealth is.
	notices Notices
	// introductions is OPTIONAL and per-user exactly as notices is: an ask names
	// one colleague, so there is no wider tier for it to widen to.
	introductions Introductions
	// names is OPTIONAL like the lanes above it: nil means subjects travel
	// unnamed and the client resolves display names itself (labels.go).
	names Names
	// dealFacts is OPTIONAL in the same way: nil means a row whose producer
	// carried only a deal id travels without the deal's figures.
	dealFacts DealFacts
	// contactTouch is OPTIONAL in the same way: nil means a row names its
	// contact and not when either side last wrote.
	contactTouch ContactTouch
	// companyTouch is OPTIONAL in the same way, for a row about an account.
	companyTouch CompanyTouch
	// employers is OPTIONAL in the same way: nil means a meeting row names who
	// it was with and not which account they work for.
	employers ContactEmployers
	// organizers is OPTIONAL in the same way: nil means a meeting row names
	// whose calendar it came off as its host.
	organizers MeetingOrganizers
	// rooms is OPTIONAL in the same way: nil means a meeting row names no room.
	rooms MeetingRooms
	// dealMoves is OPTIONAL in the same way: nil means a deal row names its
	// problem and no step, which is what every deal row did before this seam.
	dealMoves        DealMoves
	currentDealMoves *preparedDealMoves
	// dealStandings is OPTIONAL in the same way: nil means a deal row says what
	// to do and not how the deal is standing, which is what every deal row did
	// before this seam. dealstanding.go states the three-source order.
	dealStandings DealStandings
	// briefScores is one read's answer, on the per-request copy readingScores
	// makes. The classifier reads it to stamp `opportunity`, which is why it
	// cannot travel as an argument the way the findings do.
	briefScores  map[ids.UUID]float64
	briefSnoozed map[ids.UUID]bool
	// briefCutoff is the same read's brief run data cutoff, on the same copy and
	// for the same reason.
	briefCutoff time.Time
	// fx is OPTIONAL in the same way, and money is one read's answer from it,
	// written per read onto the request's own copy the way taskScope is.
	// basemoney.go states what each means and why the copy matters.
	fx    BaseMoney
	money dayMoney
	// machine answers whether an address is a sending system, for the group a
	// routine contact decision joins. Nil means every address reads as a
	// contact's, which under-groups rather than hiding anything.
	machine MachineSender
	// domainQuestions is the reader's own undecided domains. Optional in the
	// ordinary way: nil is a feed that does not read the triage ledger at all,
	// which the queue reports as an absent source rather than an empty one.
	domainQuestions      DomainQuestions
	recipientSuggestions RecipientSuggestions
	// teammates answers whether a team-scoped reader may open a named contact's
	// queue. Unlike the lanes above it, nil does NOT mean "absent lane": it
	// means the question has no answer, and resolveOwner refuses rather than
	// admits. A lane whose absence widened a scope would be a security hole
	// wearing the shape of a missing feature.
	teammates   Teammates
	former      FormerTeammates
	namedTeams  NamedTeams
	weeklyPlans WeeklyPlans
	planRows    []ranked
	followUps   followUpRead
	// planCoverage is whose plans a team read looked at; nil under every other scope.
	planCoverage *crmcontracts.WorklistPlanCoverage
	// overdueLoad is the team board's COUNTING reader for tasks, beside the
	// bounded listing reader the ranked queue uses. Required BY THE BOARD —
	// teamLoad refuses without it — and read by nothing else, so a feed
	// assembled for the ranked queue alone leaves it nil.
	overdueLoad OverdueLoad
	// decisionDepth is how many staged decisions a read takes. The lane feed's
	// page is a prefetch for a surface that answers one at a time; the ranked
	// queue takes a census, because a batch row that says "10" over a pile of
	// a hundred and fifty is a wrong number rather than a bounded one.
	decisionDepth int
	// censusDepth is decisionDepth for the ranked queue; zero keeps batchScanDepth.
	censusDepth int
	// skipReceipts leaves the receipt lane unread. The ranked queue sets it:
	// a receipt is never one of its rows (handled.go), so reading it is waste.
	skipReceipts bool
	now          Clock
	// taskScope narrows the task lane to whose work this read answers for. Set
	// per read (Assemble keeps the lane feed's behaviour; the ranked queue's
	// resolved scope sets it), because the same service answers both surfaces.
	// A task carries an assignee and so has three answers available to it —
	// anybody's, the reader's, nobody's — where a mailbox or a notice is
	// per-reader by construction and has only one.
	taskScope TaskScope
	// taskOwner is whose queue TasksOwnedBy means. Zero for every other scope,
	// and never read by them.
	taskOwner ids.UUID
	// noticeOwners is the live team audience for requested decisions and disclosures.
	noticeOwners []ids.UUID
	// suggestionsOfReader narrows only the suggestion lane to the reader's companies.
	suggestionsOfReader bool
	// teamRoster is the roster scope=team resolved with, which degradableRoster
	// answers from rather than asking again; nil under every other scope.
	teamRoster *rosterRead
}

// NewService binds the feed to its readers.
func NewService(
	a Approvals, d Duplicates, t Tasks, r Receipts, b Briefing,
	c Commitments, k AtRisk, q Decay, m Meetings, f FailedEffects, s DSRs, g CaptureHealth, w AIWork, o Bounces, u AutomationHealth, e Notices, n Names, now Clock,
	opts ...Option,
) *Service {
	svc := &Service{
		approvals: a, duplicates: d, tasks: t, receipts: r, briefing: b,
		commitments: c, atRisk: k, decay: q, meetings: m, failed: f, dsrs: s, captureHealth: g, aiWork: w, bounces: o, automations: u, notices: e, names: n, now: now,
	}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

// countingDecisions returns a copy of this service that reads decisions to
// census depth. A copy, because one Service serves every request and a depth
// set on it would follow one reader's page onto another's.
func (s *Service) countingDecisions() *Service {
	deeper := *s
	deeper.decisionDepth = cmp.Or(s.censusDepth, batchScanDepth)
	return &deeper
}

// WithDecisionCensus lowers the ranked queue's census depth, so a test pages
// past it by staging a few decisions rather than batchScanDepth of them.
func WithDecisionCensus(depth int) Option {
	return func(s *Service) { s.censusDepth = depth }
}

// assembleDay is Assemble, plus everything else the night knows: its finding
// per deal, its score per deal, and the run's data cutoff.
//
// The two are one pass because the brief lane is read ONCE: asking it again
// after the page is cut would be a second read of a queue this already has in
// hand. Assemble above discards all three because /attention draws the brief as
// its own rows; only the worklist reads a finding, a score or the cutoff.
//
// A RETURN VALUE AND NOT A FIELD on the Service, which is the point. Written
// onto the Service the map would be SHARED — Assemble is reached on the
// process-wide instance by GetAttention (handlers.go) and by the team
// exceptions read (teamexceptions.go), so one reader's findings would still be
// sitting there when the next reader's page was built, and a reader whose own
// brief ran empty would inherit them because nothing would overwrite what
// nothing wrote. That is another rep's mail-derived prose on this rep's row,
// and an unsynchronised map write under concurrent requests besides.
func (s *Service) assembleDay(ctx context.Context) (crmcontracts.Attention, besideDay, error) {
	asOf := s.now().UTC()
	// The day's end, resolved ONCE for the whole assembly: every due-dated lane
	// is judged against the same instant, and the installation is asked for its
	// timezone once rather than per lane.
	until, loc, err := s.endOfDay(ctx, asOf)
	if err != nil {
		return crmcontracts.Attention{}, besideDay{}, err
	}
	// Every lane starts as an empty slice, never nil. The contract declares
	// them as arrays, and a withheld lane leaves its field unset — which
	// serialises as `null` and breaks a generated client that iterates what the
	// schema promised was a list.
	out := crmcontracts.Attention{
		AsOf:        asOf.In(loc),
		ThisMorning: []crmcontracts.AttentionItem{},
		NeedsYou:    []crmcontracts.AttentionItem{},
		Planned:     []crmcontracts.AttentionItem{},
		DoneForYou:  []crmcontracts.AttentionItem{},
	}
	var omitted []crmcontracts.AttentionLanesOmitted

	night, err := s.thisMorning(ctx, asOf)
	omitted, err = fill(omitted, "this_morning", err, func() {
		out.ThisMorning = night.items
		out.Counts.ThisMorning = len(night.items)
		out.ThisMorningState = &night.state
	})
	if err != nil {
		return crmcontracts.Attention{}, besideDay{}, err
	}

	needsYou, count, err := s.decisionsToDepth(ctx, s.decisionsDepth())
	omitted, err = fill(omitted, "needs_you", err, func() {
		out.NeedsYou = needsYou
		out.Counts.NeedsYou = count.items
		out.Counts.ApprovalsOpen = &count.approvals
		if count.duplicates > 0 {
			open := count.duplicates
			out.Counts.DuplicatesOpen = &open
		}
		out.Counts.DealSuggestionsOpen = count.suggestions
		out.Counts.TagSuggestionsOpen = count.tagSuggestions
	})
	beside := besideDay{failed: count.failed, until: until, zone: loc, resumeAt: count.resumeAt}
	if err != nil {
		return crmcontracts.Attention{}, besideDay{}, err
	}

	planned, plannedTotal, err := s.planned(ctx, asOf, until, loc, s.taskScope)
	omitted, err = fill(omitted, "planned", err, func() {
		out.Planned = planned
		out.Counts.Planned = plannedTotal
	})
	if err != nil {
		return crmcontracts.Attention{}, besideDay{}, err
	}

	// The optional lanes, each bound or absent, and the ones a failure can
	// degrade rather than fail the day. collect says why they and not these.
	roll := laneRoll{omitted: omitted}
	for _, lane := range s.optionalLanes(ctx, asOf, until, &out) {
		roll = s.collect(ctx, lane, roll)
	}
	omitted = roll.omitted

	if !s.skipReceipts {
		done, err := s.done(ctx, asOf)
		omitted, err = fill(omitted, "done_for_you", err, func() { out.DoneForYou = done })
		if err != nil {
			return crmcontracts.Attention{}, besideDay{}, err
		}
	}

	if len(omitted) > 0 {
		out.LanesOmitted = &omitted
	}
	if len(roll.broken) > 0 {
		out.LanesFailed = &roll.broken
	}
	// Last, over the assembled lanes: every card that names a record gets its
	// display name under this reader's own grants (labels.go).
	if err := s.fillSubjectLabels(ctx, &out); err != nil {
		return crmcontracts.Attention{}, besideDay{}, err
	}
	beside.night = night
	return out, beside, nil
}

// laneCount carries the totals behind a lane the reader only sees a slice of.
type laneCount struct {
	items, duplicates, approvals int
	// suggestions is nil when the reader may not read suggestions at all, or
	// when the read failed — and then failed names it.
	suggestions, tagSuggestions *int
	failed                      []*crmcontracts.WorklistSourceUnavailable
	// resumeAt is each decision source's store position after the last row the lane kept.
	resumeAt map[crmcontracts.WorklistItemSource]string
}

// decisions is the needs_you lane: staged approvals, open duplicate pairs and
// Deal Scout's suggestions, the things on this surface a contact alone may
// answer.
//
// Every producer is read to the full page depth and then INTERLEAVED, so one
// of them cannot bury the others. Reading each to depth and concatenating looks
// equivalent and is not: with eleven open pairs and a page of ten, every slot
// went to duplicates and seventy-nine staged approvals were unreachable from
// the surface that exists to reach them.
//
// Duplicates take the first slot of each round. A merge is the one verb here
// the product cannot undo, so it leads on stakes — but it leads by one place,
// not by the whole page.
// decisionsDepth answers how deep this read goes, defaulting to the lane
// feed's page.
func (s *Service) decisionsDepth() int {
	if s.decisionDepth > 0 {
		return s.decisionDepth
	}
	return needsYouPage
}

// decisionsToDepth is the same read at a depth the caller chooses: the lane feed
// takes a page, and the ranked queue takes a census so its batch rows can count.
func (s *Service) decisionsToDepth(ctx context.Context, depth int) ([]crmcontracts.AttentionItem, laneCount, error) {
	defer timeStage(ctx, "needs_you")()
	pairs, openPairs, err := s.duplicateCandidates(ctx, depth)
	if err != nil {
		return nil, laneCount{}, err
	}
	cases, openCases, err := s.openContactCases(ctx, depth)
	if err != nil {
		return nil, laneCount{}, err
	}
	query := s.approvalQuery(depth)
	staged, complete, err := s.approvals.ListWire(ctx, query)
	if err != nil {
		return nil, laneCount{}, err
	}
	openStaged, err := s.pendingApprovals(ctx, query, len(staged), complete)
	if err != nil {
		return nil, laneCount{}, err
	}

	named, err := s.namePairs(ctx, pairs)
	if err != nil {
		return nil, laneCount{}, err
	}
	decidable, err := s.decidablePairs(ctx, pairs)
	if err != nil {
		return nil, laneCount{}, err
	}
	// Whether the merge would be ACCEPTED, which authority does not answer.
	// A permission verdict empties the offer the same way it does above: a
	// reader who may not ask has no verb, which is a complete answer.
	var settleable map[ids.UUID]bool
	if len(pairs) > 0 {
		settleable, err = s.duplicates.SettleablePairs(ctx, pairs)
		switch {
		case errors.Is(err, apperrors.ErrPermissionDenied), errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived):
			settleable = nil
		case err != nil:
			return nil, laneCount{}, err
		}
	}
	duplicates := make([]crmcontracts.AttentionItem, 0, len(pairs))
	for _, pair := range pairs {
		duplicates = append(duplicates, s.duplicateItem(pair, named, decidable, settleable, s.pairRecipient(ctx, pair)))
	}
	approvals := make([]crmcontracts.AttentionItem, 0, len(staged))
	for _, approval := range staged {
		approvals = append(approvals, approvalItem(approval, s.machine))
	}
	count := laneCount{items: openCases + openPairs + openStaged, duplicates: openCases + openPairs, approvals: openStaged}
	suggestions, tagged := s.suggestionLanes(ctx, depth, &count)
	// Cases lead each round, so a reader's own case is never behind a pile of other pairs.
	lane := interleave(depth, cases, duplicates, approvals, suggestions, tagged)
	count.resumeAt, err = decisionTailStarts(lane, staged)
	return lane, count, err
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The Worklist: the same day the lane feed reads, projected as ONE ranked queue.
// It reads THROUGH Assemble rather than beside it, so a lane added there reaches
// the queue by being classified here rather than read a second time.
//
// What it adds is a level, a reason and a consequence — what lets a reader
// compare a duplicate merge with an unanswered buyer without reading fourteen
// panels first.

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/margince/margince/backend/internal/compose/homecache"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// worklistPage is how many ranked items one read carries by default.
const worklistPage = 25

// worklistMaxPage is the ceiling the contract publishes. A larger ask is
// clamped rather than refused: the number is a request for how much to draw,
// and answering the most that can be drawn is more useful than an error.
const worklistMaxPage = 100

// worklistIn is Worklist's body, reading inside the snapshot Worklist opened.
func (s *Service) worklistIn(
	ctx context.Context, scope, filter string, owner ids.UUID, limit int, token string,
) (crmcontracts.Worklist, error) {
	// Resolved BEFORE the day is read: a reader asking for a scope they do not
	// hold gets a refusal rather than a page assembled and then narrowed, and
	// the read they were never entitled to make is not made.
	if !owner.IsZero() && owner == readerOf(ctx) {
		scope = scopeMine
	}
	resolved, err := resolveScope(ctx, scope)
	if err != nil {
		return crmcontracts.Worklist{}, err
	}
	// Same rule, same moment: whose queue this is, refused rather than narrowed.
	namedOwner, err := s.resolveOwner(ctx, owner)
	if err != nil {
		return crmcontracts.Worklist{}, err
	}
	// Checked against the RESOLVED scope and owner, not the words the request
	// used. `scope` omitted and `scope=mine` are the same question, and a
	// fingerprint over the raw request would refuse a caller who spelled the
	// default out on page two of a walk they started without it.
	//
	// Refused BEFORE the day is read: a token minted for another question is the
	// caller's mistake, and assembling a page to then discard it spends a dozen
	// lane reads on an answer nobody receives.
	cursor, err := decodeCursor(token, resolved, askedFor(s.view, filter), namedOwner)
	if err != nil {
		return crmcontracts.Worklist{}, err
	}
	// And the WALK it names, resolved here for the same reason and refused the
	// same way. An expired or stolen walk cannot be answered with a page: an
	// empty queue on this surface means the day is clear, so serving one would
	// tell a rep their morning was done — and serving a fresh page under a
	// resumed token hands them rows they have already seen in a new order.
	//
	// The caller re-issues without the cursor, which is the remedy a token
	// minted under a different question already carries.
	walk, walking, err := s.walkNamedBy(ctx, cursor, resolved, askedFor(s.view, filter), namedOwner)
	if err != nil {
		return crmcontracts.Worklist{}, err
	}
	// The producers that CAN be narrowed are narrowed in their own queries,
	// not filtered afterwards: each store bounds what it returns, so a page
	// full of colleagues' rows would hide the reader's own work behind a cut
	// that had already happened.
	// Deeper than the lane feed reads: a batch row counts a pile, and a count
	// taken from a page of ten would report ten over a hundred and fifty.
	reader, err := s.readerFor(ctx, resolved, namedOwner)
	if err != nil {
		return crmcontracts.Worklist{}, err
	}
	// What this reader put at the top. Read before the day, so a pinned
	// reconnection keeps its lane, and before the projection, which returns no
	// error. On a COPY of the service: pins on the shared one would follow one
	// reader's page onto another's.
	if reader, err = reader.readingPins(ctx); err != nil {
		return crmcontracts.Worklist{}, err
	}
	// A Done check never reads decay, pinned or not: no decay row offers Done.
	reader.omitDecay = reader.marked.probe != nil || reader.omitDecay && !reader.relationshipsChosen()
	// The day AND what the night knows about each deal — its finding and its
	// score — from one read of the brief lane. Both travel as values rather than
	// on the service: feed.go's assembleDay states why a field there would carry
	// one reader's night onto the next reader's page.
	day, beside, err := reader.assembleDay(ctx)
	if err != nil {
		return crmcontracts.Worklist{}, err
	}
	// The overnight brief ranks deal ids and keeps its figures behind its own
	// endpoint, so its rows arrive naming a deal and saying nothing about it.
	// Filled here, before the projection, so the money is on the row when the
	// ordering reads it — enriching afterwards would rank the deal as unpriced
	// and then print its price, which is the page disagreeing with itself.
	if err := reader.nameTheMoney(ctx, &day); err != nil {
		return crmcontracts.Worklist{}, err
	}
	// The amounts the ordering compares, put into one currency BEFORE anything
	// reads them; basemoney.go states the whole rule.
	if err := reader.priceDayOnto(ctx, day); err != nil {
		return crmcontracts.Worklist{}, err
	}
	// Read beside the assembled day rather than inside it: /attention has its
	// own fourteen-lane promise and this source is not one of its lanes. A
	// refused read is named, never folded into an empty answer.
	// The whole day, because step B asks which of its at-risk deals wait past a cut scan.
	waiting, waitingErr := reader.waitingCustomers(ctx, day)
	// The NARROWED service, not the shared one. The narrowing happens twice on
	// this path — once when the lanes are read, once when the assembled rows are
	// kept — and both halves read the same taskOwner. Projecting through `s`
	// left the second half seeing no named owner: it fell through to "mine" and
	// returned the READER's own day under the named contact's heading, which is
	// the one way this page can be wrong that its reader cannot detect.
	//
	// The two refusals travel INTO the projection rather than onto the finished
	// page. Appended afterwards they reached the reader's warning list but not
	// the readings, so a rep refused the who-is-waiting lane was shown "0
	// customers waiting on an answer" as an exact figure — above the warning
	// that contradicted it.
	withPins, err := reader.readingDone(ctx, day)
	if err != nil {
		return crmcontracts.Worklist{}, err
	}
	withPins = withPins.readingWalk(walk, walking)
	// The night's scores, on the same per-read copy the pins and the walk ride.
	// They are read by the classifier, which runs inside the projection below,
	// so they cannot travel as an argument the way the findings do — and they
	// must not sit on the shared service, for the reason feed.go's assembleDay
	// gives about the findings.
	withPins = withPins.readingScores(beside.night.scores, beside.night.cutoff)
	withPins.briefSnoozed = beside.night.snoozed
	withPins = withPins.readingBacklog(ctx, day, beside, token == "")
	withPins, planErr := withPins.readingPlan(ctx, day.AsOf)
	withPins, awaitingErrs := withPins.readingAwaiting(ctx, day.AsOf, beside.zone)
	withPins = withPins.readingFollowUpPromises(ctx, day)
	horizon := reader.meetingHorizon(ctx, day, beside.until)
	failed := append(append([]*crmcontracts.WorklistSourceUnavailable{waitingErr, planErr}, awaitingErrs...), beside.failed...)
	out := withPins.worklistFrom(
		ctx, day, resolved, filter, limit, waiting, cursor, append(failed, horizon.failed...))
	out.Calendar, out.NextMeeting = horizon.calendar, horizon.next
	if withPins.omitDecay {
		out.OptionalRelationships, out.OptionalRelationshipsMoreAvailable = nil, nil
	}
	out.PlanCoverage = withPins.planCoverage
	out.Scope = crmcontracts.WorklistScope(resolved)
	out.ScopeOptions = scopeOptions(scopeOptionsFor(ctx))
	out.TeamWeek = new(identity.TeamWeekOf(ctx))
	defer timeStage(ctx, "row_names")()
	if err := withPins.nameWorklistRows(ctx, &out, beside.night.findings); err != nil {
		return crmcontracts.Worklist{}, err
	}
	return out, nil
}

// stampSources files each missing source under its category and says whether
// it is a lane. Only a side read marks itself, so every unmarked entry is one.
func (s *Service) stampSources(missing []crmcontracts.WorklistSourceUnavailable) []crmcontracts.WorklistSourceUnavailable {
	for i := range missing {
		category := string(categoryOfSource(crmcontracts.WorklistItemSource(missing[i].Source)))
		missing[i].Category = &category
		if missing[i].Source == string(sourceDecay) {
			missing[i].ContributesRows = new(s.relationshipsChosen())
		}
		if missing[i].ContributesRows == nil {
			lane := true
			missing[i].ContributesRows = &lane
		}
	}
	return missing
}

// worklistFrom projects an already-assembled day, so a test can drive the
// ranking, the paging and the summary without standing up every lane's reader.
func (s *Service) worklistFrom(
	ctx context.Context, day crmcontracts.Attention, scope, filter string, limit int,
	waiting waitingRead, cursor worklistCursor,
	// The refusals from the sources read BESIDE the assembled day. They
	// arrive here rather than being appended to the finished page because the
	// readings have to see them: a refused waiting lane is exactly the
	// case where a tally would otherwise print a confident zero.
	besideTheDay []*crmcontracts.WorklistSourceUnavailable,
) crmcontracts.Worklist {
	defer timeStage(ctx, "rank")()
	limit = pageLimit(limit)
	waits, waitNote := s.rankedWaits(ctx, waiting, day.AsOf, scope)
	// One admission rule for every row the page, Focus and counts will read.
	rows, refused := admitBySource(ctx, slices.Concat(
		classifyDay(day, day.AsOf, s.money), s.planRows, s.followUps.rows, s.followUps.promises, waits))
	// What the night thought of each deal, onto whichever row is about it — the
	// brief's own row, and the at-risk row the fold below keeps. Stamped BEFORE
	// the fold so the surviving row can inherit a score even where the night's
	// own row is the one that goes.
	rows = stampOpportunity(rows, s.briefScores)
	// One job is one row: a deal with a waiting customer or a near task does
	// not also appear as drifting.
	rows = dropDealsAlreadyInHand(rows, day.AsOf, waiting.dealsPastScan)
	// Whose queue this is, applied to the rows the same way the lane applied it
	// to the query. A row belonging to somebody else is not part of this
	// contact's day, and leaving it in would make a manager's answer to "show me
	// Lena's queue" quietly include rows that are not hers.
	//
	// The waiting rows above already ran through this — they had to, before
	// their crowding was decided — and running them through it again keeps
	// nothing new: each filter is a per-row test, so a row it kept once it keeps
	// again.
	rows, rowNote := s.narrowToScope(ctx, rows, scope, s.taskOwner)
	rows, optional, optionalRefused, optionalNote := s.relationshipChoices(ctx, day, rows, scope)
	refused = append(refused, optionalRefused...)
	rowNote = rowNote.merge(optionalNote)
	// One deal is one row. A deal both the night and the day found arrives
	// twice, and the surviving row keeps the brief's id and score.
	//
	// This runs after the drops above, because they may remove the row that
	// took the brief's id. It runs after the scope, because the brief is the
	// acting reader's. A named owner's page drops every brief row first.
	rows = s.withoutSnoozedRisk(rows)
	rows = foldBriefIntoRisk(rows)
	// Before anything is counted, so a row the reader marked done is gone from
	// the figures as well as from the list.
	rows = dropDone(rows, s.marked, day.AsOf)
	// After Done, so a reminder the reader put down joins no task.
	rows = foldFollowUpsIntoPromises(rows, readerOf(ctx))
	scoped := rowNote.merge(waitNote)
	bounded := boundedSources(day)
	if !s.relationshipsChosen() {
		delete(bounded, sourceDecay)
	}
	// The same rule for the who-is-waiting source, and for the same reason it
	// needed one: it is read beside the assembled day rather than as one of its
	// lanes, so boundedSources never saw it and the page reported it complete
	// however deep the scan had gone.
	if waiting.read {
		bounded[sourceWaiting] = waiting.cut
	}
	// A team's promises are read beside the day too, and a roster cut at its
	// cap leaves teammates past it never asked.
	if s.planCoverage != nil {
		bounded[sourceWeeklyCommitment] = s.planCoverage.Truncated
	}
	s.followUps.bound(bounded)
	// Held before the category narrowing, so a filtered-out source still
	// reports what it had. Counting after it erased those sources from reach
	// entirely — a rep narrowing to meetings would read "no tasks" rather than
	// "tasks, not shown", and a filtered-out source that hit its bound took its
	// more_available signal out with it.
	considered := rows
	// Which of these the night had not seen, stamped over EVERY candidate rather
	// than the cut page, because `changed_since_brief` is one of the narrowings
	// below and a filter cannot read a flag set after it runs.
	//
	// One pass serving both the filter and the drawing is what stops the door and
	// the count disagreeing — the defect these two filter values exist to fix. It
	// costs one comparison per row against an instant this call already holds.
	rows = markChangedSinceBrief(rows, s.briefCutoff)
	// Queue filters do not hide Focus candidates. Explicitly chosen reconnections
	// are admitted beside ordinary current work.
	focusRows := dropDone(foldRoutineDecisionsBounded(rows, bounded),
		s.marked, day.AsOf)
	focus := focusOf(focusRows, considered, day.AsOf, readerOf(ctx))
	// Ordinary pins order the queue without changing Focus eligibility.
	rows = applyPins(rows, s.pinned)
	// The fold, skipped for a narrowing that IS opening the group — foldAndRepin's
	// own rule, and the reason it is conditional at all.
	//
	// `opensTheDeck` rather than `narrowed`, because the two link-only values are
	// narrowings that are not that request. A reader asking what changed overnight
	// asked about freshness and can be owed decisions; answering with a hundred
	// alike rows the unfiltered page draws as one would make the door show more
	// than the count that sent them — the same disagreement in the other
	// direction.
	//
	// BEFORE the narrowing, so the filter judges the rows this page will actually
	// draw. A fold MINTS a row, so filtering first left the members to be tested
	// and the group they became untested: an incident group whose members were all
	// stale reached a page asking only for what changed, because the three rows the
	// filter had approved were replaced afterwards by one it never saw.
	drawn := dropDone(s.foldAndRepin(rows, bounded), s.marked, day.AsOf)
	if !opensTheDeck(filter) && !opensTheDeck(s.view) {
		rows = drawn
	}
	rows = keepInView(rows, s.view, filter)
	narrowed := filter != "" && filter != string(crmcontracts.WorklistFilterAll)
	if narrowed {
		rows = keepFiltered(rows, crmcontracts.WorklistFilter(filter))
	}
	// A Done being checked asks which rows this day draws, not for a page.
	if s.marked.probe != nil {
		s.marked.probe(slices.Concat(rows, s.riskInTail(ctx, day.AsOf, bounded, rows), s.waitingInTail(ctx, day.AsOf, bounded)))
		return crmcontracts.Worklist{}
	}
	// Cut to the page BEFORE explaining and counting. Ranking the whole set and
	// then slicing left the last returned row comparing itself against a row the
	// caller never received, and the summary describing a queue longer than the
	// one on screen.
	//
	// The resume happens inside the same cut, between the sort and the slice: the
	// candidate order does not depend on `limit` — crowding is marked above, over
	// the whole narrowed set — so page two weighs exactly what page one weighed
	// and continues it rather than re-deciding it.
	// What never answered, assembled ONCE and used twice: the page names these
	// lanes to the reader, and the readings below refuse to state exact figures
	// over them. Two derivations of one list could disagree about whether the
	// day was wholly seen.
	//
	// Both halves are needed, and missing the second half is the defect this
	// shape exists to prevent. `unavailable(day)` reads the assembled day's own
	// omitted lanes; the who-is-waiting and owed-leads sources are read BESIDE
	// that day and are absent from it. Those two are precisely what
	// `buyer_replies` and `prospecting` count, so leaving them out let a refused
	// lane print a confident zero — the one direction these figures must never
	// fail in.
	missing := s.worklistRefusals(ctx, day, refused, besideTheDay, scoped)
	// Ranked ONCE, here, whichever way this page is served. A frozen walk takes
	// its sequence from the snapshot and a fresh read takes it from this sort,
	// but both need the comparator to have run: the snapshot's order IS a
	// previous run of it, and the identities it stores were minted from one.
	// How much of one kind this reader meets before they meet the others,
	// decided over the rows that actually survive to the page: the folds above
	// turn several rows into one, and a group is one thing to read rather than
	// the three it was assembled from.
	rows = markCrowding(rows)
	sortByRank(rows)
	shown, more, reached, walk, rest, tailFailed := s.cut(ctx, rows, limit, cursor, scope, filter, day, bounded, missing)
	// A walk this reader named and cannot continue — expired, somebody else's,
	// or minted under another question. It cannot be answered with a page: an
	// empty queue on this surface means the day is clear, so an expired walk
	// would tell a rep their morning was done. The projection answers no error,
	// so the refusal rides on the value and Worklist raises it.
	// RENDERED IN THE ORDER THE PAGER CHOSE, never re-sorted. A fresh page was
	// cut from the ranking above; a frozen walk's sequence is a previous run of
	// that same comparator, and running it again here would return the reader's
	// own rows in today's order rather than the one they were shown.
	// Already stamped, above the narrowing: `shown` is a slice of those same rows,
	// so it carries the flags the `changed_since_brief` filter read. Stamping
	// again here would be a second answer to one question, and the page's copy
	// would be the one a reader sees while the filter used the other.
	ordered := renderInOrder(stampAsOf(shown, day.AsOf), readerOf(ctx))
	bands := bandsOf(ordered)
	counts := withTotals(countsOf(considered, shown, bounded), considered, bounded, s.exactSources(day, scope, considered), missing, scoped)
	out := crmcontracts.Worklist{
		AsOf:                               day.AsOf,
		Queue:                              ordered,
		Focus:                              &focus,
		OptionalRelationships:              &optional,
		OptionalRelationshipsMoreAvailable: new(boundedSources(day)[sourceDecay]),
		// The headings, in draw order, over the rows this page actually holds.
		Bands: &bands,
		// The bar is re-derived rather than threaded out of classifyDay: it is a
		// pure function of the same day this call already holds, so the two
		// cannot disagree, and threading it would change a signature twenty-odd
		// callers spell.
		// The DAY, not this page: `considered` is every candidate weighed, and
		// the sentence's own `total` has always been that scope. Counting the
		// bands over `shown` printed one page's four figures beside the day's
		// fifth, in a sentence shaped like a breakdown of the total.
		Summary:            walk.statedOver(summarize(summaryPopulation(considered, rows, s.view, filter), materialBarOf(day, s.money))),
		SourcesUnavailable: missing,
		// Said on the page rather than per source: the cap is a bound on the
		// ROSTER the scope resolves against, so what it cut is a colleague's
		// whole queue across every lane rather than the tail of any one of them.
		ScopeTruncated: truncationOf(scoped),
		// `considered` is every candidate this read weighed, `shown` what
		// survived folding and the cut. Both are already in hand, so no figure
		// here costs a query that could disagree with the page it describes.
		Reach: reachOf(considered, shown, bounded),
		// The same accounting per kind of work. Both read the same two
		// snapshots, so the per-source and per-category figures are two views of
		// one answer rather than two answers.
		Counts: counts,
		// The outcome figures beside the per-kind tallies, over the same
		// snapshot: what the day's work is worth rather than how much of it
		// there is.
		//
		// It takes the SAME withheld list the page publishes, so the strip cannot
		// state a clear day over a lane this reader was refused. Sharing the value
		// also shares its DSR suppression, which is correct here rather than
		// merely convenient: DSR rows classify as `system` and feed none of the
		// four readings, so a suppressed DSR lane hides no work these figures
		// count. A lane whose rows DID feed one would have to be named.
		Readings: withDecisionsTotal(readingsOf(considered, drawn, s.view, bounded, missing), counts),
	}
	s.echoAsked(&out, filter)
	// The token for the row this page stopped on, minted ONLY when there is more
	// behind it. A cursor on a final page invites one more request that can only
	// answer empty, and a client walking until the cursor disappears would never
	// stop.
	//
	// Fingerprinted with `s.taskOwner`, the same resolved owner the two
	// narrowing passes above read. Taking it from the request instead would let
	// the token and the rows it continues disagree about whose queue this is.
	//
	// The position is how far into THIS read's ranking the page got — where the
	// cut landed, not a running total of rows handed out. The two differ the
	// moment the day moves between pages, and a running total would push the
	// offset past the work still owed.
	if (more && len(shown) > 0) || (!more && rest != nil) {
		token := encodeCursor(reached, scope, askedFor(s.view, filter), s.taskOwner, walk, rest)
		out.NextCursor = &token
	}
	out.SourcesUnavailable = append(out.SourcesUnavailable, s.stampSources(tailFailed)...)
	// What has happened to this walk since it started, where there is a walk to
	// say it about. A first page that froze nothing states nothing: the fields
	// would be a claim about a walk that does not exist.
	if state := walk.state(); state != nil {
		out.Walk = state
	}
	return out
}

func (s *Service) worklistRefusals(ctx context.Context, day crmcontracts.Attention,
	refused []crmcontracts.WorklistSourceUnavailable, besideTheDay []*crmcontracts.WorklistSourceUnavailable,
	scoped scopeNote,
) []crmcontracts.WorklistSourceUnavailable {
	missing := append(unavailable(ctx, day), refused...)
	for _, refusal := range besideTheDay {
		if refusal != nil {
			missing = append(missing, *refusal)
		}
	}
	return withRosterRefusal(s.stampSources(missing), scoped)
}

// rankedWaits ranks the customers waiting on us, newest wait last.
//
// Longest wait first, so the few that LEAD are the ones most likely to have
// been forgotten rather than whichever the database returned first.
//
// NARROWED BEFORE THE CROWDING MARK, through the same filters every other
// source is narrowed by. Crowding is a fact about position — the ninth wait on
// THIS page — so marking it over rows the scope then removes would demote a
// reader's second waiting customer for standing behind seven of a colleague's.
//
// One spelling for one rule. This used to judge ownership itself, in terms of
// the WaitingCustomer rather than the ranked row, which is how the two ended up
// disagreeing: a named owner's queue dropped every wait because the caller's
// filter could not see an owner this loop could.
func (s *Service) rankedWaits(
	ctx context.Context, waiting waitingRead, asOf time.Time, scope string,
) ([]ranked, scopeNote) {
	waits := make([]ranked, 0, len(waiting.rows))
	for _, customer := range waiting.rows {
		waits = append(waits, classifyWaiting(customer, asOf))
	}
	sort.SliceStable(waits, func(i, j int) bool {
		return waits[i].occurredAt.Before(waits[j].occurredAt)
	})
	return s.narrowToScope(ctx, waits, scope, s.taskOwner)
}

// pageLimit is the page a requested limit gets: the default when none was
// asked, and never past the largest page.
func pageLimit(limit int) int {
	if limit <= 0 {
		return worklistPage
	}
	return min(limit, worklistMaxPage)
}

// cut is the page this read answers. Home's shape is the day's meetings, which
// its schedule draws beside Focus. It also holds every row that comes due
// before Home's kept answer ends, which tells Home when to read again. No walk
// is frozen and no tail is read.
func (s *Service) cut(
	ctx context.Context, rows []ranked, limit int, cursor worklistCursor, scope, filter string,
	day crmcontracts.Attention, bounded map[crmcontracts.WorklistItemSource]bool,
	missing []crmcontracts.WorklistSourceUnavailable,
) ([]ranked, bool, int, walkState, *backlogCursor, []crmcontracts.WorklistSourceUnavailable) {
	if s.homeAllRows {
		return rows, false, 0, walkState{}, nil, nil
	}
	if s.homeShape {
		var drawn []ranked
		for _, row := range rows {
			due := row.item.DueAt
			comesDue := !deadline.Passed(due, day.AsOf) && deadline.Passed(due, day.AsOf.Add(homecache.Life))
			if row.item.Source == sourceMeeting || comesDue {
				drawn = append(drawn, row)
			}
		}
		return drawn, false, 0, walkState{}, nil, nil
	}
	shown, more, reached, walk := s.pageOf(
		ctx, rows, limit, cursor, scope, askedFor(s.view, filter), unreadSources(missing), day.AsOf)
	shown, rest, tailFailed := s.withTail(ctx, tailPage{scope, filter, day, bounded, cursor.Params == "", nil}, shown, more, limit, cursor.Rest, rows)
	return shown, more, reached, walk, rest, tailFailed
}

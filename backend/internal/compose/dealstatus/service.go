// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/mailcoverage"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The descending timeline holds scheduled rows before recent past ones.
const timelineWindow = 25

// modelCallFloor is the one clock in an otherwise fact-keyed cache, and it
// bounds MODEL CALLS rather than the card's freshness.
//
// A deal whose facts churn on every read — a live mail thread, a room somebody
// is typing in — would otherwise pay for a model call on every page load. Below
// this age the card is rewritten deterministically instead: the reader still
// sees the change immediately, and generated_by tells them a composition wrote
// it. Serving the STALE card here would be the mistake an hourly refresh makes,
// which is describing the deal as it was before the thing that just happened.
const modelCallFloor = 5 * time.Minute

// ModelCallFloor is modelCallFloor for the Home sentence, which shares it: one
// deal costs one model call in the window whichever writer asks.
const ModelCallFloor = modelCallFloor

// laneDeadline caps the model call. The card is read inline on the deal page
// and the API's write window is 30s, so the lane must give up early enough
// that the deterministic floor still answers within it.
const laneDeadline = 15 * time.Second

// Service gathers the facts, writes the card, and caches it per reader.
type Service struct {
	pool             *pgxpool.Pool
	deals            *deals.Store
	activities       *activities.Store
	rooms            *dealrooms.Store
	seatsOf          SeatReader
	seatBatch        SeatBatchReader
	mailCoverage     mailcoverage.Reader
	managerStandings ManagerStandings
	lane             Completer
	routingVersion   func() string
	now              func() time.Time
	// queueStanding queues the recompute of a deal's stored standing in the
	// caller's transaction. Nil queues nothing.
	queueStanding func(ctx context.Context, tx pgx.Tx, deal ids.UUID) error
	// homeRow builds the Home row the card carries beside its own reading.
	homeRow HomeRowReader
}

// NewService binds the reads. Each store carries its own gates.
func NewService(pool *pgxpool.Pool, d *deals.Store, a *activities.Store, r *dealrooms.Store, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, deals: d, activities: a, rooms: r, now: now}
}

// WithStandingQueue binds the queue a set-aside writes to, in its transaction.
func (s *Service) WithStandingQueue(queue func(ctx context.Context, tx pgx.Tx, deal ids.UUID) error) *Service {
	s.queueStanding = queue
	return s
}

// WithSeats binds the read that says who is on the deal. Without it the card
// is written from the deal and its timeline alone, which is what it did before
// the seats were reachable — a working card that cannot name a first move on a
// deal nobody has contacted yet.
func (s *Service) WithSeats(read SeatReader) *Service {
	s.seatsOf = read
	return s
}

// WithLane binds the deal_health lane that writes the card's words. Without
// it every card is the deterministic floor, which is a working card.
// routingVersion is read per card, so a rebind moves the fingerprint.
func (s *Service) WithLane(lane Completer, routingVersion func() string) *Service {
	s.lane = lane
	s.routingVersion = routingVersion
	return s
}

// routing is the binding the card is fingerprinted under; empty with no lane.
func (s *Service) routing() string {
	if s.routingVersion == nil {
		return ""
	}
	return s.routingVersion()
}

// facts are the inputs the card is written from.
type facts struct {
	deal            crmcontracts.Deal
	health          *deals.DealHealth
	timeline        []crmcontracts.Activity
	lastExchange    *crmcontracts.Activity
	contactChecked  bool
	openTasks       []activities.OpenTask
	requests        []crmcontracts.Activity
	currentRequests []crmcontracts.Activity
	// moreTasks says the open-task read was cut at its window, so the count
	// is a floor rather than the number.
	moreTasks    bool
	mailCoverage *crmcontracts.MailCaptureCoverage
	// nextMeeting is the soonest thing booked with the deal, asked of the
	// database rather than taken off the timeline page: nil means nothing is
	// booked at all, which the timeline could only ever suggest.
	nextMeeting *activities.BookedMeeting
	// reviews are the open tasks the product filed on this deal itself,
	// such as a quiet-deal review. Nobody agreed any of them with the buyer.
	reviews []activities.OpenTask
	// lastHeld is the newest meeting on the deal that took place.
	lastHeld *crmcontracts.Activity
	// followUps are the reader's meetings on this deal owed a follow-up.
	followUps []activities.AwaitingReply
	room      *crmcontracts.DealRoom
	threads   []crmcontracts.DealRoomThread
	// seats are the contacts on the deal with their roles. Empty when nobody is
	// named AND when the reader may not read the stakeholder edge — the card
	// cannot tell those apart and says nothing about seats in either case,
	// which is the honest answer for both.
	seats []Seat
	now   time.Time
	loc   *time.Location
	// lang is the installation's base language, which the model writes the
	// card's summary in: one summary is shared by everyone who opens the deal.
	lang string
	// say words the Next box's fixed sentences for the reader; empty means lang.
	say string

	// coverageRisks are the coverage findings read with the seats; empty when
	// the reader may not read the stakeholder edge, as seats are.
	coverageRisks []CoverageRisk
	// focus, when set, is the one obligation the move must act on.
	focus *focus
}

// focusAllows reports whether the move may rest on this kind of obligation.
func focusAllows(f facts, kind SourceKind) bool { return f.focus == nil || f.focus.Kind == kind }

// Get returns the deal's status card, writing it when no current one is
// cached. A refresh forces the rewrite: the reader asking for a second
// opinion.
func (s *Service) Get(ctx context.Context, dealID ids.DealID, refresh bool) (crmcontracts.DealStatusCard, error) {
	return s.readCard(ctx, dealID, cardReadPolicy{refresh: refresh})
}

// ReadFacts refreshes the card without asking a model.
func (s *Service) ReadFacts(ctx context.Context, dealID ids.DealID) (crmcontracts.DealStatusCard, error) {
	return s.readCard(ctx, dealID, cardReadPolicy{factsOnly: true})
}

type cardReadPolicy struct {
	refresh   bool
	factsOnly bool
}

func (s *Service) readCard(ctx context.Context, dealID ids.DealID, policy cardReadPolicy) (crmcontracts.DealStatusCard, error) {
	// The object question at the entry point. gather below reaches
	// deals.GetDeal, which asks it and the row question both, and that is
	// still what refuses an unreadable deal — but the card is also served
	// from a CACHE keyed on the user, and an admission that lives only in the
	// path that fills the cache is one refactor away from being skipped by
	// the path that reads it.
	//
	// It stays HERE, on the public entry point, rather than moving down into
	// get with the rest of the body: this is the door, and the reason above is
	// about the door being asked rather than about where the work happens.
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return crmcontracts.DealStatusCard{}, err
	}
	card, timeline, err := s.cardAndTimeline(ctx, dealID, policy)
	if err != nil {
		return crmcontracts.DealStatusCard{}, err
	}
	// After the write, never before it, and out of rows the caller already
	// holds. The card is FILED on the deal and read by whoever opens it, while
	// an email summary is assembled out of one reader's own audience and
	// content grants — so a stored card carrying one would hand the writer's
	// access to every later reader. The timeline was gathered under this
	// caller's own scope moments ago and carries the canonical summary they are
	// entitled to, so opening the cited messages costs no further read.
	if err := briefevidence.Attach(ctx, briefevidence.FromActivities(timeline), cardEvidence(&card)); err != nil {
		return crmcontracts.DealStatusCard{}, err
	}
	card, err = s.withSetAside(ctx, dealID, card)
	if err != nil {
		return crmcontracts.DealStatusCard{}, err
	}
	return withRefusedMove(ctx, s.withAdviceEvidence(ctx, dealID, card)), nil
}

// cardEvidence collects the card's citations that could name a message: the
// three prose sections, the verdict's reasons, and the recommended move's own
// basis — which is a different wire shape carrying the same activity.
func cardEvidence(card *crmcontracts.DealStatusCard) []briefevidence.Target {
	targets := briefevidence.FromSentences(card.Story.Sentences)
	for _, section := range []*crmcontracts.DealStatusCardSection{card.Blocker, card.Buyer} {
		if section != nil {
			targets = append(targets, briefevidence.FromSentences(section.Sentences)...)
		}
	}
	if card.Verdict != nil {
		targets = append(targets, briefevidence.FromSentences(card.Verdict.Because.Sentences)...)
	}
	if card.Next != nil {
		targets = append(targets, briefevidence.FromDealMove(card.Next.Evidence)...)
	}
	return targets
}

// Card and timeline share the same scoped source read.
// cacheVerdict says what to do with the stored card.
type cacheVerdict struct {
	// card is served as-is when serve is true: the facts have not moved.
	card  crmcontracts.DealStatusCard
	serve bool
	// askModel is false when the facts moved but a model call is inside the
	// floor. The card is still rewritten — deterministically — so the reader
	// sees the change rather than the world as it was.
	askModel bool
}

// decideFromCache reads the stored card and says whether it still stands.
func (s *Service) decideFromCache(
	ctx context.Context, userID ids.UserID, dealID ids.DealID, fingerprint string, policy cardReadPolicy, now time.Time,
) cacheVerdict {
	if policy.refresh {
		return cacheVerdict{askModel: true}
	}
	// One floor per deal across both writers.
	held := s.withinFloor(ctx, dealID, now)
	cached, found, err := s.cached(ctx, userID, dealID)
	if err != nil || !found {
		// A cache that cannot be read is a miss, never a failed request: the
		// card is derived content and writing it again is the whole fallback.
		return cacheVerdict{askModel: !held}
	}
	if cached.Fingerprint == fingerprint && (policy.factsOnly || !cached.FactsOnly) {
		return cacheVerdict{card: cached.Card, serve: true}
	}
	if cached.FactsOnly {
		// The call floor counts from a model call, and this card made none. The
		// model it skipped is still owed, so a facts-only rewrite stays marked.
		return cacheVerdict{askModel: !held}
	}
	return cacheVerdict{askModel: !held && now.Sub(cached.GeneratedAt) >= modelCallFloor}
}

// write asks the lane for the card's words and falls back to the floor. A
// refused, absent or over-budget lane is the declared degrade posture, not an
// error to surface: the reader gets the deterministic card and generated_by
// says so.
// The second return says the lane FAILED, as opposed to being absent or held
// back by the call floor. Both of those produce the same card, and only the
// first is a reason not to cache it: a lane nobody wired will answer no
// differently next time, so its floor is the real answer and belongs in the
// cache, while a lane that timed out will.
func (s *Service) write(
	ctx context.Context, f facts, mv crmcontracts.DealStatusCardMove, in StatusInput, askModel bool,
) (card crmcontracts.DealStatusCard, laneFailed bool) {
	floor := composeDeterministic(f, mv)
	if s.lane == nil || !askModel {
		return floor, false
	}
	// A deal with nothing to cite cannot be written by the model, so it is not
	// asked. Every story sentence must carry a citation that resolves against
	// the timeline or the open tasks (keepGrounded), and ParseStatus refuses a
	// reply whose story is then empty — so with neither, the lane's answer is
	// discarded whatever it says. Asking anyway spent a model call and up to
	// laneDeadline of the reader's wait to arrive at the floor that was
	// already in hand.
	//
	// This is a REFUSAL TO ASK, not a new degrade: the card served here is the
	// same floor the same deal got before, and generated_by already says
	// deterministic. What changes is that the reader gets it at once.
	if len(citableIDs(in)) == 0 {
		return floor, false
	}
	laneCtx, cancel := context.WithTimeout(ctx, laneDeadline)
	defer cancel()
	// The deal the card is about. Its request carries the deal's own timeline —
	// the buyer's words, quoted — so an erasure reaching a contact on this deal
	// reaches these payloads through the deal it names.
	written, err := s.ask(ai.WithSubject(laneCtx, ids.From[ids.DealKind](ids.UUID(f.deal.Id)).Ref(), in.Deal.Name),
		in, f.lang)
	if err != nil {
		// The degrade is declared, but a SILENT one is indistinguishable from
		// a lane nobody wired: the reader sees a deterministic card either
		// way, and only this line says which. It carries the reason rather
		// than the reply, because the reply is the buyer's words.
		slog.WarnContext(ctx, "deal status fell back to the deterministic card",
			"deal_id", f.deal.Id.String(), "reason", err)
		return floor, true
	}
	return foldWritten(floor, written, f, mv), false
}

func (s *Service) ask(ctx context.Context, in StatusInput, lang string) (WrittenStatus, error) {
	resp, err := ai.Ask(ctx, s.lane, StatusRequest(in, lang), func(text string) error {
		_, err := ParseStatus(text, in)
		return err
	})
	if err != nil {
		return WrittenStatus{}, err
	}
	return ParseStatus(resp.Text, in)
}

func (s *Service) gather(ctx context.Context, dealID ids.DealID) (facts, error) {
	var out facts
	err := database.WithSnapshot(ctx, s.pool, func(ctx context.Context) error {
		// Each read plans for longer than it runs, so the reads keep generic plans.
		return database.ReuseGenericPlans(ctx, func(ctx context.Context) (err error) {
			out, err = s.gatherSnapshot(ctx, dealID)
			return err
		})
	})
	return out, err
}

func (s *Service) gatherSnapshot(ctx context.Context, dealID ids.DealID) (facts, error) {
	f := facts{now: s.now()}
	deal, err := s.deals.GetDeal(ctx, dealID, storekit.LiveOnly)
	if err != nil {
		return facts{}, err
	}
	f.deal = deal
	health, err := s.deals.DealHealth(ctx, dealID, f.now)
	if err != nil {
		return facts{}, fmt.Errorf("deal status: reading the deal's health: %w", err)
	}
	f.health = &health
	entityType := "deal"
	limit := timelineWindow
	timeline, _, err := s.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &entityType, EntityID: &dealID.UUID, Limit: &limit, CollapseSeatCopies: true, FactsOnly: true,
	})
	if err != nil {
		return facts{}, fmt.Errorf("deal status: reading the deal's timeline: %w", err)
	}
	f.timeline = timeline
	if err := s.gatherLastExchange(ctx, dealID, &f); err != nil {
		return facts{}, err
	}
	requestKind := string(crmcontracts.ActivityKindEmail)
	f.currentRequests, _, err = s.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &entityType, EntityID: &dealID.UUID, Limit: &limit,
		RequestCurrentAsOf: &f.now, Kind: &requestKind, ReadableOnly: true, CollapseSeatCopies: true, FactsOnly: true,
	})
	if err != nil {
		return facts{}, fmt.Errorf("deal status: reading current requests: %w", err)
	}
	f.requests, _, err = s.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &entityType, EntityID: &dealID.UUID, Limit: &limit,
		RequestReviewAsOf: &f.now, Kind: &requestKind, ReadableOnly: true, CollapseSeatCopies: true, FactsOnly: true,
	})
	if err != nil {
		return facts{}, fmt.Errorf("deal status: reading outstanding requests: %w", err)
	}
	// System-minted work is excluded because the card reads an open task as the
	// next step somebody AGREED. A forecast-assurance review or a check-in
	// reminder is the product filing work about the deal, and reading one as an
	// agreed step let housekeeping outrank the advice this card exists to give:
	// a deal three weeks silent was told to go tick off a forecast input. The
	// exclusion is the module's own SQL predicate, so the answer is
	// authoritative rather than a page filtered after it was read.
	owner := ownerOf(f)
	open, more, err := s.activities.ListOpenTasks(ctx, activities.ListOpenTasksInput{
		AsOf:       f.now,
		EntityType: &entityType, EntityID: &dealID.UUID, Limit: timelineWindow,
		ExcludeSystemMinted: true, AssignedToOrNobody: &owner,
	})
	if err != nil {
		return facts{}, fmt.Errorf("deal status: reading the deal's open tasks: %w", err)
	}
	f.openTasks, f.moreTasks = open, more
	if err := s.readReviews(ctx, dealID, &f); err != nil {
		return facts{}, err
	}
	// Asked of the database rather than read off the timeline page above: that
	// page holds 25 rows newest-first, so a busy deal hides its own booked
	// meeting behind newer notes, and the card would tell a rep to arrange what
	// they have already arranged.
	meeting, booked, err := s.activities.NextBookedMeeting(ctx, activities.NextBookedMeetingInput{
		EntityType: entityType, EntityID: dealID.UUID, After: f.now,
	})
	if err != nil {
		return facts{}, fmt.Errorf("deal status: reading the deal's next booked meeting: %w", err)
	}
	if booked {
		f.nextMeeting = &meeting
	}
	if f.followUps, err = s.activities.NextMeetingFollowUpOnDeal(ctx, f.now, dealID.UUID); err != nil {
		return facts{}, fmt.Errorf("deal status: reading the meetings owed a follow-up: %w", err)
	}
	s.gatherMailCoverage(ctx, &f)
	if err := s.gatherRoom(ctx, dealID, &f); err != nil {
		return facts{}, err
	}
	if s.seatsOf != nil {
		committee, err := s.seatsOf(ctx, dealID, f.now)
		if err != nil {
			return facts{}, fmt.Errorf("deal status: reading who is on the deal: %w", err)
		}
		f.seats, f.coverageRisks = committee.Seats, committee.Risks
	}
	if err = s.gatherInstallation(ctx, &f); err != nil {
		return facts{}, err
	}
	return f, nil
}

// gatherRoom reads the deal's room, when there is one, with its conversation.
// A caller without the deal_room grant reads no room; the card then simply
// says nothing about one, which is the truth for them.
func (s *Service) gatherRoom(ctx context.Context, dealID ids.DealID, f *facts) error {
	rooms, _, err := s.rooms.ListRooms(ctx, dealrooms.ListRoomsInput{DealID: &dealID})
	if err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil
		}
		return fmt.Errorf("deal status: reading the deal's room: %w", err)
	}
	if len(rooms) == 0 {
		return nil
	}
	room := rooms[0]
	f.room = &room
	roomID := ids.From[ids.DealRoomKind](ids.UUID(room.Id))
	threads, err := s.rooms.ListThreads(ctx, roomID, nil)
	if err != nil {
		return fmt.Errorf("deal status: reading the room's conversation: %w", err)
	}
	f.threads = threads
	return nil
}

// actingUser resolves the human this card belongs to. That the card is
// per-user IS the security posture, so a principal with no user id has no
// card rather than a shared one.
func actingUser(ctx context.Context) (ids.UserID, error) {
	p, ok := principal.Actor(ctx)
	if !ok || p.UserID == (ids.UUID{}) {
		return ids.UserID{}, fmt.Errorf("the deal status card is per-user and this call carries no user: %w",
			apperrors.ErrPermissionDenied)
	}
	return ids.From[ids.UserKind](p.UserID), nil
}

func (s *Service) gatherLastExchange(ctx context.Context, dealID ids.DealID, f *facts) error {
	entityType := "deal"
	one := 1
	contactRows, _, err := s.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &entityType, EntityID: &dealID.UUID, Limit: &one, InteractionsAsOf: &f.now, CollapseSeatCopies: true, FactsOnly: true,
	})
	if err != nil {
		return fmt.Errorf("deal status: reading the last recorded exchange: %w", err)
	}
	f.contactChecked = true
	if len(contactRows) > 0 {
		f.lastExchange = &contactRows[0]
	}
	meeting := string(crmcontracts.ActivityKindMeeting)
	heldRows, _, err := s.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &entityType, EntityID: &dealID.UUID, Kind: &meeting, Limit: &one,
		InteractionsAsOf: &f.now, CollapseSeatCopies: true, FactsOnly: true,
	})
	if err != nil {
		return fmt.Errorf("deal status: reading the last held meeting: %w", err)
	}
	if len(heldRows) > 0 {
		f.lastHeld = &heldRows[0]
	}
	return nil
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The lanes an installation may not serve at all.
//
// Meetings, deal risk and promises are each bound by compose or left nil, and a
// nil reader means the feed sends NO lane rather than an empty one — "this
// installation does not look here" is a different answer from "there is nothing
// here", and only the first is honest about what was never read.
//
// They live together because they share one shape: read, render, and either
// fill the lane or name it as withheld. Three copies of that in Assemble is
// what pushed it past the length a reader can hold at once.

import (
	"context"
	"errors"
	"log/slog"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// optionalLane is one such lane: whether it is bound, how to read it, and where
// its items and count belong on the answer.
type optionalLane struct {
	name  string
	bound bool
	read  func() ([]crmcontracts.AttentionItem, error)
	// total answers how many there ARE, where the lane can say. Nil means the
	// page length is the whole truth — a lane that is not capped, or one whose
	// source cannot count without reading. Where it is set, the badge beside the
	// title is the total and the cards below it are the page, which is the
	// reading needs_you has always had: a reader with forty must be told forty,
	// then shown the few worth one sitting.
	total func() (int, error)
	into  **[]crmcontracts.AttentionItem
	count **int
}

// collect runs the lane and files its result. An unbound lane is skipped
// entirely, which is what leaves the field absent on the wire.
//
// A refusal names the lane as withheld and a failure names it as failed, on
// separate lists. This caller's access and this installation's health are
// different answers.
//
// Neither fills the lane, so a named lane is absent and uncounted rather than
// empty. That is what lets a failure degrade. The lane cannot read as a quiet
// one, which was the objection that made failing the whole request safer.
func (s *Service) collect(ctx context.Context, l optionalLane, named laneRoll) laneRoll {
	if !l.bound {
		return named
	}
	defer timeStage(ctx, l.name)()
	var items []crmcontracts.AttentionItem
	err := s.degradable(ctx, l.name, laneBudget, func(context.Context) error {
		var err error
		items, err = l.read()
		return err
	})
	switch {
	case errors.Is(err, apperrors.ErrPermissionDenied):
		return named.withheld(l.name)
	case err != nil:
		// Named on the page and recorded here. A lane reported as failed with
		// nothing in the log leaves an operator a warning they cannot act on.
		slog.Log(ctx, laneFailureLevel(ctx), "an optional attention lane failed",
			"lane", l.name, "error", err)
		return named.failed(l.name)
	}
	count := len(items)
	if l.total != nil {
		// The SAME refusal reading the page gets, and asked BEFORE either field
		// is filed. A count is a read of the rows it counts, so a reader refused
		// by it is refused by the page too — answering the lane's error one way
		// and its badge's another would fail the whole feed over a lane the page
		// would simply have withheld, and filing the items first would leave a
		// lane both present and named as omitted.
		err := s.degradable(ctx, l.name+"_count", laneBudget, func(context.Context) error {
			var err error
			count, err = l.total()
			return err
		})
		switch {
		case errors.Is(err, apperrors.ErrPermissionDenied):
			return named.withheld(l.name)
		case err != nil:
			slog.Log(ctx, laneFailureLevel(ctx), "an optional attention lane's count failed",
				"lane", l.name, "error", err)
			return named.failed(l.name)
		}
	}
	*l.into = &items
	*l.count = &count
	return named
}

// laneRoll is the two lists a lane can name itself on, carried together so a
// lane reports on one of them and not both.
type laneRoll struct {
	omitted []crmcontracts.AttentionLanesOmitted
	broken  []crmcontracts.AttentionLanesFailed
}

func (r laneRoll) withheld(lane string) laneRoll {
	r.omitted = append(r.omitted, crmcontracts.AttentionLanesOmitted(lane))
	return r
}

func (r laneRoll) failed(lane string) laneRoll {
	r.broken = append(r.broken, crmcontracts.AttentionLanesFailed(lane))
	return r
}

// optionalLanes describes the optional lanes, in the order they are read.
//
// The meetings window opens at NOW rather than at midnight: a meeting that
// began an hour ago cannot be prepared for, and one that ended would be plainly
// wrong on a lane headed "still ahead".
func (s *Service) optionalLanes(
	ctx context.Context, asOf, until time.Time, out *crmcontracts.Attention,
) []optionalLane {
	lanes := []optionalLane{
		{
			name: "meetings", bound: s.meetings != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				booked, more, err := s.meetingsAhead(ctx, asOf, until)
				if err == nil {
					out.MeetingsMoreAvailable = &more
				}
				return renderEach(booked, meetingItem), err
			},
			into: &out.Meetings, count: &out.Counts.Meetings,
		},
		{
			name: "meetings_unreported", bound: s.meetingsAwaitingOutcome != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// The window ENDS at the reader's own moment, which is where the
				// lane above begins, so a meeting is on exactly one of the two
				// and never on both. Only the upper bound does that work.
				//
				// The lower bound is a fortnight back rather than this morning.
				// The two lanes ask opposite questions and only one of them is
				// about today: what is still ahead expires at midnight, and what
				// nobody has closed off does not. Opening this window at the
				// day's start made an unanswered meeting disappear overnight
				// with its status still unset and nothing left to raise it.
				over, err := s.meetingsOwingAnOutcome(ctx, asOf)
				return renderEach(over, meetingAwaitingOutcomeItem), err
			},
			into: &out.MeetingsUnreported, count: &out.Counts.MeetingsUnreported,
		},
		{
			name: "at_risk", bound: s.atRisk != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				return s.readRisk(ctx, out)
			},
			into: &out.AtRisk, count: &out.Counts.AtRisk,
		},
		{
			name: "commitments", bound: s.commitments != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				due, err := s.commitments.DueBy(ctx, until, plannedCap)
				return renderEach(due, func(promise Commitment) crmcontracts.AttentionItem {
					return commitmentItem(promise, asOf)
				}), err
			},
			total: func() (int, error) { return s.commitments.CountDueBy(ctx, until) },
			into:  &out.Commitments, count: &out.Counts.Commitments,
		},
		{
			name: "did_not_run", bound: s.failed != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				undone, err := s.failed.Failed(ctx, doneCap)
				return renderEach(undone, failedItem), err
			},
			into: &out.DidNotRun, count: &out.Counts.DidNotRun,
		},
		{
			name: "dsr", bound: s.dsrs != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				owed, err := s.dsrs.OpenDueSoonest(ctx, doneCap)
				return renderEach(owed, func(request DSRCase) crmcontracts.AttentionItem {
					return dsrItem(request, asOf)
				}), err
			},
			into: &out.Dsr, count: &out.Counts.Dsr,
		},
		{
			name: sourceNoticeCase, bound: s.noticeCases != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// No window, for the DSR lane's reason: the deadline is the
				// law's and it does not stop running because a case got old.
				// An Art. 14 duty that aged out of this lane would be one the
				// installation had quietly decided not to meet.
				owed, err := s.noticeCases.OpenDueSoonest(ctx, doneCap, s.taskScope, s.taskOwner, s.noticeOwners)
				return renderEach(owed, func(duty NoticeCase) crmcontracts.AttentionItem {
					return noticeCaseItem(duty, asOf)
				}), err
			},
			into: &out.NoticeCases, count: &out.Counts.NoticeCases,
		},
		{
			name: "relationship_decay", bound: s.decay != nil && !s.omitDecay,
			read: func() ([]crmcontracts.AttentionItem, error) {
				lapsed, more, err := s.decay.Lapsed(ctx, s.taskScope, s.taskOwner)
				if err == nil {
					out.RelationshipDecayMoreAvailable = &more
				}
				return renderEach(lapsed, lapsedItem), err
			},
			into: &out.RelationshipDecay, count: &out.Counts.RelationshipDecay,
		},
	}
	return append(lanes, s.operationalLanes(ctx, asOf, out)...)
}

// bookingLane is the reader's own paused booking pages, one card for each.
func (s *Service) bookingLane(ctx context.Context, out *crmcontracts.Attention) optionalLane {
	return optionalLane{
		name: "booking_health", bound: s.bookingHealth != nil,
		read: func() ([]crmcontracts.AttentionItem, error) {
			concerns, err := s.bookingHealth.BookingConcerns(ctx)
			return renderEach(concerns, bookingItem), err
		},
		into: &out.BookingHealth, count: &out.Counts.BookingHealth,
	}
}

// operationalLanes is the second half of the list: what is broken between
// this reader and the world — their mailboxes, their delegated AI work, their
// sends. Split from optionalLanes on the function-length
// ceiling; the shared collect loop walks both halves as one list.
func (s *Service) operationalLanes(
	ctx context.Context, asOf time.Time, out *crmcontracts.Attention,
) []optionalLane {
	return []optionalLane{
		{
			name: "capture_health", bound: s.captureHealth != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				concerns, err := s.captureHealth.CaptureConcerns(ctx)
				return renderEach(concerns, captureItem), err
			},
			into: &out.CaptureHealth, count: &out.Counts.CaptureHealth,
		},
		s.bookingLane(ctx, out),
		s.recipientLane(ctx, out),
		{
			name: "domain_questions", bound: s.domainQuestions != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				questions, err := s.domainQuestions.OpenDomainQuestions(ctx)
				if err == nil {
					out.DomainQuestionsMoreAvailable = new(len(questions) >= DomainQuestionLimit)
				}
				return renderEach(questions, domainQuestionItem), err
			},
			into: &out.DomainQuestions, count: &out.Counts.DomainQuestions,
		},
		{
			name: "ai_work_health", bound: s.aiWork != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// Failures age out with the window; a day is the widest a
				// reader still acts on, and the stalled arm ignores it.
				troubled, err := s.aiWork.Troubled(ctx, asOf.Add(-24*time.Hour), doneCap)
				return renderEach(troubled, aiWorkItem), err
			},
			into: &out.AiWorkHealth, count: &out.Counts.AiWorkHealth,
		},
		{
			name: "notices", bound: s.notices != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// No window: an unread notice waits until its reader settles
				// it — aging out unseen would undo the transport's one
				// promise.
				unread, err := s.notices.Unread(ctx, doneCap)
				if err != nil {
					return nil, err
				}
				kept, err := s.noticesWithoutDecisions(ctx, unread)
				if err == nil {
					out.NoticesMoreAvailable = new(len(unread) >= doneCap)
				}
				return renderEach(kept, noticeItem), err
			},
			into: &out.Notices, count: &out.Counts.Notices,
		},
		{
			name: "introductions", bound: s.introductions != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// No window, for the notices lane's reason turned around: an ask
				// carries its OWN deadline, and the seam orders by it. Aging one
				// out here would hide the request closest to lapsing, which is
				// the one a colleague most needs to see.
				pending, err := s.introductions.Pending(ctx, doneCap)
				return renderEach(pending, introductionItem), err
			},
			into: &out.Introductions, count: &out.Counts.Introductions,
		},
		{
			name: "automation_health", bound: s.automations != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// The same week the bounce lane keeps: a broken rule needs
				// fixing whenever its owner next sits down.
				troubled, err := s.automations.TroubledRuns(ctx, asOf.Add(-7*24*time.Hour), doneCap)
				return renderEach(troubled, automationItem), err
			},
			into: &out.AutomationHealth, count: &out.Counts.AutomationHealth,
		},
		{
			name: "bounces", bound: s.bounces != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// A week, not a day: a dead address needs fixing whenever the
				// rep next sits down, and a bounce that ages out unseen is
				// the invisible failure this lane exists to end.
				undelivered, err := s.bounces.HardBouncesFor(ctx, asOf.Add(-7*24*time.Hour), doneCap)
				return renderEach(undelivered, bounceItem), err
			},
			into: &out.Bounces, count: &out.Counts.Bounces,
		},
		{
			name: "undelivered", bound: s.undelivered != nil,
			read: func() ([]crmcontracts.AttentionItem, error) {
				// The bounce lane's week, for the same reason: a message
				// nobody sent is not less urgent for being a day older, and
				// the sender is the only contact who can decide to send it
				// again.
				parked, err := s.undelivered.ParkedSends(ctx, asOf.Add(-7*24*time.Hour), doneCap)
				return renderEach(parked, parkedItem), err
			},
			into: &out.Undelivered, count: &out.Counts.Undelivered,
		},
	}
}

// renderEach turns one producer's rows into wire items — the loop the lanes
// share, so they differ only in what they read and how a row is drawn.
//
// Never nil: the empty slice rather than a null the contract promised was a list.
func renderEach[T any](rows []T, draw func(T) crmcontracts.AttentionItem) []crmcontracts.AttentionItem {
	items := make([]crmcontracts.AttentionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, draw(row))
	}
	return items
}

// fill files one REQUIRED lane's result: a refusal names the lane, any other
// error is handed back, and success runs the assignment the caller supplied.
//
// The four required lanes each spelled that switch out. They differ only in
// which fields they set, which is what the closure carries — and a lane that is
// broken rather than withheld still fails the whole feed rather than reading as
// a quiet day.
// fill is the required lanes' counterpart, and it still fails the request on a
// broken read.
//
// Not an oversight, and not a different taste about partial data. The fields
// `this_morning`, `needs_you`, `planned` and `done_for_you` are required by the
// contract and pre-initialised empty. A lane named as failed would still serve
// `[]` beside it, and a reader cannot tell that from a quiet day. Degrading
// these needs the contract to let their fields be absent first.
func fill(
	omitted []crmcontracts.AttentionLanesOmitted, name string, err error, assign func(),
) ([]crmcontracts.AttentionLanesOmitted, error) {
	switch {
	case errors.Is(err, apperrors.ErrPermissionDenied):
		return append(omitted, crmcontracts.AttentionLanesOmitted(name)), nil
	case err != nil:
		return omitted, err
	default:
		assign()
		return omitted, nil
	}
}

func (s *Service) readRisk(ctx context.Context, out *crmcontracts.Attention) ([]crmcontracts.AttentionItem, error) {
	owners, err := s.recordOwners(ctx)
	if err != nil {
		return nil, err
	}
	risky, cut, err := s.atRisk.Quiet(ctx, owners)
	if err != nil {
		return nil, err
	}
	out.AtRiskMoreAvailable = &cut
	return renderEach(risky, riskItem), nil
}

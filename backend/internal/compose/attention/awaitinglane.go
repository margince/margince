// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The follow-up reminder: a message the reader sent to a customer that nobody
// has answered once the workspace's follow-up window has passed. The mirror of
// the who-is-waiting lane, read beside the day the way that one is.

import (
	"context"
	"errors"
	"log/slog"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

const (
	sourceAwaitingReply   = "awaiting_reply"
	sourceMeetingFollowUp = "meeting_follow_up"
)

// Awaiting reads the messages the reader sent that nobody has answered.
type Awaiting interface {
	ReviewFollowUps(context.Context, time.Time) ([]AwaitedReply, bool, error)
	// cut reports that the read stopped at its own bound.
	AwaitingReplies(ctx context.Context, asOf time.Time) (rows []AwaitedReply, cut bool, err error)
}

// AwaitedReply is one message the reader sent and is still waiting on.
type AwaitedReply struct {
	DirectCommitment bool
	ActivityID       ids.UUID
	Subject          string
	ThreadKey        string
	SentAt           time.Time
	ContactID        ids.UUID
	CompanyID        ids.UUID
	DealID           ids.UUID
	// Precision says SentAt is a date's anchor when it is day.
	Precision crmcontracts.OccurredPrecision
	// Present when the reader may read the message, which is what the
	// composer drafts the follow-up from.
	EmailSummary *crmcontracts.EmailSummary
}

const activityScope = "activity"

// sent is SentAt read by its precision, which is what a day count needs.
func (a AwaitedReply) sent() occurredday.Moment {
	return occurredday.Moment{At: a.SentAt, DateOnly: occurredday.IsDay(a.Precision)}
}

// followUpRead is the reader's follow-ups, read per request like planRows:
// read says the source ran, cut that it stopped at its bound.
type followUpRead struct {
	rows []ranked
	// promises are the reader's tasks derived from these rows' emails that
	// the planned lane cut (readingFollowUpPromises).
	promises []ranked
	read     bool
	cut      bool
}

// bound records each follow-up source that ran, and whether it hit its cap.
func (f followUpRead) bound(bounded map[crmcontracts.WorklistItemSource]bool) {
	if f.read {
		bounded[sourceAwaitingReply] = f.cut
	}
}

// WithAwaiting binds the follow-up reader. Unbound, the source is absent.
func (s *Service) WithAwaiting(a Awaiting) *Service {
	s.awaiting = a
	return s
}

// readingAwaiting reads the reader's follow-ups onto a per-read copy of the
// service, the way readingPlan carries the plan rows. The rows are the
// reader's own. They ride the reader's own day and the team and all views
// that include it, never a colleague's queue or the unassigned one.
func (s *Service) readingAwaiting(ctx context.Context, asOf time.Time, loc *time.Location) (*Service, []*crmcontracts.WorklistSourceUnavailable) {
	defer timeStage(ctx, "awaiting")()
	scoped := *s
	if s.awaiting == nil || s.taskScope == TasksOwnedBy || s.taskScope == TasksUnassigned {
		return &scoped, nil
	}
	replies, cut, repliesErr := s.readFollowUps(ctx, sourceAwaitingReply, asOf, s.awaiting.AwaitingReplies)
	scoped.followUps = followUpRead{
		rows: make([]ranked, 0, len(replies)),
		read: repliesErr == nil, cut: cut,
	}
	for _, row := range replies {
		scoped.followUps.rows = append(scoped.followUps.rows, classifyAwaiting(row, asOf, loc))
	}
	return &scoped, []*crmcontracts.WorklistSourceUnavailable{repliesErr}
}

func (s *Service) readFollowUps(
	ctx context.Context, source string, asOf time.Time,
	read func(context.Context, time.Time) ([]AwaitedReply, bool, error),
) ([]AwaitedReply, bool, *crmcontracts.WorklistSourceUnavailable) {
	var rows []AwaitedReply
	var cut bool
	err := s.degradable(ctx, source, laneBudget, func(ctx context.Context) error {
		var err error
		rows, cut, err = read(ctx, asOf)
		return err
	})
	switch {
	case errors.Is(err, apperrors.ErrPermissionDenied):
		return nil, false, &crmcontracts.WorklistSourceUnavailable{
			Source: source, Reason: crmcontracts.WorklistSourceUnavailableReasonWithheld,
		}
	case err != nil:
		slog.Log(ctx, laneFailureLevel(ctx), "a follow-up read failed", "source", source, "error", err)
		return nil, false, &crmcontracts.WorklistSourceUnavailable{
			Source: source, Reason: crmcontracts.WorklistSourceUnavailableReasonFailed,
		}
	}
	return rows, cut, nil
}

// classifyAwaiting is one follow-up row. It is the reader's own promise to
// keep the conversation going, so it ranks with promises, below a customer
// who is waiting on them.
func classifyAwaiting(awaited AwaitedReply, asOf time.Time, loc *time.Location) ranked {
	days := calendarDaysSince(awaited.sent(), asOf, loc)
	row := crmcontracts.WorklistItem{
		Id:           awaited.ActivityID.String(),
		Source:       sourceAwaitingReply,
		SourceRecord: subjectOf(activityScope, awaited.ActivityID),
		Category:     crmcontracts.WorklistItemCategoryTasks,
		Level:        levelPromise,
		Consequence:  crmcontracts.WorklistItemConsequenceNone,
		Because: []crmcontracts.WorklistReason{
			reason("you_wrote_last", nil), reason("no_reply_days", daysValue(days)),
		},
		Actions:      []crmcontracts.WorklistItemActions{},
		EmailSummary: awaited.EmailSummary,
		Subject: waitingSubject(WaitingCustomer{
			DealID: awaited.DealID, ContactID: awaited.ContactID, CompanyID: awaited.CompanyID,
		}),
	}
	if awaited.Subject != "" {
		row.Title = &awaited.Subject
	}
	if !awaited.ContactID.IsZero() {
		row.Contact = &crmcontracts.WorklistContactFacts{Id: openapi_types.UUID(awaited.ContactID)}
	}
	if openableSubject(row.Subject) {
		row.Actions = append(row.Actions, crmcontracts.WorklistItemActions(actionOpen))
		// The composer drafts from the message, so only a message the reader
		// may read offers it.
		if row.EmailSummary != nil {
			row.Actions = append(row.Actions, crmcontracts.WorklistItemActionsReply)
		}
	}
	sent := awaited.SentAt
	row.OccurredAt = &sent
	row.OccurredPrecision = precisionOf(&awaited.Precision)
	anchor := openapi_types.UUID(awaited.ActivityID)
	row.Move = conversationMove(anchor, row.EmailSummary, crmcontracts.WorklistMoveDirectionOutbound, asOf)
	return ranked{
		item: row, waitingDays: days, waitingRank: orderingAge(days), occurredAt: sent,
		ownerRef: ownedByWhoeverIsReading(), contact: awaited.ContactID,
	}
}

// The queue already read the message for this reader. Reuse that snapshot
// so an unranked task and a ranked reminder agree about the source.
func conversationMove(anchor openapi_types.UUID, mail *crmcontracts.EmailSummary, direction crmcontracts.WorklistMoveDirection, asOf time.Time) *crmcontracts.WorklistMove {
	move := &crmcontracts.WorklistMove{Action: crmcontracts.WorklistMoveActionDraftReply, ActivityId: &anchor}
	if mail == nil || mail.ActivityId != anchor || mail.Version < 1 {
		return move
	}
	move.Intent = new(crmcontracts.WorklistMoveIntentReply)
	move.WorkId = new("mail:" + anchor.String())
	if direction == crmcontracts.WorklistMoveDirectionOutbound {
		move.Intent = new(crmcontracts.WorklistMoveIntentFollowUp)
		move.WorkId = new("sent:" + anchor.String())
	}
	move.Direction = &direction
	move.Basis = &crmcontracts.WorkEvidenceBasis{Scope: activityScope, Kind: "email", SourceActivityId: anchor, SourceAt: mail.OccurredAt, SourceVersion: &mail.Version, SourcePrecision: mail.OccurredPrecision, EvaluatedAt: asOf, PolicyVersion: "1"}
	return move
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Optional attention lanes read the engines that own their records.
//
// Each is a binding rather than an implementation, which is the point: the
// promises come from the contacts module's claim read, the deal risk from the
// same candidate engine whats_slipping_this_week reads, and the meetings from
// the activities list every other activity surface reads. A lane that derived
// its own answer here would be a second opinion the product would have to keep
// agreeing with.

import (
	"cmp"
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/clock"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// attentionDealFacts reads deal figures through the deals store, under the
// reader's own grants: a deal they may not see is absent from the answer and
// the row simply states less about it.
type attentionDealFacts struct{ store *deals.Store }

func (f attentionDealFacts) Figures(
	ctx context.Context, dealIDs []ids.UUID, zone *time.Location,
) (map[ids.UUID]attention.DealFigures, error) {
	found, err := f.store.FiguresIn(ctx, dealIDs, zone)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]attention.DealFigures, len(found))
	for id, figures := range found {
		out[id] = attention.DealFigures{
			Closed:               figures.Closed,
			StageID:              figures.StageID,
			StageWinProbability:  figures.StageWinProbability,
			OwnerID:              figures.OwnerID,
			AmountMinor:          figures.AmountMinor,
			Currency:             figures.Currency,
			ExpectedCloseDate:    figures.ExpectedCloseDate,
			CloseDateProvisional: figures.CloseDateProvisional,
			WinProbability:       figures.WinProbability,
			CloseOverdue:         figures.CloseOverdue,
		}
	}
	return out, nil
}

// taskFromActivity carries one stored activity across the seam as a task.
//
// A function rather than a loop body so the crossing can be tested without a
// store: every field here is one the activity already held and this seam once
// dropped, and a copy that stops happening is invisible — the lane still
// returns the right NUMBER of rows, each one just quietly missing a fact.
//
// reader is whose reminder the row may be, zero for none. A row whose content
// is withheld is never raised, as the reminder read leaves it out.
func taskFromActivity(row commonapi.Activity, reader ids.UUID, asOf time.Time) attention.Task {
	title, _ := activities.ReaderWords(row)
	if title == "" {
		title = subjectOfActivity(row)
	}
	linkType, linkID := primaryLink(row)
	task := attention.Task{
		LeadResponseEscalation: row.SourceSystem != nil && *row.SourceSystem == leadSLATaskSource, Commitment: row.SourceSystem != nil && *row.SourceSystem == activities.CommitmentTaskSource,
		ID:            ids.UUID(row.Id),
		Subject:       title,
		SystemDisplay: row.SystemDisplay,
		DueAt:         row.DueAt,
		DueHasTime:    row.DueHasTime != nil && *row.DueHasTime,
		DueIntent:     row.DueIntent,
		TaskType:      row.TaskType,
		FollowUpMove:  row.FollowUpMove,
		LinkType:      linkType,
		LinkID:        linkID,
		Takeable:      activities.TakeableTask(row),
		ReminderDue:   contentReadable(row) && activities.ReminderDueFor(row, reader, asOf),
	}
	carryTaskSource(&task, row)
	if contentReadable(row) {
		task.Why = attention.TaskGrounds(row)
	}
	if row.SourceActivityId != nil && (!task.OvernightReview || row.AssigneeId != nil && ids.UUID(*row.AssigneeId) == reader) {
		task.SourceActivityID = new(ids.UUID(*row.SourceActivityId))
	}
	// A shared queue can include tasks assigned to someone else.
	if row.AssigneeId != nil {
		assignee := ids.UUID(*row.AssigneeId)
		task.AssigneeID = &assignee
		request := linkType == entityDeal && row.SourceSystem != nil && *row.SourceSystem == provenance.EmailRequestSource
		if (task.Commitment || request) && task.SourceActivityID != nil && !reader.IsZero() && reader == assignee && contentReadable(row) {
			task.PersonalSource = row.SourceSystem
		}
	}
	if row.Version != nil {
		version := int64(*row.Version)
		task.Version = &version
	}
	return task
}

// carryTaskSource sets what a task's source system and id say about the work it is.
func carryTaskSource(task *attention.Task, row commonapi.Activity) {
	if row.SourceSystem == nil || row.SourceId == nil {
		return
	}
	task.WebsiteInquiry = provenance.IsWebsiteInquiryTask(*row.SourceSystem, *row.SourceId)
	task.OvernightReview = *row.SourceSystem == provenance.OvernightReconcileSource
	task.HolderReview = *row.SourceSystem == provenance.HolderReviewTaskSource
	if row.HeldConversationAnswers != nil {
		task.HeldAnswers = *row.HeldConversationAnswers
	}
}

func contentReadable(row commonapi.Activity) bool {
	return row.ContentState == nil || *row.ContentState != commonapi.ActivityContentStateWithheld
}

// attentionOverdue counts overdue tasks per assignee for the team board.
//
// A second reader over the same table attentionTasks lists from, and the reason
// is the bound rather than the rows: that lane stops at a dozen, so a board that
// counted its answer would report every loaded rep as holding exactly twelve.
// The store's aggregate is unbounded and answers the count itself.
type attentionOverdue struct{ store *activities.Store }

func (o attentionOverdue) OverduePerAssignee(ctx context.Context, asOf time.Time) (map[ids.UUID]int, error) {
	rows, err := o.store.OverdueLoadByAssignee(ctx, asOf)
	return taskLoadMap(rows, err)
}

func (o attentionOverdue) CommitmentsDuePerAssignee(ctx context.Context, asOf time.Time) (map[ids.UUID]int, error) {
	rows, err := o.store.CommitmentLoadByAssignee(ctx, asOf)
	return taskLoadMap(rows, err)
}

func taskLoadMap(rows []activities.OverdueLoad, err error) (map[ids.UUID]int, error) {
	if err != nil {
		return nil, err
	}
	per := make(map[ids.UUID]int, len(rows))
	for _, row := range rows {
		per[row.OwnerID] = row.Overdue
	}
	return per, nil
}

// attentionPins reads the acting reader's own pinned rows.
//
// A pass-through in its own transaction: the rows are the module's and the
// identity they carry is the client's, so nothing is translated here beyond the
// vocabulary each side owns.
type attentionPins struct {
	pool  *pgxpool.Pool
	store *activities.Store
}

func (p attentionPins) PinnedRows(ctx context.Context) (map[attention.RowRef]bool, error) {
	var out map[attention.RowRef]bool
	err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		pinned, err := p.store.PinnedRows(ctx, tx)
		if err != nil {
			return err
		}
		out = make(map[attention.RowRef]bool, len(pinned))
		for ref := range pinned {
			out[attention.RowRef{Source: ref.Source, RowID: ref.RowID}] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// newAttentionService is the feed at its production scan bounds.
func newAttentionService(pool *pgxpool.Pool, svc *approvals.Service, now clock.Clock) *attention.Service {
	return newAttentionServiceCapped(pool, svc, now, laneScanCaps{})
}

// NewAttentionService is newAttentionService for a test outside this package.
//
//nolint:revive // confusing-naming: a rename would touch each test of the feed for no reader's gain.
func NewAttentionService(pool *pgxpool.Pool, svc *approvals.Service, now clock.Clock) *attention.Service {
	return newAttentionService(pool, svc, now)
}

// laneScanCaps lowers the feed's scan bounds, so a test crosses one by seeding a
// few rows past it rather than the whole production bound. Zero keeps the constant.
type laneScanCaps struct {
	slipping, decisionCensus int
}

func (c laneScanCaps) slippingLimit() int { return cmp.Or(c.slipping, slippingScanLimit) }

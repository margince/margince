// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package correspondence reads customer mail for the worklist, home review and lead drafts.
package correspondence

import (
	"context"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// FollowUps binds the follow-up lane to the activities module's own
// gated read, and names each row's message so the composer can draft from it.
//
// Both scans reuse their generic plans (database.ReuseGenericPlans). Each spells
// its kind, direction and meeting status as literals, so its partial indexes
// hold without the bound values. Each caps with a literal LIMIT.
type FollowUps struct {
	Activities *activities.Store
}

// AwaitingReplies keeps sent messages that still need a reply.
func (w FollowUps) AwaitingReplies(ctx context.Context, asOf time.Time) ([]attention.AwaitedReply, bool, error) {
	return w.sent(ctx, asOf, w.Activities.AwaitingReplies)
}

func (w FollowUps) sent(ctx context.Context, asOf time.Time, read func(context.Context, time.Time) ([]activities.AwaitingReply, int, error)) ([]attention.AwaitedReply, bool, error) {
	var rows []activities.AwaitingReply
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		rows, _, err = read(ctx, asOf)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	cut := len(rows) >= activities.AwaitingReplyScanCap
	rows = slices.DeleteFunc(rows, func(row activities.AwaitingReply) bool { return row.CalendarReminder })
	summaries := map[ids.UUID]crmcontracts.EmailSummary{}
	if len(rows) > 0 {
		sent := make([]ids.UUID, 0, len(rows))
		for _, row := range rows {
			sent = append(sent, row.ActivityID)
		}
		if summaries, err = EmailSummariesReusingPlans(ctx, w.Activities, sent, asOf); err != nil {
			return nil, false, err
		}
	}
	return awaitedRows(rows, summaries), cut, nil
}

func awaitedRows(rows []activities.AwaitingReply, summaries map[ids.UUID]crmcontracts.EmailSummary) []attention.AwaitedReply {
	out := make([]attention.AwaitedReply, 0, len(rows))
	for _, row := range rows {
		awaited := attention.AwaitedReply{
			DirectCommitment: row.DirectCommitment, Recipients: row.Recipients,
			ActivityID: row.ActivityID, Subject: row.Subject, SentAt: row.SentAt, ThreadKey: row.ThreadKey,
			ContactID: row.ContactID, CompanyID: row.CompanyID, DealID: row.DealID,
			Precision: crmcontracts.OccurredPrecision(row.Precision),
		}
		if summary, ok := summaries[row.ActivityID]; ok {
			awaited.EmailSummary = &summary
		}
		out = append(out, awaited)
	}
	return out
}

// MeetingFollowUps finds meetings where the reader still owes a follow-up.
func (w FollowUps) MeetingFollowUps(ctx context.Context, asOf time.Time) ([]attention.AwaitedReply, bool, error) {
	var rows []activities.AwaitingReply
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		rows, err = w.Activities.MeetingsAwaitingFollowUp(ctx, asOf)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return awaitedRows(rows, nil), len(rows) >= activities.AwaitingReplyScanCap, nil
}

// ReviewFollowUps includes promises to contacts who have no account or deal.
func (w FollowUps) ReviewFollowUps(ctx context.Context, at time.Time) ([]attention.AwaitedReply, bool, error) {
	return w.sent(ctx, at, w.Activities.ReviewFollowUps)
}

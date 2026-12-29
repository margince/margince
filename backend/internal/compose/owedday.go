// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/weekly"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	financeapi "github.com/margince/margince/backend/internal/contracts/finance"
	"github.com/margince/margince/backend/internal/modules/finance"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// OwedDay reads each part of the day from the service that owns it.
type OwedDay struct {
	Attention *attention.Service
	Weekly    *weekly.Engine
	Pool      *pgxpool.Pool
}

// DayPage indexes one queue so panels can share a task without duplicating it.
type DayPage struct {
	briefapi.Worklist
	BySource map[briefapi.WorklistItemSource][]int
}

// Briefing points each panel into the ordered queue. Linking a task to a deal never
// gives the deal a second copy to complete or rank.
func (d OwedDay) Briefing(ctx context.Context, limit int, cursor string) (DayPage, error) {
	live, err := d.Attention.BriefingWork(ctx, limit, cursor)
	if err != nil {
		return DayPage{}, err
	}
	out := DayPage{Worklist: live, BySource: make(map[briefapi.WorklistItemSource][]int)}
	for i, item := range live.Queue {
		out.BySource[item.Source] = append(out.BySource[item.Source], i)
	}
	return out, nil
}

// MilestoneCursor preserves the order of events that happened at the same time.
type MilestoneCursor struct {
	Won      bool
	Occurred time.Time
	Event    ids.UUID
}

// MilestonePage carries the position needed to continue a partial day.
type MilestonePage struct {
	Rows []briefapi.HomeMilestone
	Next *MilestoneCursor
}

// Milestones pages through wins and losses without changing the deals.
func (d OwedDay) Milestones(ctx context.Context, now time.Time, after *MilestoneCursor) (MilestonePage, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return MilestonePage{}, err
	}
	var page MilestonePage
	err := database.WithTx(ctx, d.Pool, func(tx pgx.Tx) error {
		var batch pgx.Batch
		if err := queueMilestonePage(ctx, tx, &batch, now, after, 31, &page.Rows); err != nil {
			return err
		}
		return tx.SendBatch(ctx, &batch).Close()
	})
	if err != nil {
		return MilestonePage{}, err
	}
	if len(page.Rows) > 30 {
		page.Rows = page.Rows[:30]
		last := page.Rows[len(page.Rows)-1]
		page.Next = &MilestoneCursor{Won: last.Kind == dealStatusWon, Occurred: last.OccurredAt, Event: ids.UUID(last.EventId)}
	}
	return page, nil
}

// Payments preserves the payment service's visibility rules.
func (d OwedDay) Payments(ctx context.Context, cursor *string, limit *int) (financeapi.CustomerPayments, error) {
	return finance.NewStore(InstallationDB(d.Pool), FinanceRates()).CustomerPayments(ctx, cursor, limit)
}

// Morning reads the current briefing without asking for a new one.
func (d OwedDay) Morning(ctx context.Context) (briefapi.HomeDeals, error) {
	return d.Attention.HomeDeals(ctx)
}

// Completed keeps handled items separate from outstanding work.
func (d OwedDay) Completed(ctx context.Context, cursor *string) (briefapi.HandledForYou, error) {
	return d.Attention.HandledForYou(ctx, cursor)
}

// Team applies the team board's existing access checks.
func (d OwedDay) Team(ctx context.Context) (briefapi.TeamBoard, error) {
	return d.Attention.TeamBoard(ctx)
}

// Week uses the saved review for the requested week.
func (d OwedDay) Week(ctx context.Context, start *time.Time) (weekly.Review, error) {
	return d.Weekly.LatestReview(ctx, start)
}

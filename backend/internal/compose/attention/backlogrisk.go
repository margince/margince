// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The at-risk deals below the ranked rows. The lane reads two sweeps of fifty;
// the tail reads the same candidate set as one predicate, by expected close.

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/compose/worklistsnap"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RiskBacklog continues the at-risk deals past the lane's sweeps. OPTIONAL:
// unbound, scrolling ends at the ranked rows for the at-risk source.
type RiskBacklog interface {
	// RiskAfter reads up to limit at-risk deals after a position, by expected
	// close, earliest first and undated last, each with the position after
	// it. more says deals lie past the batch.
	RiskAfter(ctx context.Context, asOf time.Time, owners *storekit.OwnerSet, after string, limit int) (
		deals []Positioned[RiskyDeal], more bool, err error)
	// RiskAmong answers which of these deals are at risk under owners.
	RiskAmong(ctx context.Context, asOf time.Time, owners *storekit.OwnerSet, deals []ids.UUID) (map[ids.UUID]bool, error)
}

// WithRiskBacklog binds the at-risk continuation, an option for the reason
// WithWaiting is one.
func (s *Service) WithRiskBacklog(b RiskBacklog) *Service {
	s.backlog.risk = b
	return s
}

// moreRisk reads the next at-risk deals as of the walk's own instant. A deal's
// place in the tail is its expected close date. It is drawn as the lane draws
// it: labelled, priced and judged against the ranked day's material bar.
func (s *Service) moreRisk(ctx context.Context, page tailPage, walk tailWindow, after string, limit int) (tailBatch, error) {
	owners, err := s.recordOwners(ctx)
	if err != nil {
		return tailBatch{}, err
	}
	read, more, err := s.backlog.risk.RiskAfter(ctx, walk.AsOf, owners, after, limit)
	if err != nil {
		return tailBatch{}, err
	}
	items := make([]briefapi.AttentionItem, len(read))
	subjects := make([]*commonapi.AttentionSubject, len(read))
	for i, deal := range read {
		items[i] = riskItem(deal.Row)
		subjects[i] = items[i].Subject
	}
	if err := s.labelSubjects(ctx, subjects); err != nil {
		return tailBatch{}, err
	}
	money, err := s.priceTheDay(ctx, briefapi.Attention{AsOf: walk.AsOf, AtRisk: &items})
	if err != nil {
		return tailBatch{}, err
	}
	dealIDs := make([]ids.UUID, len(read))
	for i, deal := range read {
		dealIDs[i] = deal.Row.DealID
	}
	elsewhere, err := s.dealsElsewhere(ctx, walk.AsOf, dealIDs, page.dealsAbove)
	if err != nil {
		return tailBatch{}, err
	}
	// appendLane draws one row per deal, in order.
	rows := appendLane(nil, sourceAtRisk, &items, walk.AsOf, riskClassifier(materialBarOf(page.day, s.money), money))
	batch := tailBatch{more: more, rows: make([]tailRow, len(read))}
	for i, deal := range read {
		batch.rows[i] = tailRow{
			row: rows[i], at: deal.Row.ExpectedCloseDate, after: deal.After,
			elsewhere: elsewhere[deal.Row.DealID],
		}
	}
	return batch, nil
}

// dealsElsewhere are the deals the at-risk tail never serves as at risk. Step
// B leaves out a deal any waiting card names under this page's narrowing, or
// that has a near task under the task lane's (dealsWithNearTask). Step E leaves out a
// deal a ranked row above reports (dealsReported). The tail and the Done check
// both ask it.
func (s *Service) dealsElsewhere(
	ctx context.Context, asOf time.Time, deals []ids.UUID, reported map[ids.UUID]bool,
) (map[ids.UUID]bool, error) {
	elsewhere := maps.Clone(reported)
	if elsewhere == nil {
		elsewhere = map[ids.UUID]bool{}
	}
	if s.taskOwner == ids.Nil {
		maps.Copy(elsewhere, s.briefSnoozed)
	}
	if len(deals) == 0 {
		return elsewhere, nil
	}
	waiting, err := s.dealsWaiting(ctx, asOf, deals)
	if err != nil {
		return nil, err
	}
	maps.Copy(elsewhere, waiting)
	if s.backlog.tasks != nil {
		tasked, err := s.dealsWithNearTask(ctx, asOf, deals)
		if err != nil {
			return nil, err
		}
		maps.Copy(elsewhere, tasked)
	}
	return elsewhere, nil
}

// dealsWaiting is step B's one waiting decision, for the ranked rows and the
// tail alike: the deals a waiting card names under this page's narrowing.
func (s *Service) dealsWaiting(ctx context.Context, asOf time.Time, deals []ids.UUID) (map[ids.UUID]bool, error) {
	if s.backlog.waiting == nil || len(deals) == 0 {
		return map[ids.UUID]bool{}, nil
	}
	return s.backlog.waiting.DealsWaiting(ctx, asOf, s.waitingFor(ctx), deals)
}

// waitingPastScanLane names dealsWaitingPastTheScan's read on /metrics, apart
// from the waiting lane it follows.
const waitingPastScanLane = "waiting_past_scan"

// dealsWaitingPastTheScan are the day's at-risk deals whose waiting card lies
// past a cut waiting scan. A deal a scanned card names is left out, since
// step B already sees that card. A failed read answers none, and the deal
// shows at risk; degradable keeps that failure off the page's snapshot.
func (s *Service) dealsWaitingPastTheScan(ctx context.Context, day briefapi.Attention, read waitingRead) map[ids.UUID]bool {
	if !read.cut || day.AtRisk == nil {
		return nil
	}
	scanned := map[ids.UUID]bool{}
	for _, row := range read.rows {
		scanned[row.DealID] = true
	}
	var deals []ids.UUID
	for _, item := range *day.AtRisk {
		if item.Subject != nil && item.Subject.Type == subjectDeal && !scanned[ids.UUID(item.Subject.Id)] {
			deals = append(deals, ids.UUID(item.Subject.Id))
		}
	}
	var waiting map[ids.UUID]bool
	err := s.degradable(ctx, waitingPastScanLane, laneBudget, func(ctx context.Context) error {
		var err error
		waiting, err = s.dealsWaiting(ctx, day.AsOf, deals)
		return err
	})
	if err != nil {
		slog.Log(ctx, laneFailureLevel(ctx), "the at-risk rows could not read who is waiting past the scan", "error", err)
		return nil
	}
	return waiting
}

// dealsWithNearTask are the deals whose task, read past the lane's cap, would
// absorb the deal's at-risk row on the ranked page. Each task is drawn and
// judged by the ranked page's own rule (absorbsRisk).
func (s *Service) dealsWithNearTask(ctx context.Context, asOf time.Time, deals []ids.UUID) (map[ids.UUID]bool, error) {
	near := TaskWindow{AsOf: asOf, Until: nearTaskCutoff(asOf), Scope: s.taskScope, Zone: dayZoneOf(s.taskScope, s.backlog.zone), Owner: s.taskOwner, Team: s.rosterSeats()}
	tasks, err := s.backlog.tasks.TasksOnDeals(ctx, near, deals)
	if err != nil {
		return nil, err
	}
	zone := s.backlog.zone
	if zone == nil {
		zone = time.UTC
	}
	items := plannedItems(tasks, asOf, near.Until, zone)
	tasked := map[ids.UUID]bool{}
	for _, row := range appendLane(nil, sourceTask, &items, asOf, classifyTask) {
		if absorbsRisk(row, asOf) {
			tasked[ids.UUID(row.item.Subject.Id)] = true
		}
	}
	return tasked, nil
}

// riskInTail is, for a Done check, the asked deals this scope's tail would
// serve: at risk under its owners, and in no other row (dealsElsewhere). A failed read
// answers none, so the Done is refused rather than granted blind.
func (s *Service) riskInTail(
	ctx context.Context, asOf time.Time, bounded map[briefapi.WorklistItemSource]bool, ranking []ranked,
) []ranked {
	asked := s.marked.asked[sourceAtRisk]
	if len(asked) == 0 || s.backlog.risk == nil || !bounded[sourceAtRisk] {
		return nil
	}
	owners, err := s.recordOwners(ctx)
	if err != nil {
		return nil
	}
	held, err := s.backlog.risk.RiskAmong(ctx, asOf, owners, asked)
	if err != nil {
		slog.Log(ctx, laneFailureLevel(ctx), "a Done check could not read the at-risk tail", "error", err)
		return nil
	}
	elsewhere, err := s.dealsElsewhere(ctx, asOf, slices.Collect(maps.Keys(held)), dealsReported(ranking, s.aboveTheTail(ranking)))
	if err != nil {
		slog.Log(ctx, laneFailureLevel(ctx), "a Done check could not read who is waiting", "error", err)
		return nil
	}
	var rows []ranked
	for deal := range held {
		if !elsewhere[deal] {
			rows = append(rows, ranked{item: briefapi.WorklistItem{Source: sourceAtRisk, Id: deal.String()}})
		}
	}
	return rows
}

// dealsReported are the deals a ranked row above the tail reports in place of
// an at-risk row. Step E folds a brief row onto it; step B prefers a waiting
// card. A near task is asked of the store (dealsElsewhere), so a ranked task
// past the window does not hide its deal.
func dealsReported(ranking []ranked, above map[worklistsnap.Row]bool) map[ids.UUID]bool {
	reported := map[ids.UUID]bool{}
	for _, row := range ranking {
		source := row.item.Source
		if source != briefapi.WorklistItemSourceBriefItem && source != sourceWaiting {
			continue
		}
		if subject := row.item.Subject; subject != nil && subject.Type == subjectDeal && above[rowIdentity(row)] {
			reported[ids.UUID(subject.Id)] = true
		}
	}
	return reported
}

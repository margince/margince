// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	// standingRequestCap bounds the open requests read for each deal. A deal
	// with more shows the first and counts the rest as at least this many.
	standingRequestCap = 8
	// standingTaskCap bounds the open tasks read for each deal.
	standingTaskCap = 8
)

// standingExtrasOf reads what a standing needs beyond the move facts. It reads
// in batches over all the deals: open requests and tasks, readiness signals,
// and the reader's working hours.
func (s *Service) standingExtrasOf(ctx context.Context, tx pgx.Tx, user ids.UserID, current map[ids.UUID]facts) (map[ids.UUID]standingExtras, error) {
	dealIDs := make([]ids.UUID, 0, len(current))
	var now time.Time
	for id, f := range current {
		dealIDs, now = append(dealIDs, id), f.now
	}
	out := make(map[ids.UUID]standingExtras, len(current))
	if len(dealIDs) == 0 {
		return out, nil
	}
	hoursOf, away, err := ownersHours(ctx, tx, user, current)
	if err != nil {
		return nil, err
	}
	limit := standingRequestCap
	mail := string(commonapi.ActivityKindEmail)
	// Mail to an owner who no longer signs in is still owed on their deal. Only
	// the standing counts it; every other read leaves it to nobody.
	requests, err := activities.ListActivitiesByDealTx(ctx, tx, dealIDs, activities.ListActivitiesInput{
		FactsOnly: true, Kind: &mail, Limit: &limit, RequestCurrentAsOf: &now, ReadableOnly: true, InactiveDealOwners: away,
	})
	if err != nil {
		return nil, err
	}
	// One read of the deal owner's tasks, the request reminders included: a
	// reminder is system-minted and still carries the buyer's date. Soonest due
	// first, so a cut never hides the earliest.
	tasks, err := activities.OpenTasksByDealTx(ctx, tx, dealIDs, activities.ListOpenTasksInput{
		ExcludePastSuggestions: includesClosedDeal(current), AsOf: now, Limit: standingTaskCap, ExcludeSystemMinted: true,
		KeepSourceSystem: activities.EmailRequestTaskSource, AssignedToDealOwner: true, InactiveDealOwners: away,
	})
	if err != nil {
		return nil, err
	}
	readiness, contradicted, err := readinessOf(ctx, tx, dealIDs)
	if err != nil {
		return nil, err
	}
	sources, err := requestSourcesOf(ctx, tx, requests, tasks)
	if err != nil {
		return nil, err
	}
	for id, f := range current {
		x := standingExtras{tasks: tasks[id].Tasks, readiness: readiness[id], hours: hoursOf[ownerOf(f)], sources: sources}
		if at, ok := contradicted[id]; ok {
			x.contradictedAt = &at
		}
		x.cut = tasks[id].Truncated || requests[id].Truncated
		for _, row := range requests[id].Activities {
			if !withheld(row) {
				x.requests = append(x.requests, row)
			}
		}
		out[id] = x
	}
	return out, nil
}

// readinessOf reads each deal's readiness from the buyer's own mail and the
// instant newer evidence contradicted it. A reader without the signal grant
// sees neither.
func readinessOf(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID][]signals.Readiness, map[ids.UUID]time.Time, error) {
	readiness, err := signals.ReadinessByDealTx(ctx, tx, dealIDs)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		readiness, err = nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	readiness, err = buyersOwnMail(ctx, tx, readiness)
	if err != nil {
		return nil, nil, err
	}
	found, err := signals.ContradictionsByDealTx(ctx, tx, dealIDs)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		found, err = nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	contradicted, err := contradictedAtOf(ctx, tx, found)
	if err != nil {
		return nil, nil, err
	}
	return readiness, contradicted, nil
}

// requestSourcesOf reads the words and time of every request the deals hold.
// That is the mail a request was read from. It is also the source of each
// request reminder, which is the call when the buyer asked in a transcript.
func requestSourcesOf(ctx context.Context, tx pgx.Tx, requests map[ids.UUID]activities.DealActivityList, tasks map[ids.UUID]activities.DealOpenTasks) (map[ids.UUID]activities.RequestSource, error) {
	var wanted []ids.UUID
	for _, list := range requests {
		for _, row := range list.Activities {
			wanted = append(wanted, ids.UUID(row.Id))
		}
	}
	for _, list := range tasks {
		for _, task := range list.Tasks {
			if task.SourceSystem == activities.EmailRequestTaskSource && task.SourceActivityID != nil {
				wanted = append(wanted, *task.SourceActivityID)
			}
		}
	}
	return activities.RequestSourcesTx(ctx, tx, wanted)
}

// ownerOf is the seat a deal's standing answers for. Nil for an unowned deal.
func ownerOf(f facts) ids.UUID {
	if f.deal.OwnerId == nil {
		return ids.UUID{}
	}
	return ids.UUID(*f.deal.OwnerId)
}

// ownersHours reads the working hours of each deal owner once. An unowned deal
// uses the reader's. The same read lists the owners who no longer sign in.
func ownersHours(ctx context.Context, tx pgx.Tx, reader ids.UserID, current map[ids.UUID]facts) (map[ids.UUID]sellerHours, []ids.UUID, error) {
	out := map[ids.UUID]sellerHours{}
	var away []ids.UUID
	for _, f := range current {
		owner := ownerOf(f)
		if _, done := out[owner]; done {
			continue
		}
		who := reader
		if owner != (ids.UUID{}) {
			who = ids.From[ids.UserKind](owner)
		}
		hours, gone, err := sellerHoursOf(ctx, tx, who)
		if err != nil {
			return nil, nil, err
		}
		out[owner] = hours
		if gone && owner != (ids.UUID{}) {
			away = append(away, owner)
		}
	}
	return out, away, nil
}

// buyersOwnMail keeps the readiness rows whose cited activity holds the buyer's
// own words and sits on the same deal. That is inbound email or a call transcript.
// A seller's mail or a deal-room download shows no readiness of the buyer.
func buyersOwnMail(ctx context.Context, tx pgx.Tx, byDeal map[ids.UUID][]signals.Readiness) (map[ids.UUID][]signals.Readiness, error) {
	var dealIDs []ids.UUID
	var cited []activities.BuyerCite
	for deal, rows := range byDeal {
		dealIDs = append(dealIDs, deal)
		for _, row := range rows {
			cited = append(cited, activities.BuyerCite{ActivityID: row.ActivityID, Passage: row.Passage})
		}
	}
	said, err := activities.BuyerWordsOnDealsTx(ctx, tx, dealIDs, cited)
	if err != nil {
		return nil, err
	}
	out := map[ids.UUID][]signals.Readiness{}
	for deal, rows := range byDeal {
		for _, row := range rows {
			if at, ok := said[deal][row.ActivityID]; ok {
				row.At = at
				out[deal] = append(out[deal], row)
			}
		}
	}
	return out, nil
}

// contradictedAtOf gives, for each deal, when the buyer last said something
// that speaks against a buy. The time is the one of the cited message or
// spoken line, never the time a signal was found. A citation that is not the
// buyer's own words counts for nothing.
func contradictedAtOf(ctx context.Context, tx pgx.Tx, found map[ids.UUID][]signals.Contradiction) (map[ids.UUID]time.Time, error) {
	var dealIDs []ids.UUID
	var cited []activities.BuyerCite
	for deal, rows := range found {
		dealIDs = append(dealIDs, deal)
		for _, row := range rows {
			cited = append(cited, activities.BuyerCite{ActivityID: row.ActivityID, Passage: row.Passage})
		}
	}
	said, err := activities.BuyerWordsOnDealsTx(ctx, tx, dealIDs, cited)
	if err != nil {
		return nil, err
	}
	out := map[ids.UUID]time.Time{}
	for deal, rows := range found {
		for _, row := range rows {
			if at, ok := said[deal][row.ActivityID]; ok && at.After(out[deal]) {
				out[deal] = at
			}
		}
	}
	return out, nil
}

// sellerHoursOf reads the seller's own working hours, or the default ones,
// whatever the seller's status, and whether the seller no longer signs in. A
// stored standing is computed as the deal owner, who may be invited or gone.
func sellerHoursOf(ctx context.Context, tx pgx.Tx, user ids.UserID) (sellerHours, bool, error) {
	hours, away, err := identity.OwnerHoursAndAbsenceOf(ctx, tx, user)
	if err != nil {
		return sellerHours{}, false, err
	}
	loc, err := hours.Location()
	if err != nil {
		return sellerHours{}, false, err
	}
	return sellerHours{StartMinute: hours.StartMinute, EndMinute: hours.EndMinute, Days: hours.Days, Loc: loc}, away, nil
}

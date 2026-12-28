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
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func (s *Service) currentMoveFacts(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]facts, error) {
	now := s.now()
	out, err := s.moveDeals(ctx, tx, dealIDs, now)
	if err != nil {
		return nil, err
	}
	if s.seatsOf != nil && s.seatBatch == nil {
		return nil, errors.New("the deal seat batch reader is not configured")
	}
	if err := s.moveActivities(ctx, tx, dealIDs, out, now, nil); err != nil {
		return nil, err
	}
	var seats map[ids.UUID][]Seat
	if s.seatBatch != nil {
		seats, err = s.seatBatch(ctx, tx, dealIDs, now)
		if err != nil {
			return nil, err
		}
	}
	for id, f := range out {
		f.seats = seats[id]
		out[id] = f
	}
	return out, nil
}

func (s *Service) moveDeals(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, now time.Time) (map[ids.UUID]facts, error) {
	limit := 200
	in := deals.ListDealsInput{IDs: dealIDs, Limit: &limit, FactsOnly: true}
	out := map[ids.UUID]facts{}
	for {
		page, next, err := s.deals.ListDealsTx(ctx, tx, in, deals.CustomColumns{})
		if err != nil {
			return nil, err
		}
		for _, deal := range page {
			out[ids.UUID(deal.Id)] = facts{deal: deal, now: now}
		}
		if !next.HasMore {
			return out, configureFacts(ctx, tx, out)
		}
		in.Cursor = &next.NextCursor
	}
}

func (s *Service) moveActivities(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, out map[ids.UUID]facts, now time.Time, card *ids.UUID) error {
	limit := 1
	if card != nil {
		limit = timelineWindow
	}
	// A card shows the full request history, collapsing the same message
	// across mailboxes. A queue needs only the first admitted row per deal.
	read := func(in activities.ListActivitiesInput) (map[ids.UUID]activities.DealActivityList, error) {
		in.FactsOnly = true
		if card == nil {
			return activities.ListActivitiesByDealTx(ctx, tx, dealIDs, in)
		}
		entity := linkDeal
		in.EntityType, in.EntityID, in.CollapseSeatCopies = &entity, card, true
		rows, _, err := s.activities.ListActivitiesIn(ctx, tx, in)
		return map[ids.UUID]activities.DealActivityList{*card: {Activities: rows}}, err
	}
	one := 1
	mail := string(commonapi.ActivityKindEmail)
	current, err := read(activities.ListActivitiesInput{Kind: &mail, Limit: &limit, RequestCurrentAsOf: &now, ReadableOnly: true})
	if err != nil {
		return err
	}
	review, err := read(activities.ListActivitiesInput{Kind: &mail, Limit: &limit, RequestReviewAsOf: &now, ReadableOnly: true})
	if err != nil {
		return err
	}
	exchanges, err := read(activities.ListActivitiesInput{Limit: &one, InteractionsAsOf: &now})
	if err != nil {
		return err
	}
	open, err := activities.OpenTasksByDealTx(ctx, tx, dealIDs, activities.ListOpenTasksInput{
		ExcludePastSuggestions: includesClosedDeal(out), AsOf: now, Limit: limit, ExcludeSystemMinted: true, AssignedToDealOwner: true,
	})
	if err != nil {
		return err
	}
	meetings, err := activities.NextBookedMeetingsByDealTx(ctx, tx, dealIDs, now)
	if err != nil {
		return err
	}
	reviews, err := activities.OpenTasksByDealTx(ctx, tx, dealIDs, activities.ListOpenTasksInput{
		AsOf: now, Limit: reviewLookupLimit, OnlySourceSystems: provenance.EngineReminderSources(),
		AssignedToDealOwner: true,
	})
	if err != nil {
		return err
	}
	meeting := string(commonapi.ActivityKindMeeting)
	held, err := read(activities.ListActivitiesInput{Kind: &meeting, Limit: &one, InteractionsAsOf: &now})
	if err != nil {
		return err
	}
	for id, f := range out {
		f.currentRequests, f.requests = current[id].Activities, review[id].Activities
		f.openTasks, f.moreTasks = open[id].Tasks, open[id].Truncated
		f.lastExchange = latestInteraction(exchanges[id].Activities)
		if meeting, ok := meetings[id]; ok {
			f.nextMeeting = &meeting
		}
		f.reviews = reviewsOf(reviews[id].Tasks)
		f.lastHeld = latestInteraction(held[id].Activities)
		out[id] = f
	}
	return nil
}

func latestInteraction(rows []commonapi.Activity) *commonapi.Activity {
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

func configureFacts(ctx context.Context, tx pgx.Tx, current map[ids.UUID]facts) error {
	owners := make([]*ids.UUID, 0, len(current))
	for _, f := range current {
		owners = append(owners, dealOwner(f.deal))
	}
	zones, err := LoadDealZones(ctx, tx, owners...)
	if err != nil {
		return err
	}
	lang, say := string(identity.BaseLanguageForRecord(ctx, tx)), string(identity.ReaderLanguageForRecord(ctx, tx))
	for id, f := range current {
		f.lang, f.say, f.loc, f.contactChecked = lang, say, zones.For(dealOwner(f.deal)), true
		current[id] = f
	}
	return nil
}

func dealOwner(deal commonapi.Deal) *ids.UUID {
	if deal.OwnerId == nil {
		return nil
	}
	owner := ids.UUID(*deal.OwnerId)
	return &owner
}

// Open portfolios need no extra joins to check tasks against closed deals.
func includesClosedDeal(rows map[ids.UUID]facts) bool {
	for _, row := range rows {
		if row.deal.Status != commonapi.DealStatusOpen {
			return true
		}
	}
	return false
}

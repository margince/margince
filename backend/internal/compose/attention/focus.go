// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"slices"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const focusLimit = 6

// Focus selects from the assembled day before a queue page can hide a candidate.
// It is a projection of the same ranking, not a second scoring system.
func focusOf(rows, considered []ranked, asOf time.Time, reader ids.UUID) briefapi.WorklistFocus {
	ordered := slices.Clone(rows)
	for i := range ordered {
		if ordered[i].item.Source == sourceDecay && ordered[i].pinned {
			ordered[i].item.Level = semanticLevelOf(ordered[i])
			ordered[i].pinned = false
		}
	}
	ordered = markCrowding(ordered)
	sortByRank(ordered)
	eligible := make([]ranked, 0, len(ordered))
	for _, row := range ordered {
		if focusEligible(row, asOf) {
			eligible = append(eligible, row)
		}
	}
	total := len(eligible)
	byCategory := focusCountsOf(eligible)
	if len(eligible) > focusLimit {
		eligible = eligible[:focusLimit]
	}
	// Batch membership is not evidence that each member is urgent. Discount
	// only obligations individually named by a focus card.
	visible := make(map[RowRef]bool, len(eligible))
	for _, row := range eligible {
		visible[refOf(row)] = true
	}
	remaining := 0
	for _, row := range considered {
		if urgentWork(row) && !visible[refOf(row)] {
			remaining++
		}
	}
	return briefapi.WorklistFocus{
		Items:           renderInOrder(stampAsOf(eligible, asOf), reader),
		Total:           total,
		UrgentRemaining: remaining,
		ByCategory:      &byCategory,
	}
}

// A client shown six cards names the whole day from these counts, so each
// category keeps the place it first ranks at.
func focusCountsOf(eligible []ranked) []briefapi.WorklistFocusCount {
	counts := []briefapi.WorklistFocusCount{}
	at := map[briefapi.WorklistItemCategory]int{}
	for _, row := range eligible {
		i, seen := at[row.item.Category]
		if !seen {
			i = len(counts)
			at[row.item.Category] = i
			counts = append(counts, briefapi.WorklistFocusCount{
				Category: briefapi.WorklistFocusCountCategory(row.item.Category),
			})
		}
		counts[i].Total++
	}
	return counts
}

func focusEligible(row ranked, asOf time.Time) bool {
	// A stopped source or automation is reported on System health, where an
	// admin restores it; Home names how many there are instead.
	if destinationOf(row) == destinationSystemHealth {
		return false
	}
	// An agreed future date is not a request to act today. Legal preparation and
	// deal close windows already have their own semantic classifier horizons.
	switch row.item.Source {
	case sourceDecay:
		return hasReason(row.item, "pinned")
	case "notice":
		return urgentWork(row)
	case "task":
		if row.reminded {
			return true
		}
		if !row.deadlineAt.IsZero() && row.deadlineAt.After(asOf) {
			return row.item.DueGroup != nil && *row.item.DueGroup == "today"
		}
	case sourceMeeting:
		return row.item.Kind != nil && *row.item.Kind == meetingKindUnprepared &&
			!row.deadlineAt.IsZero() && row.deadlineAt.Sub(asOf) <= 24*time.Hour
	}
	return semanticLevelOf(row) < levelRoutine
}

// nameWorklistRows names the queue, Focus and the optional list as one batch,
// so each naming read runs once per page rather than once per list. A failed
// advice read keeps the rows and is named on the page.
func (s *Service) nameWorklistRows(
	ctx context.Context, page *briefapi.Worklist, findings map[ids.UUID]string,
) error {
	lists := []*[]briefapi.WorklistItem{&page.Queue}
	if page.Focus != nil {
		lists = append(lists, &page.Focus.Items)
	}
	if page.OptionalRelationships != nil {
		lists = append(lists, page.OptionalRelationships)
	}
	var rows []briefapi.WorklistItem
	for _, list := range lists {
		rows = append(rows, *list...)
	}
	adviceErr := s.readingDealMoves(ctx, rows)
	if adviceErr != nil {
		page.SourcesUnavailable = append(page.SourcesUnavailable, s.stampSources([]briefapi.WorklistSourceUnavailable{*adviceErr})...)
	}
	if err := s.nameRows(ctx, rows, findings); err != nil {
		return err
	}
	if employersErr := s.nameTheEmployers(ctx, rows); employersErr != nil {
		page.SourcesUnavailable = append(page.SourcesUnavailable, s.stampSources([]briefapi.WorklistSourceUnavailable{*employersErr})...)
	}
	for _, list := range lists {
		rows = rows[copy(*list, rows):]
	}
	return nil
}

// Both projections expose the same actions, standing, and ownership labels.
func (s *Service) nameRows(ctx context.Context, rows []briefapi.WorklistItem, findings map[ids.UUID]string) error {
	if err := s.nameTheStanding(ctx, rows, findings); err != nil {
		return err
	}
	if s.rowBatch != nil {
		return s.nameBatch(ctx, rows)
	}
	companiesOn(rows)
	if len(contactsOn(rows)) > 0 {
		if err := s.labelContacts(ctx, rows); err != nil {
			return err
		}
	}
	return s.nameTheOwners(ctx, rows)
}

// RowRequest groups the IDs a page needs after ranking.
type RowRequest struct {
	Contacts, Unnamed, Companies, Deals, Meetings, Rooms []ids.UUID
	Owners                                               bool
}

// RowFacts omits names and touch dates withheld from the reader.
type RowFacts struct {
	Contacts, Companies map[ids.UUID]TouchMoments
	DealCompanies       map[ids.UUID]CompanyName
	Labels, Owners      map[ids.UUID]string
	Organizers          map[ids.UUID]ids.UUID
	Rooms               map[ids.UUID]briefapi.WorklistMeetingRoom
}

// RowBatch resolves a page under one reader’s grants.
type RowBatch func(context.Context, RowRequest) (RowFacts, error)

// WithRowBatch binds the reader for the whole page.
func (s *Service) WithRowBatch(read RowBatch) *Service {
	s.rowBatch = read
	return s
}

func (s *Service) nameBatch(ctx context.Context, rows []briefapi.WorklistItem) error {
	request := RowRequest{Contacts: contactsOn(rows), Companies: companiesOn(rows), Deals: dealsOn(rows), Owners: anyOwnerNeedsAName(rows)}
	if len(request.Contacts) > 0 {
		request.Unnamed = unnamedContacts(rows)
	}
	for _, row := range rows {
		if row.Subject == nil {
			continue
		}
		if isMeetingRow(row) {
			request.Meetings = append(request.Meetings, ids.UUID(row.Subject.Id))
		}
		if row.Source == sourceMeeting {
			request.Rooms = append(request.Rooms, ids.UUID(row.Subject.Id))
		}
	}
	facts, err := s.rowBatch(ctx, request)
	if err != nil {
		return err
	}
	applyLabels(rows, facts.Labels)
	applyContactTouches(rows, facts.Contacts)
	applyCompanyTouches(rows, facts.Companies)
	applyDealCompanies(rows, facts.DealCompanies)
	applyOrganizers(rows, facts.Organizers)
	applyRooms(rows, facts.Rooms)
	applyOwners(rows, facts.Owners)
	return nil
}

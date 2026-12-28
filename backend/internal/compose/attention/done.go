// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// Done on any row: the reader's "nothing more to do here, take it off my list".
//
// A row built from an activity keeps its Done on the activity, and its lane
// leaves it out. Every other row is named in the reader's own Done set. This
// file decides when such a row comes back: once its subject moves after the press.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DoneStore keeps the reader's own Done set. OPTIONAL: unbound, no row is ever
// hidden as done and every Done is refused as not found.
type DoneStore interface {
	// DoneRows answers when this reader marked each of these rows done, and
	// every group row they marked.
	DoneRows(ctx context.Context, among []RowRef) (map[RowRef]time.Time, error)
	// AlreadyDone names which of these rows this reader has put down, wherever
	// the Done is kept. A row kept on its activity is in no DoneRows answer.
	AlreadyDone(ctx context.Context, rows []RowRef) (map[RowRef]bool, error)
	MarkDone(ctx context.Context, rows []RowRef) error
	ReopenDone(ctx context.Context, rows []RowRef) error
}

// doneState is the Done store, and on one request's copy what its reader
// marked and the zone a close date is judged in. probe, set on a copy, takes
// the rows a page could draw in place of the page.
type doneState struct {
	store DoneStore
	at    map[RowRef]time.Time
	zone  *time.Location
	probe func([]ranked)
	// asked are the rows a Done check looks for, by source. A tail may hold
	// them below the ranked rows.
	asked map[briefapi.WorklistItemSource][]ids.UUID
}

// dispositionsFor is what a row offers a reader who is putting it down.
func dispositionsFor(row ranked, reader ids.UUID) []briefapi.WorklistItemDispositions {
	if domainMaintenanceBatch(row) {
		return nil
	}
	if row.item.Source == sourceWaiting {
		return waitingDispositions(row, reader)
	}
	if offersDone(row.item.Source) {
		return []briefapi.WorklistItemDispositions{disposeHandled}
	}
	return nil
}

// MarkRowsDone takes rows off this reader's own Worklist. Each row must offer
// Done and be one the reader is shown now, or one they already put down. That
// is judged by assembling their day with every lane's own grant and row scope.
// Any other row is not found.
func (s *Service) MarkRowsDone(ctx context.Context, rows []RowRef) error {
	if actor, ok := principal.Actor(ctx); !ok || !actor.HumanOrItsAgent() {
		return apperrors.ErrPermissionDenied
	}
	if s.marked.store == nil {
		return apperrors.ErrNotFound
	}
	if err := validateDoneRows(rows); err != nil {
		return err
	}
	missing := make(map[RowRef]bool, len(rows))
	for _, row := range rows {
		missing[row] = true
	}
	if len(missing) > activities.MaxDoneRows {
		return httperr.Validation("rows", "out_of_range",
			fmt.Sprintf("a Done names 1 to %d rows", activities.MaxDoneRows))
	}
	if s.domainQuestions != nil {
		for row := range missing {
			if row.Source != string(sourceDomainQuestion) {
				continue
			}
			visible, err := s.domainQuestions.OwnsDomainQuestion(ctx, row.RowID)
			if err != nil {
				return err
			}
			if visible {
				delete(missing, row)
			}
		}
	}
	if len(missing) == 0 {
		return s.marked.store.MarkDone(ctx, rows)
	}
	for _, scope := range scopeOptionsFor(ctx) {
		if err := s.dropShown(ctx, scope, missing); err != nil {
			return err
		}
		if len(missing) == 0 {
			return s.marked.store.MarkDone(ctx, rows)
		}
	}
	return s.markUnlessDone(ctx, rows, missing)
}

func validateDoneRows(rows []RowRef) error {
	for i, row := range rows {
		at := fmt.Sprintf("rows[%d].", i)
		if err := activities.WorklistRowRef(row).Validate(at); err != nil {
			return err
		}
		if !offersDone(briefapi.WorklistItemSource(row.Source)) {
			return httperr.Validation(at+"source", "not_doneable", fmt.Sprintf("a %q row offers no Done", row.Source))
		}
	}
	return nil
}

// markUnlessDone answers a second Done on a row its lane now hides. The row is
// already off the reader's list, so it succeeds and is not written again.
func (s *Service) markUnlessDone(ctx context.Context, rows []RowRef, missing map[RowRef]bool) error {
	already, err := s.marked.store.AlreadyDone(ctx, slices.Collect(maps.Keys(missing)))
	if err != nil {
		return err
	}
	for row := range missing {
		if !already[row] {
			return apperrors.ErrNotFound
		}
	}
	fresh := slices.DeleteFunc(slices.Clone(rows), func(row RowRef) bool { return already[row] })
	if len(fresh) == 0 {
		return nil
	}
	return s.marked.store.MarkDone(ctx, fresh)
}

// ReopenRows puts rows back on this reader's own Worklist. It only removes the
// reader's own Done, so it needs no look at the day.
func (s *Service) ReopenRows(ctx context.Context, rows []RowRef) error {
	if s.marked.store == nil {
		return nil
	}
	return s.marked.store.ReopenDone(ctx, rows)
}

// dropShown removes from missing every row this reader's day draws under one
// scope, its group members included, with nothing hidden as done.
func (s *Service) dropShown(ctx context.Context, scope string, missing map[RowRef]bool) error {
	probe := *s
	probe.marked.asked = map[briefapi.WorklistItemSource][]ids.UUID{}
	for row := range missing {
		if id, err := ids.Parse(row.RowID); err == nil {
			source := briefapi.WorklistItemSource(row.Source)
			probe.marked.asked[source] = append(probe.marked.asked[source], id)
		}
	}
	probe.marked.probe = func(candidates []ranked) {
		for _, row := range candidates {
			if !domainMaintenanceBatch(row) {
				delete(missing, refOf(row))
			}
			for _, member := range row.members {
				delete(missing, RowRef{Source: member.Source, RowID: member.RowID})
			}
		}
	}
	// In a snapshot of its own, as Worklist reads. Without one no lane gets
	// its statement budget, and the slowest lane runs out the whole request.
	return s.inSnapshot(ctx, ReadWorklistDone, func(ctx context.Context) error {
		_, err := probe.worklistIn(ctx, scope, "", ids.UUID{}, worklistMaxPage, "")
		return err
	})
}

// readingDone returns a copy carrying what this reader marked done among the
// rows the day can draw, and the zone close dates are judged in. A refused
// read is no Done, as a refused pin read is no pins.
func (s *Service) readingDone(ctx context.Context, day briefapi.Attention) (*Service, error) {
	if s.marked.store == nil || s.marked.probe != nil {
		return s, nil
	}
	// The refused rows are reported by worklistFrom, which admits the same day.
	candidates, _ := admitBySource(ctx, classifyDay(day, day.AsOf, s.money))
	among := make([]RowRef, 0, len(candidates))
	for _, row := range candidates {
		among = append(among, refOf(row))
	}
	at, err := s.marked.store.DoneRows(ctx, among)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	_, zone, err := s.endOfDay(ctx, day.AsOf)
	if err != nil {
		return nil, err
	}
	reading := *s
	reading.marked.at, reading.marked.zone = at, zone
	return &reading, nil
}

// dropDone leaves out every row this reader marked done that has not come
// back. Run once over the lanes' rows and once over the groups the fold mints,
// because a group's id did not exist before the fold.
func dropDone(rows []ranked, done doneState, asOf time.Time) []ranked {
	if len(done.at) == 0 {
		return rows
	}
	kept := rows[:0:0]
	for _, row := range rows {
		at, marked := done.at[refOf(row)]
		if marked && row.item.Source != briefapi.WorklistItemSourceMeetingOutcome && !cameBack(row, at, asOf, done.zone) {
			continue
		}
		kept = append(kept, row)
	}
	return kept
}

// cameBack is whether the row reports something on its subject after the
// press. That is its own event, the subject moving, a newer group member, or a
// deadline passing. A deal's close date passes by the overdue rule itself.
//
// A meeting's start is no event on it. A meeting marked done stays off the
// list until the reader undoes it or the meeting leaves the lane.
func cameBack(row ranked, doneAt, asOf time.Time, zone *time.Location) bool {
	if row.item.Source == briefapi.WorklistItemSourceMeeting {
		return false
	}
	after := func(moment *time.Time) bool {
		return moment != nil && moment.After(doneAt) && !moment.After(asOf)
	}
	if row.item.Source == briefapi.WorklistItemSourceDomainQuestion {
		return after(&row.subjectMovedAt)
	}
	if after(row.item.OccurredAt) || after(&row.subjectMovedAt) || after(&row.newestMember) {
		return true
	}
	due := row.item.DueAt
	if due == nil {
		return false
	}
	if row.item.Source == briefapi.WorklistItemSourceDealAtRisk {
		return !deals.CloseIsOverdue(*due, doneAt, zone) && deals.CloseIsOverdue(*due, asOf, zone)
	}
	return after(due)
}

// A bounded maintenance group cannot dismiss unseen members; review defers each question.
func domainMaintenanceBatch(row ranked) bool {
	return row.item.Batch != nil && row.item.Batch.Key == domainQuestionsBatchKey
}

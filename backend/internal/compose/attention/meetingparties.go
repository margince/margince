// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// Who a meeting row's meeting was with and who hosted it. A meeting's title is
// whatever the calendar said ("Weekly sync"), so without these a reader opens
// the row to learn which customer and whose calendar it is.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ContactEmployers answers where each of a set of contacts works today, under
// the caller's own grants. A contact whose employer the caller may not see is
// absent from the answer; a caller who may not read contacts or companies at
// all is refused with apperrors.ErrPermissionDenied.
type ContactEmployers interface {
	CurrentEmployers(ctx context.Context, contactIDs []ids.UUID) (map[ids.UUID]crmcontracts.ContactEmployer, error)
}

// MeetingOrganizers answers which colleague organized each of a set of
// meetings, under the caller's own grants. A meeting with no organizing
// colleague is absent from the answer.
type MeetingOrganizers interface {
	MeetingOrganizers(ctx context.Context, meetingIDs []ids.UUID) (map[ids.UUID]ids.UUID, error)
}

// nameTheOrganizers makes a meeting row's host the colleague who organized
// the meeting, where one did. The calendar a meeting came off can be an
// invited colleague's, which synced first. The row's owner is the stored host.
// On a synced meeting that is the organizer once their calendar holds it too.
func (s *Service) nameTheOrganizers(ctx context.Context, rows []crmcontracts.WorklistItem) error {
	if s.organizers == nil {
		return nil
	}
	var meetings []ids.UUID
	for _, row := range rows {
		if isMeetingRow(row) && row.Subject != nil {
			meetings = append(meetings, ids.UUID(row.Subject.Id))
		}
	}
	if len(meetings) == 0 {
		return nil
	}
	organizers, err := s.organizers.MeetingOrganizers(ctx, meetings)
	if err != nil {
		return fmt.Errorf("attention: naming who organized the meetings: %w", err)
	}
	applyOrganizers(rows, organizers)
	return nil
}

func applyOrganizers(rows []crmcontracts.WorklistItem, organizers map[ids.UUID]ids.UUID) {
	for i := range rows {
		if !isMeetingRow(rows[i]) || rows[i].Subject == nil {
			continue
		}
		if organizer, known := organizers[ids.UUID(rows[i].Subject.Id)]; known {
			rows[i].Host = &crmcontracts.WorklistOwner{
				Kind: crmcontracts.WorklistOwnerKindWorklistOwnerUser, Id: idPtr(organizer),
			}
		}
	}
}

// MeetingRooms answers who is in each of a set of meetings, under the caller's
// own grants. A meeting the caller may not read is absent from the answer.
type MeetingRooms interface {
	WorklistMeetingRooms(ctx context.Context, meetingIDs []ids.UUID) (map[ids.UUID]crmcontracts.WorklistMeetingRoom, error)
}

// nameTheRooms puts who is in the room on every row about a meeting still
// ahead. The row then says who it is with, not only what the calendar called it.
func (s *Service) nameTheRooms(ctx context.Context, rows []crmcontracts.WorklistItem) error {
	if s.rooms == nil {
		return nil
	}
	var meetings []ids.UUID
	for _, row := range rows {
		if row.Source == sourceMeeting && row.Subject != nil {
			meetings = append(meetings, ids.UUID(row.Subject.Id))
		}
	}
	if len(meetings) == 0 {
		return nil
	}
	rooms, err := s.rooms.WorklistMeetingRooms(ctx, meetings)
	if err != nil {
		return fmt.Errorf("attention: naming who is in the meetings: %w", err)
	}
	applyRooms(rows, rooms)
	return nil
}

func applyRooms(rows []crmcontracts.WorklistItem, rooms map[ids.UUID]crmcontracts.WorklistMeetingRoom) {
	for i := range rows {
		if rows[i].Source != sourceMeeting || rows[i].Subject == nil {
			continue
		}
		if room, known := rooms[ids.UUID(rows[i].Subject.Id)]; known {
			rows[i].Room = &room
		}
	}
}

// hostOnTheWire is the seat a meeting row's meeting came off, with its name
// still to resolve; nil where no calendar claims the meeting. It reads the same
// host id the row's owner is drawn from.
func hostOnTheWire(item crmcontracts.AttentionItem) *crmcontracts.WorklistOwner {
	host := hostOf(item)
	if host.IsZero() {
		return nil
	}
	return &crmcontracts.WorklistOwner{Kind: crmcontracts.WorklistOwnerKindWorklistOwnerUser, Id: idPtr(host)}
}

// isMeetingRow reports whether a row is about a meeting, before or after it.
func isMeetingRow(row crmcontracts.WorklistItem) bool {
	return row.Source == sourceMeeting || row.Source == sourceMeetingOutcome
}

// nameTheEmployers puts the contact's employer on every row that names a
// contact, and on each recipient of a follow-up. One read serves the page, so
// each card can name the account. The employer only decorates a row, so a
// failed read leaves the rows unchanged and says so instead of failing the page.
func (s *Service) nameTheEmployers(
	ctx context.Context, rows []crmcontracts.WorklistItem,
) *crmcontracts.WorklistSourceUnavailable {
	if s.employers == nil {
		return nil
	}
	var wanted []ids.UUID
	seen := map[ids.UUID]bool{}
	for _, row := range rows {
		for _, contact := range namedContacts(row) {
			if !seen[ids.UUID(contact.Id)] {
				seen[ids.UUID(contact.Id)] = true
				wanted = append(wanted, ids.UUID(contact.Id))
			}
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	var employers map[ids.UUID]crmcontracts.ContactEmployer
	err := s.degradable(ctx, sourceContactEmployers, laneBudget, func(ctx context.Context) error {
		var err error
		employers, err = s.employers.CurrentEmployers(ctx, wanted)
		return err
	})
	// A refusal is withheld: the row still names its contact, and no account.
	if err != nil {
		rowless := false
		note := &crmcontracts.WorklistSourceUnavailable{
			Source: sourceContactEmployers, Reason: crmcontracts.WorklistSourceUnavailableReasonWithheld, ContributesRows: &rowless,
		}
		if !errors.Is(err, apperrors.ErrPermissionDenied) {
			note.Reason = crmcontracts.WorklistSourceUnavailableReasonFailed
			slog.Log(ctx, laneFailureLevel(ctx), "the contacts' employers could not be read", "error", err)
		}
		return note
	}
	for i := range rows {
		for _, contact := range namedContacts(rows[i]) {
			if employer, known := employers[ids.UUID(contact.Id)]; known {
				contact.Employer = &employer
			}
		}
	}
	return nil
}

// namedContacts lists the contacts a row names: its own, then a follow-up's
// recipients. Each is the row's own value, so setting a field sets it on the row.
func namedContacts(row crmcontracts.WorklistItem) []*crmcontracts.WorklistContactFacts {
	var named []*crmcontracts.WorklistContactFacts
	if row.Contact != nil {
		named = append(named, row.Contact)
	}
	if row.Recipients != nil {
		for i := range *row.Recipients {
			named = append(named, &(*row.Recipients)[i])
		}
	}
	return named
}

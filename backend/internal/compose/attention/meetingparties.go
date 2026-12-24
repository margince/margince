// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// Who a meeting row's meeting was with and who hosted it. A meeting's title is
// whatever the calendar said ("Weekly sync"), so without these a reader opens
// the row to learn which customer and whose calendar it is.

import (
	"context"
	"errors"
	"log/slog"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ContactEmployers answers where each of a set of contacts works today, under
// the caller's own grants. A contact whose employer the caller may not see is
// absent from the answer; a caller who may not read contacts or companies at
// all is refused with apperrors.ErrPermissionDenied.
type ContactEmployers interface {
	CurrentEmployers(ctx context.Context, contactIDs []ids.UUID) (map[ids.UUID]commonapi.ContactEmployer, error)
}

// The calendar that synced first can belong to an invited colleague.
func applyOrganizers(rows []briefapi.WorklistItem, organizers map[ids.UUID]ids.UUID) {
	for i := range rows {
		if !isMeetingRow(rows[i]) || rows[i].Subject == nil {
			continue
		}
		if organizer, known := organizers[ids.UUID(rows[i].Subject.Id)]; known {
			rows[i].Host = &briefapi.WorklistOwner{
				Kind: briefapi.WorklistOwnerKindWorklistOwnerUser, Id: idPtr(organizer),
			}
		}
	}
}

func applyRooms(rows []briefapi.WorklistItem, rooms map[ids.UUID]briefapi.WorklistMeetingRoom) {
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
func hostOnTheWire(item briefapi.AttentionItem) *briefapi.WorklistOwner {
	host := hostOf(item)
	if host.IsZero() {
		return nil
	}
	return &briefapi.WorklistOwner{Kind: briefapi.WorklistOwnerKindWorklistOwnerUser, Id: idPtr(host)}
}

// isMeetingRow reports whether a row is about a meeting, before or after it.
func isMeetingRow(row briefapi.WorklistItem) bool {
	return row.Source == sourceMeeting || row.Source == sourceMeetingOutcome
}

// nameTheEmployers puts the contact's employer on every row that names a
// contact, and on each recipient of a follow-up. One read serves the page, so
// each card can name the account. The employer only decorates a row, so a
// failed read leaves the rows unchanged and says so instead of failing the page.
func (s *Service) nameTheEmployers(
	ctx context.Context, rows []briefapi.WorklistItem,
) *briefapi.WorklistSourceUnavailable {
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
	var employers map[ids.UUID]commonapi.ContactEmployer
	err := s.degradable(ctx, sourceContactEmployers, laneBudget, func(ctx context.Context) error {
		var err error
		employers, err = s.employers.CurrentEmployers(ctx, wanted)
		return err
	})
	// A refusal is withheld: the row still names its contact, and no account.
	if err != nil {
		rowless := false
		note := &briefapi.WorklistSourceUnavailable{
			Source: sourceContactEmployers, Reason: briefapi.WorklistSourceUnavailableReasonWithheld, ContributesRows: &rowless,
		}
		if !errors.Is(err, apperrors.ErrPermissionDenied) {
			note.Reason = briefapi.WorklistSourceUnavailableReasonFailed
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
func namedContacts(row briefapi.WorklistItem) []*briefapi.WorklistContactFacts {
	var named []*briefapi.WorklistContactFacts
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

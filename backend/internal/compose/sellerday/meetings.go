// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// A later invitation can put old mail in context. Its agenda and attendees
// need not belong to this deal, so disclose only the date as context.
func contactCalendar(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, touches map[ids.UUID]activities.DealActivityList) (map[ids.UUID]crmcontracts.Activity, bool, error) {
	if len(touches) == 0 {
		return nil, false, nil
	}
	from := storekit.StartOfDay(now, now.Location()).In(now.Location()).AddDate(0, 0, -14)
	rows, page, err := activities.ListActivitiesTx(ctx, tx, activities.ListActivitiesInput{
		Kind: new(string(crmcontracts.ActivityKindMeeting)), OnMeetingOf: new(ids.From[ids.UserKind](reader)),
		OccurredAfter: &from, OccurredBefore: &now, WithOutsideParty: true, AsOf: &now,
		DayDates: &activities.DayDates{From: occurredday.AnchorIn(from, now.Location()), Before: occurredday.AnchorIn(now, now.Location())},
		Limit:    new(100), ReadableOnly: true, LinkedFactsOnly: true,
	})
	if err != nil {
		return nil, false, err
	}
	return contactMeetings(rows, now.Location()), page.HasMore, nil
}

func contactMeetings(rows []crmcontracts.Activity, zone *time.Location) map[ids.UUID]crmcontracts.Activity {
	byContact := make(map[ids.UUID]crmcontracts.Activity)
	for _, row := range rows {
		if row.MeetingStatus != nil && *row.MeetingStatus != crmcontracts.ActivityMeetingStatusBooked && *row.MeetingStatus != crmcontracts.ActivityMeetingStatusHeld {
			continue
		}
		if row.Links == nil || len(*row.Links) != 1 || row.ContentState != nil && *row.ContentState == crmcontracts.ActivityContentStateWithheld {
			continue
		}
		link := (*row.Links)[0]
		if link.EntityType != crmcontracts.ActivityLinkEntityTypeContact {
			continue
		}
		id := ids.UUID(link.EntityId)
		prev, found := byContact[id]
		if !found || laterEntry(row, prev, zone) {
			byContact[id] = row
		}
	}
	return byContact
}

func momentOf(a crmcontracts.Activity) occurredday.Moment {
	return occurredday.Moment{At: a.OccurredAt, DateOnly: occurredday.IsDay(a.OccurredPrecision)}
}

func laterEntry(row, prev crmcontracts.Activity, zone *time.Location) bool {
	next, prior := momentOf(row), momentOf(prev)
	if !next.DateOnly && !prior.DateOnly {
		return next.At.After(prior.At)
	}
	// On the same date only the timed meeting can establish order with a message.
	days := occurredday.DaysBetween(prior, next, zone)
	return days > 0 || days == 0 && prior.DateOnly && !next.DateOnly
}

func addLaterMeeting(in *homereview.Input, f *homereview.Fact, touches []crmcontracts.Activity, meetings map[ids.UUID]crmcontracts.Activity, zone *time.Location) {
	for _, a := range touches {
		if a.Kind != crmcontracts.ActivityKindEmail || activities.WriterSide(a) != string(crmcontracts.ActivityDirectionInbound) {
			continue
		}
		mail := a.EmailSummary
		if mail == nil || mail.DisplayStatus == crmcontracts.EmailAccessStatusWithheld || mail.CounterpartyContactId == nil {
			return
		}
		contact := ids.UUID(*mail.CounterpartyContactId)
		m, ok := meetings[contact]
		if !ok {
			return
		}
		entry := momentOf(m)
		message := momentOf(a)
		// A date alone cannot put two events on the same day in order.
		if entry.DateOnly || message.DateOnly {
			if occurredday.DaysBetween(message, entry, zone) <= 0 {
				return
			}
		} else if !entry.At.After(message.At) {
			return
		}
		when := occurredday.When(entry)
		f.Summary += fmt.Sprintf("\nLater calendar entry with sender of %s on %s. Context only, attendance and deal link unconfirmed.", a.Id, when)
		depend(in, f.ID, "activity", ids.UUID(m.Id))
		depend(in, f.ID, "contact", contact)
		in.Subjects.Contacts = append(in.Subjects.Contacts, contact)
		in.Subjects.Activities = append(in.Subjects.Activities, ids.UUID(m.Id))
		return
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// A later invitation can put old mail in context. Its agenda and attendees
// need not belong to this deal, so disclose only the date and missing outcome.
func pendingMeetings(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, touches map[ids.UUID]activities.DealActivityList) (map[ids.UUID]crmcontracts.Activity, bool, error) {
	if len(touches) == 0 {
		return nil, false, nil
	}
	from := attention.OutcomeWindowStart(now, now.Location())
	rows, page, err := activities.ListActivitiesTx(ctx, tx, activities.ListActivitiesInput{
		Kind: new(string(crmcontracts.ActivityKindMeeting)), OnMeetingOf: new(ids.From[ids.UserKind](reader)),
		OccurredAfter: &from, OccurredBefore: &now, AwaitingOutcomeAsOf: &now, AsOf: &now,
		DayDates: &activities.DayDates{From: occurredday.AnchorIn(from, now.Location()), Before: occurredday.AnchorIn(now, now.Location())},
		Limit:    new(100), ReadableOnly: true, LinkedFactsOnly: true,
	})
	if err != nil {
		return nil, false, err
	}
	return contactMeetings(rows), page.HasMore, nil
}

func contactMeetings(rows []crmcontracts.Activity) map[ids.UUID]crmcontracts.Activity {
	byContact := make(map[ids.UUID]crmcontracts.Activity)
	for _, row := range rows {
		if row.Links == nil || len(*row.Links) != 1 || row.ContentState != nil && *row.ContentState == crmcontracts.ActivityContentStateWithheld {
			continue
		}
		link := (*row.Links)[0]
		if link.EntityType != crmcontracts.ActivityLinkEntityTypeContact {
			continue
		}
		id := ids.UUID(link.EntityId)
		if row.OccurredAt.After(byContact[id].OccurredAt) {
			byContact[id] = row
		}
	}
	return byContact
}

func addLaterMeeting(in *homereview.Input, f *homereview.Fact, touches []crmcontracts.Activity, meetings map[ids.UUID]crmcontracts.Activity) {
	for _, a := range touches {
		if a.Kind != crmcontracts.ActivityKindEmail || a.Direction == nil || *a.Direction != crmcontracts.ActivityDirectionInbound {
			continue
		}
		mail := a.EmailSummary
		if mail == nil || mail.DisplayStatus == crmcontracts.EmailAccessStatusWithheld || mail.CounterpartyContactId == nil {
			return
		}
		contact := ids.UUID(*mail.CounterpartyContactId)
		m, ok := meetings[contact]
		if !ok || !m.OccurredAt.After(a.OccurredAt) {
			return
		}
		when := occurredday.When(occurredday.Moment{At: m.OccurredAt, DateOnly: occurredday.IsDay(m.OccurredPrecision)})
		f.Summary += fmt.Sprintf("\nLater calendar entry with sender of %s on %s (meeting %s). Outcome unknown, deal link unconfirmed.", a.Id, when, m.Id)
		in.Subjects.Contacts = append(in.Subjects.Contacts, contact)
		in.Subjects.Activities = append(in.Subjects.Activities, ids.UUID(m.Id))
		return
	}
}

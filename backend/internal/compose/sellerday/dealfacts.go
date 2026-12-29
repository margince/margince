// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// Dismissal ties a seller’s decision to the evidence it covered.
type Dismissal struct {
	Reason string
	Source ids.UUID
}

func (s Scheduler) includeDeals(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, openTasks map[string]bool, in *homereview.Input, record *time.Location) error {
	base, err := identity.BaseCurrencyShownTx(ctx, tx)
	if err != nil {
		return err
	}
	portfolio, err := s.Deals.HomeDealsTx(ctx, tx, reader, base)
	if err != nil || len(portfolio) == 0 {
		return err
	}
	zones, err := dealstatus.HomeDealZones(ctx, tx, portfolio)
	if err != nil {
		return err
	}
	keys := make([]ids.UUID, 0, len(portfolio))
	var owners []ids.UserID
	for _, d := range portfolio {
		keys = append(keys, d.ID)
		if d.OwnerID != nil && *d.OwnerID != reader {
			owners = append(owners, ids.From[ids.UserKind](*d.OwnerID))
		}
	}
	seats, err := deals.StakeholderSeats(ctx, tx, keys)
	if err != nil {
		return err
	}
	for _, deal := range keys {
		for _, seat := range seats[deal] {
			depend(in, "deal:"+deal.String(), "contact", seat.ContactID)
			in.Subjects.Contacts = append(in.Subjects.Contacts, seat.ContactID)
		}
	}
	signed, err := activities.SignedDealFilesTx(ctx, tx, keys)
	if err != nil {
		return err
	}
	notRight := map[ids.UUID]Dismissal{}
	if s.NotRight != nil {
		if notRight, err = s.NotRight(ctx, tx, reader, now, keys); err != nil {
			return err
		}
	}
	// The delivery facts say which of our mail never left.
	limit := historyDepth
	touches, err := activities.ListActivitiesByDealTx(ctx, tx, keys, activities.ListActivitiesInput{
		Limit: &limit, AsOf: &now, ConversationAsOf: &now, WrittenByHuman: true, FactsOnly: true,
	})
	if err != nil {
		return err
	}
	meetings, moreMeetings, err := contactCalendar(ctx, tx, reader, now.In(record), touches)
	if err != nil {
		return err
	}
	in.Partial = in.Partial || moreMeetings
	filings, names, err := reviewFilings(ctx, tx, in, keys, touches, owners, reader, now)
	if err != nil {
		return err
	}
	for _, d := range portfolio {
		in.Subjects.Deals = append(in.Subjects.Deals, d.ID)
		if d.CompanyID != nil {
			depend(in, "deal:"+d.ID.String(), "company", *d.CompanyID)
			in.Subjects.Companies = append(in.Subjects.Companies, *d.CompanyID)
		}
		fact := reviewDeal(d, reader, now, touches[d.ID].Activities, filings, openTasks, record, zones.For(d.OwnerID))
		nameDealOwner(&fact, d, names)
		before := fact.Summary
		if len(signed[d.ID]) > 0 {
			fact.Summary += " Signed documents: " + strings.Join(signed[d.ID], ", ") + ". Do not chase signatures for these files."
		}
		addLaterMeeting(in, &fact, touches[d.ID].Activities, meetings, record)
		if before == fact.Summary && notRight[d.ID].Reason == "" && quietDeal(d, reader, now, touches[d.ID].Activities, filings) {
			if in.QuietDeals == nil {
				in.QuietDeals = map[string]string{}
			}
			in.QuietDeals[fact.ID] = d.OwnerID.String()
		}
		applyDealDismissal(in, &fact, notRight[d.ID])
		in.Facts = append(in.Facts, fact)
	}
	return nil
}

// notRightWords are the "Not right" reasons as the reviewer reads them.
var notRightWords = map[string]string{
	dealstatus.ReasonWrongContact: "it named the wrong contact",
	dealstatus.ReasonAlreadyDone:  "it was already done",
	dealstatus.ReasonTooEarly:     "it was too early",
	dealstatus.ReasonNotRequest:   "the mail was not a request",
}

// DismissedNote is how a deal fact carries the reader's "Not right" answer to
// the next review. An empty reason is no answer and writes nothing.
func DismissedNote(reason string) string {
	if reason == "" {
		return ""
	}
	words, ok := notRightWords[reason]
	if !ok {
		words = reason
	}
	return "; reader dismissed the previous suggestion: " + words
}

type filing struct {
	answered bool
	count    int
	assignee string
}

func dealFilings(in *homereview.Input, deals []ids.UUID, touches map[ids.UUID]activities.DealActivityList, names map[ids.UUID]string) map[ids.UUID]filing {
	filings := make(map[ids.UUID]filing)
	for _, key := range deals {
		for _, a := range touches[key].Activities {
			id := ids.UUID(a.Id)
			entry := filings[id]
			entry.count++
			if a.AssigneeId != nil && (a.IsDone == nil || !*a.IsDone) {
				entry.assignee = colleagueName(names, ids.UUID(*a.AssigneeId))
			}
			filings[id] = entry
			if entry.count == 1 {
				in.Subjects.Activities = append(in.Subjects.Activities, id)
			}
		}
	}
	return filings
}

func colleagueName(names map[ids.UUID]string, id ids.UUID) string {
	name := names[id]
	if strings.Contains(name, "@") {
		return ""
	}
	return name
}

func nameDealOwner(f *homereview.Fact, d deals.HomeDeal, names map[ids.UUID]string) {
	if d.OwnerID == nil || f.Owner == "me" {
		return
	}
	if name := colleagueName(names, *d.OwnerID); name != "" {
		f.Owner = "colleague " + name
	}
}

func reviewDeal(d deals.HomeDeal, reader ids.UUID, now time.Time, touches []commonapi.Activity, filings map[ids.UUID]filing, openTasks map[string]bool, record, ownerZone *time.Location) homereview.Fact {
	f := homereview.Fact{ID: "deal:" + d.ID.String(), Kind: dealKind, Record: d.ID.String(), Owner: reviewOwner(d.OwnerID, reader), ReaderRole: string(d.ReaderRole(reader))}
	if d.PauseEndsAt != nil {
		f.WaitingUntil = d.PauseEndsAt.In(now.Location()).Format(time.DateOnly)
	}
	history := exchangeOf(touches)
	f.Summary = dealSummary(d, now, ownerZone) + lastExchange(history, now.Location())
	for _, a := range history {
		e := touchEntry(&f, a, roleIn(openTasks, a, touchText), now.Location())
		e.Open = justHeld(a, now)
		e.Archived = backgroundTouch(a, now)
		if a.Kind == commonapi.ActivityKindTask {
			e.Head += taskStatus(a, reader, now, record, filings[ids.UUID(a.Id)].assignee)
		}
		if filings[ids.UUID(a.Id)].answered {
			e.Head += " [already replied]"
		}
		if writtenByOtherOwner(a, d.OwnerID, reader) {
			e.Head += " [author is deal owner]"
		}
		if filings[ids.UUID(a.Id)].count > 1 {
			e.Head += " [multiple deals]"
		}
		f.Entries = append(f.Entries, e)
	}
	return f
}

// writtenByOtherOwner says the deal's owner, who is not the reader, wrote a.
func writtenByOtherOwner(a commonapi.Activity, owner *ids.UUID, reader ids.UUID) bool {
	if owner == nil || *owner == reader || a.Voice == nil || a.Voice.Author == nil || a.Voice.Author.UserId == nil {
		return false
	}
	return ids.UUID(*a.Voice.Author.UserId) == *owner
}

// dealSummary states the deal's name, stage, forecast, amount and scope.
func dealSummary(d deals.HomeDeal, now time.Time, ownerZone *time.Location) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%.100s %.100s; stage %.80s", d.Name, optional.OrEmpty(d.CompanyName), d.StageLabel)
	if d.StageEnteredAt != nil {
		fmt.Fprintf(&b, " since %s", d.StageEnteredAt.In(now.Location()).Format(time.DateOnly))
	}
	if d.ForecastClose != nil {
		fmt.Fprintf(&b, "; forecast close %s", d.ForecastClose.Format(time.DateOnly))
		if d.PastForecast(now, ownerZone) {
			b.WriteString(" [past forecast]")
		}
	}
	if d.AmountMinor != nil && d.Currency != nil {
		fmt.Fprintf(&b, "; %s %s", values.MajorUnits(*d.AmountMinor, *d.Currency), *d.Currency)
	}
	if scope := values.CollapseSpace(optional.OrEmpty(d.Scope)); scope != "" {
		fmt.Fprintf(&b, "; scope %.600s", scope)
	}
	return b.String()
}

func taskStatus(a commonapi.Activity, reader ids.UUID, now time.Time, record *time.Location, name string) string {
	assigned := "unassigned"
	if a.AssigneeId != nil {
		assigned = "another seller"
		if ids.UUID(*a.AssigneeId) == reader {
			assigned = "reader"
		} else if name != "" {
			assigned = "colleague " + name
		}
	}
	status := fmt.Sprintf(" [assigned to %s, done=%t", assigned, a.IsDone != nil && *a.IsDone)
	if a.DueAt != nil {
		status += ", due " + taskDue(a.DueAt, a.DueHasTime != nil && *a.DueHasTime, a.DueIntent, record, now.Location())
	}
	return status + "]"
}

// Inspect the full admitted history before the model's view is shortened.
func quietDeal(d deals.HomeDeal, reader ids.UUID, now time.Time, touches []commonapi.Activity, filings map[ids.UUID]filing) bool {
	if d.ReaderRole(reader) != commonapi.HomeDealRowReaderRoleAccountOwner || d.OwnerID == nil || d.PauseEndsAt != nil || len(touches) == 0 {
		return false
	}
	cutoff := time.Date(now.Year(), now.Month(), now.Day()-recapDays, 0, 0, 0, 0, now.Location())
	for _, a := range touches {
		if a.OccurredAt.IsZero() || !a.OccurredAt.Before(cutoff) || a.Kind == commonapi.ActivityKindTask ||
			(filings[ids.UUID(a.Id)].count != 1 && (a.Kind != commonapi.ActivityKindEmail || a.EmailSummary == nil)) || a.ContentState != nil && *a.ContentState == commonapi.ActivityContentStateWithheld {
			return false
		}
		if !quietSource(a) {
			return false
		}
	}
	return true
}

// A request or a promise can still be open after a long silence.
func backgroundTouch(a commonapi.Activity, now time.Time) bool {
	if a.OccurredAt.IsZero() || !a.OccurredAt.Before(now.AddDate(0, 0, -30)) {
		return false
	}
	switch a.Kind {
	case commonapi.ActivityKindNote, commonapi.ActivityKindMeeting, commonapi.ActivityKindCall:
		return true
	case commonapi.ActivityKindEmail:
		return a.EmailSummary != nil && quietMail(a.EmailSummary)
	}
	return false
}

func quietMail(mail *commonapi.EmailSummary) bool {
	return mail.DisplayStatus != commonapi.EmailAccessStatusWithheld && mail.Move == commonapi.EmailSummaryMoveNone
}

func quietSource(a commonapi.Activity) bool {
	if a.Voice != nil && a.Voice.Author != nil && a.Voice.Author.IsReader {
		return false
	}
	return a.EmailSummary == nil || quietMail(a.EmailSummary)
}

func reviewFilings(ctx context.Context, tx pgx.Tx, in *homereview.Input, keys []ids.UUID, touches map[ids.UUID]activities.DealActivityList, owners []ids.UserID, reader ids.UUID, now time.Time) (map[ids.UUID]filing, map[ids.UUID]string, error) {
	var incoming []ids.UUID
	for _, history := range touches {
		for _, a := range history.Activities {
			if (a.Kind == commonapi.ActivityKindEmail || a.Kind == commonapi.ActivityKindMessage) && entryLabel(a) == entryReceived {
				incoming = append(incoming, ids.UUID(a.Id))
			}
			if a.Kind == commonapi.ActivityKindTask && a.AssigneeId != nil && ids.UUID(*a.AssigneeId) != reader && (a.IsDone == nil || !*a.IsDone) {
				owners = append(owners, ids.From[ids.UserKind](ids.UUID(*a.AssigneeId)))
			}
		}
	}
	names, err := identity.SeatNamesTx(ctx, tx, owners)
	if err != nil {
		return nil, nil, err
	}
	filings := dealFilings(in, keys, touches, names)
	replies, err := activities.HomeSourcesTx(ctx, tx, incoming, true)
	if err != nil {
		return nil, nil, err
	}
	for id, source := range replies {
		entry := filings[id]
		entry.answered = source.AnsweredBy(now)
		filings[id] = entry
	}
	return filings, names, nil
}

func applyDealDismissal(in *homereview.Input, fact *homereview.Fact, mark Dismissal) {
	if mark.Reason != "" {
		fact.Summary += DismissedNote(mark.Reason)
		if !mark.Source.IsZero() {
			fact.SourceActivity = mark.Source.String()
			in.Subjects.Activities = append(in.Subjects.Activities, mark.Source)
		}
	}
}

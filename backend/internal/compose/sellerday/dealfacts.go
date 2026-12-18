// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// includeDeals adds the deal facts. It answers, by record of the reader's mail,
// the "Not right" note of the deal it is filed on, so the mail's fact carries it.
func (s Scheduler) includeDeals(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, openTasks map[string]bool, in *homereview.Input, record *time.Location, mail []ids.UUID) (map[string]string, error) {
	base, err := identity.BaseCurrencyShownTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	portfolio, err := s.Deals.HomeDealsTx(ctx, tx, reader, base)
	if err != nil || len(portfolio) == 0 {
		return nil, err
	}
	zones, err := dealstatus.HomeDealZones(ctx, tx, portfolio)
	if err != nil {
		return nil, err
	}
	keys := make([]ids.UUID, 0, len(portfolio))
	for _, d := range portfolio {
		keys = append(keys, d.ID)
	}
	notRight, err := s.notRightOf(ctx, tx, reader, now, keys)
	if err != nil {
		return nil, err
	}
	// The delivery facts say which of our mail never left.
	limit := historyDepth
	touches, err := activities.ListActivitiesByDealTx(ctx, tx, keys, activities.ListActivitiesInput{
		Limit: &limit, AsOf: &now, ConversationAsOf: &now, WrittenByHuman: true, FactsOnly: true,
	})
	if err != nil {
		return nil, err
	}
	meetings, moreMeetings, err := contactCalendar(ctx, tx, reader, now.In(record), touches)
	if err != nil {
		return nil, err
	}
	in.Partial = in.Partial || moreMeetings
	names, err := identity.SeatNamesTx(ctx, tx, dealColleagues(portfolio, touches, reader))
	if err != nil {
		return nil, err
	}
	filings := dealFilings(in, keys, touches, names)
	team, err := teamMailOf(ctx, tx, touches)
	if err != nil {
		return nil, err
	}
	var noted []dealNote
	for _, d := range portfolio {
		in.Subjects.Deals = append(in.Subjects.Deals, d.ID)
		if d.CompanyID != nil {
			in.Subjects.Companies = append(in.Subjects.Companies, *d.CompanyID)
		}
		fact := reviewDeal(d, reader, now, touches[d.ID].Activities, filings, team, openTasks, record, zones.For(d.OwnerID))
		nameDealOwner(&fact, d, names)
		addLaterMeeting(in, &fact, touches[d.ID].Activities, meetings, record)
		note := DismissedNote(notRight[d.ID])
		fact.Summary += note
		in.Facts = append(in.Facts, fact)
		noted = append(noted, dealNote{d.ID, note})
	}
	return markFiledMail(ctx, tx, noted, mail, now)
}

// dealColleagues lists the seats the deal facts name besides the reader: each
// deal's owner and each open task's assignee.
func dealColleagues(portfolio []deals.HomeDeal, touches map[ids.UUID]activities.DealActivityList, reader ids.UUID) []ids.UserID {
	var seats []ids.UserID
	for _, d := range portfolio {
		if d.OwnerID != nil && *d.OwnerID != reader {
			seats = append(seats, ids.From[ids.UserKind](*d.OwnerID))
		}
	}
	for _, history := range touches {
		for _, a := range history.Activities {
			if a.Kind == crmcontracts.ActivityKindTask && a.AssigneeId != nil && ids.UUID(*a.AssigneeId) != reader && (a.IsDone == nil || !*a.IsDone) {
				seats = append(seats, ids.From[ids.UserKind](ids.UUID(*a.AssigneeId)))
			}
		}
	}
	return seats
}

// notRightOf reads the reader's "Not right" reasons by deal, when a reader of
// them is wired.
func (s Scheduler) notRightOf(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, keys []ids.UUID) (map[ids.UUID]string, error) {
	if s.NotRight == nil {
		return map[ids.UUID]string{}, nil
	}
	return s.NotRight(ctx, tx, reader, now, keys)
}

type dealNote struct {
	deal ids.UUID
	note string
}

// markFiledMail gives each of the reader's mail filed on a noted deal that
// deal's note, however far back in the deal's history it sits. A deal with no
// note writes nothing. The first noted deal in portfolio order wins.
func markFiledMail(ctx context.Context, tx pgx.Tx, noted []dealNote, mail []ids.UUID, now time.Time) (map[string]string, error) {
	marked := map[string]string{}
	noted = slices.DeleteFunc(noted, func(n dealNote) bool { return n.note == "" })
	if len(noted) == 0 || len(mail) == 0 {
		return marked, nil
	}
	deals := make([]ids.UUID, len(noted))
	for i, n := range noted {
		deals[i] = n.deal
	}
	email := string(crmcontracts.ActivityKindEmail)
	for batch := range slices.Chunk(mail, filedMailBatch) {
		wanted := make([]ids.ActivityID, len(batch))
		for i, id := range batch {
			wanted[i] = ids.From[ids.ActivityKind](id)
		}
		limit := len(batch)
		filed, err := activities.ListActivitiesByDealTx(ctx, tx, deals, activities.ListActivitiesInput{
			IDs: wanted, Kind: &email, Limit: &limit, AsOf: &now,
		})
		if err != nil {
			return nil, err
		}
		for _, n := range noted {
			for _, a := range filed[n.deal].Activities {
				if _, ok := marked[a.Id.String()]; !ok {
					marked[a.Id.String()] = n.note
				}
			}
		}
	}
	return marked, nil
}

// filedMailBatch keeps each read of filed mail within one page of the list.
const filedMailBatch = 200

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

// teamMailOf reads which of the deals' touches only members of the team took part in.
func teamMailOf(ctx context.Context, tx pgx.Tx, touches map[ids.UUID]activities.DealActivityList) (teamMail, error) {
	var page []crmcontracts.Activity
	for _, list := range touches {
		page = append(page, list.Activities...)
	}
	return activities.MembersOnlyMailTx(ctx, tx, page)
}

func nameDealOwner(f *homereview.Fact, d deals.HomeDeal, names map[ids.UUID]string) {
	if d.OwnerID == nil || f.Owner == "me" {
		return
	}
	if name := colleagueName(names, *d.OwnerID); name != "" {
		f.Owner = "colleague " + name
	}
}

func reviewDeal(d deals.HomeDeal, reader ids.UUID, now time.Time, touches []crmcontracts.Activity, filings map[ids.UUID]filing, team teamMail, openTasks map[string]bool, record, ownerZone *time.Location) homereview.Fact {
	f := homereview.Fact{ID: "deal:" + d.ID.String(), Kind: dealKind, Record: d.ID.String(), Owner: reviewOwner(d.OwnerID, reader), ReaderRole: string(d.ReaderRole(reader))}
	if d.PauseEndsAt != nil {
		f.WaitingUntil = d.PauseEndsAt.In(now.Location()).Format(time.DateOnly)
	}
	history := exchangeOf(touches, team)
	f.Summary = dealSummary(d, now, ownerZone) + lastExchange(history, team, now.Location())
	for _, a := range history {
		e := touchEntry(&f, a, roleIn(openTasks, a, touchText), team, now.Location())
		e.Open = justHeld(a, now)
		if a.Kind == crmcontracts.ActivityKindTask {
			e.Head += taskStatus(a, reader, now, record, filings[ids.UUID(a.Id)].assignee)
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
func writtenByOtherOwner(a crmcontracts.Activity, owner *ids.UUID, reader ids.UUID) bool {
	if owner == nil || *owner == reader || a.Voice == nil || a.Voice.Author == nil || a.Voice.Author.UserId == nil {
		return false
	}
	return ids.UUID(*a.Voice.Author.UserId) == *owner
}

// dealSummary states the deal's name, stage, forecast, amount and scope.
func dealSummary(d deals.HomeDeal, now time.Time, ownerZone *time.Location) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%.100s %.100s; stage %.80s", d.Name, derefString(d.CompanyName), d.StageLabel)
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
	if scope := values.CollapseSpace(derefString(d.Scope)); scope != "" {
		fmt.Fprintf(&b, "; scope %.600s", scope)
	}
	return b.String()
}

func taskStatus(a crmcontracts.Activity, reader ids.UUID, now time.Time, record *time.Location, name string) string {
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

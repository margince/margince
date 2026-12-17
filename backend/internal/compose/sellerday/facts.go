// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package sellerday prepares and publishes a private review for each reader.
package sellerday

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	dealKind = "deal"
	leadKind = "lead"
)

func (s Scheduler) reviewInput(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time) (homereview.Input, error) {
	in := homereview.Input{Reader: reader.String(), Day: now.Format(time.DateOnly), Language: string(identity.ReaderLanguageForRecord(ctx, tx))}
	record, err := dayrule.Zone(ctx, tx, occurredday.Combined, ids.Nil)
	if err != nil {
		return in, err
	}
	tasks, more, err := s.Activities.ListOpenTasksTx(ctx, tx, activities.ListOpenTasksInput{AsOf: now, AssigneeID: &reader, Limit: 200})
	if err != nil {
		return in, err
	}
	in.Subjects = &model.Subjects{}
	in.Partial = more
	for _, task := range tasks {
		in.Subjects.Activities = append(in.Subjects.Activities, task.ID)
		if task.SourceActivityID != nil {
			in.Subjects.Activities = append(in.Subjects.Activities, *task.SourceActivityID)
		}
		for _, link := range task.About {
			if err := in.IncludeSubject(link.EntityType, link.EntityID); err != nil {
				return in, err
			}
		}
		in.Facts = append(in.Facts, reviewTask(task, reader, now, record))
	}
	leads, err := contacts.HomeLeadsTx(ctx, tx, reader, now.UTC(), s.SDRTeam)
	if err != nil {
		return in, err
	}
	includeLeads(&in, leads, reader, now, record)
	if err := leadHistory(ctx, tx, &in, leads, now); err != nil {
		return in, err
	}
	err = s.includeDeals(ctx, tx, reader, now, &in, record)
	return in, err
}

func includeLeads(in *homereview.Input, leads []contacts.HomeLead, reader ids.UUID, now time.Time, record *time.Location) {
	taskLeads := in.Subjects.Leads
	for _, lead := range leads {
		state, visible := attention.ReviewLead(lead, now)
		if contacts.LeadNotice(crmcontracts.LeadAssessmentStatus(lead.AssessmentStatus)) || (!visible && !leadConversation(lead, now)) {
			if slices.Contains(taskLeads, lead.ID) {
				in.Subjects.Contacts = append(in.Subjects.Contacts, lead.ContactIDs...)
			}
			continue
		}
		in.Subjects.Leads = append(in.Subjects.Leads, lead.ID)
		in.Subjects.Contacts = append(in.Subjects.Contacts, lead.ContactIDs...)
		in.Facts = append(in.Facts, reviewLead(lead, reader, record, state))
	}
}

func (s Scheduler) includeDeals(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, in *homereview.Input, record *time.Location) error {
	base, err := identity.BaseCurrencyShownTx(ctx, tx)
	if err != nil {
		return err
	}
	portfolio, err := s.Deals.HomeDealsTx(ctx, tx, reader, base)
	if err != nil || len(portfolio) == 0 {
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
	names, err := identity.SeatNamesTx(ctx, tx, owners)
	if err != nil {
		return err
	}
	marks, _, err := dealstatus.MovePreferencesTx(ctx, tx, keys)
	if err != nil {
		return err
	}
	limit := 3
	touches, err := activities.ListActivitiesByDealTx(ctx, tx, keys, activities.ListActivitiesInput{
		Limit: &limit, AsOf: &now, ConversationAsOf: &now, WrittenByHuman: true, AuthorsOnly: true,
	})
	if err != nil {
		return err
	}
	meetings, moreMeetings, err := pendingMeetings(ctx, tx, reader, now.In(record), touches)
	if err != nil {
		return err
	}
	in.Partial = in.Partial || moreMeetings
	filings := dealFilings(in, keys, touches)
	for _, d := range portfolio {
		in.Subjects.Deals = append(in.Subjects.Deals, d.ID)
		if d.CompanyID != nil {
			in.Subjects.Companies = append(in.Subjects.Companies, *d.CompanyID)
		}
		fact := reviewDeal(d, reader, now, touches[d.ID].Activities, filings, record)
		nameDealOwner(&fact, d, names)
		addLaterMeeting(in, &fact, touches[d.ID].Activities, meetings, record)
		if mark, ok := marks[d.ID]; ok {
			fact.Summary += "; reader dismissed previous suggestion: " + mark.Reason
		}
		in.Facts = append(in.Facts, fact)
	}
	return nil
}

func dealFilings(in *homereview.Input, deals []ids.UUID, touches map[ids.UUID]activities.DealActivityList) map[ids.UUID]int {
	filings := make(map[ids.UUID]int)
	for _, key := range deals {
		for _, a := range touches[key].Activities {
			id := ids.UUID(a.Id)
			filings[id]++
			if filings[id] == 1 {
				in.Subjects.Activities = append(in.Subjects.Activities, id)
			}
		}
	}
	return filings
}

func nameDealOwner(f *homereview.Fact, d deals.HomeDeal, names map[ids.UUID]string) {
	if d.OwnerID == nil || f.Owner == "me" {
		return
	}
	if name := names[*d.OwnerID]; name != "" && !strings.Contains(name, "@") {
		f.Owner = "colleague " + name
	}
}

func reviewOwner(owner *ids.UUID, reader ids.UUID) string {
	if owner == nil {
		return "unassigned"
	}
	if *owner == reader {
		return "me"
	}
	return "colleague " + owner.String()
}

func reviewInstant(at *time.Time) string {
	if at == nil {
		return ""
	}
	return at.Format(time.RFC3339)
}

func taskDue(at *time.Time, timed bool, intent *crmcontracts.IntentTime, record *time.Location) string {
	if at != nil && !timed {
		return deadline.TaskDueOn(at, timed, storekit.WallClock(intent), record).In(record).Format(time.DateOnly)
	}
	return reviewInstant(at)
}

func reviewTask(t activities.OpenTask, reader ids.UUID, now time.Time, record *time.Location) homereview.Fact {
	f := homereview.Fact{
		ID: "activity:" + t.ID.String(), Kind: "task", Owner: reviewOwner(t.AssigneeID, reader),
		Summary: t.Subject, Due: taskDue(t.DueAt, t.DueHasTime, t.DueIntent, record), Obligation: true,
	}
	if t.SourceSystem != "" {
		f.Summary += "; source " + t.SourceSystem
	}
	if !t.CreatedAt.IsZero() {
		f.Summary += "; recorded " + t.CreatedAt.In(now.Location()).Format(time.DateOnly)
	}
	if t.SourceActivityID != nil {
		f.SourceActivity = t.SourceActivityID.String()
	}
	for _, about := range t.About {
		f.Summary += "; " + about.EntityType + " " + about.Name
		if about.EntityType == dealKind || about.EntityType == leadKind {
			f.Record = about.EntityID.String()
		}
	}
	return f
}

func reviewLead(l contacts.HomeLead, reader ids.UUID, record *time.Location, state crmcontracts.HomeLeadRowState) homereview.Fact {
	needsReview := l.OwesReply || state == crmcontracts.HomeLeadRowStateAnswered
	detail := string(state)
	if state == "" {
		detail = "no action due"
		if l.AssessmentStatus != "" {
			detail = l.AssessmentStatus
		}

	}
	f := homereview.Fact{
		ID: "lead:" + l.ID.String(), Kind: leadKind, Record: l.ID.String(), Owner: reviewOwner(l.OwnerID, reader),
		Due: reviewInstant(l.Deadline), Obligation: needsReview && l.Source != string(provenance.RecordSourceWebform) && l.OwnerID != nil && *l.OwnerID == reader,
		Summary: fmt.Sprintf("%s %s (%s) status %s; inbound %s; outbound %s; first reply pending %t; Home state %s",
			l.Name, derefString(l.Company), l.Source, l.Status, reviewInstant(l.LastInboundAt), reviewInstant(l.LastOutboundAt),
			l.OwesReply, detail),
	}
	if l.NextTaskSubject != nil || l.NextTaskDueAt != nil {
		f.Summary += "; linked task (assignee unverified) " + derefString(l.NextTaskSubject)
		if due := taskDue(l.NextTaskDueAt, l.NextTaskHasTime, l.NextTaskDueIntent, record); due != "" {
			f.Summary += " due " + due
			if state == crmcontracts.HomeLeadRowStateAttemptDue {
				f.Due = due
			}
		}
	}
	return f
}

func reviewDeal(d deals.HomeDeal, reader ids.UUID, now time.Time, touches []crmcontracts.Activity, filings map[ids.UUID]int, record *time.Location) homereview.Fact {
	f := homereview.Fact{ID: "deal:" + d.ID.String(), Kind: dealKind, Record: d.ID.String(), Owner: reviewOwner(d.OwnerID, reader), ReaderRole: string(d.ReaderRole(reader))}
	if d.PauseEndsAt != nil {
		f.WaitingUntil = d.PauseEndsAt.In(now.Location()).Format(time.DateOnly)
	}
	var b strings.Builder
	appendDealTerms(&b, d, now)
	for _, a := range touches {
		appendTouch(&b, &f, a, false)
		if a.Kind == crmcontracts.ActivityKindTask {
			appendTaskStatus(&b, a, reader, record)
		}
		if d.OwnerID != nil && a.Voice != nil && a.Voice.Author != nil && a.Voice.Author.UserId != nil && ids.UUID(*a.Voice.Author.UserId) == *d.OwnerID {
			b.WriteString(" [author is deal owner]")
		}
		if filings[ids.UUID(a.Id)] > 1 {
			b.WriteString(" [multiple deals]")
		}
	}
	f.Summary = b.String()
	return f
}

func appendDealTerms(b *strings.Builder, d deals.HomeDeal, now time.Time) {
	fmt.Fprintf(b, "%.100s %.100s; stage %.80s", d.Name, derefString(d.CompanyName), d.StageLabel)
	if d.StageEnteredAt != nil {
		fmt.Fprintf(b, " since %s", d.StageEnteredAt.In(now.Location()).Format(time.DateOnly))
	}
	if d.ForecastClose != nil {
		fmt.Fprintf(b, "; forecast close %s", d.ForecastClose.Format(time.DateOnly))
		if d.PastForecast(now) {
			b.WriteString(" [past forecast]")
		}
	}
	if d.AmountMinor != nil && d.Currency != nil {
		fmt.Fprintf(b, "; %s %s", values.MajorUnits(*d.AmountMinor, *d.Currency), *d.Currency)
	}
	if scope := values.CollapseSpace(derefString(d.Scope)); scope != "" {
		fmt.Fprintf(b, "; scope %.180s", scope)
	}
}

func appendTaskStatus(b *strings.Builder, a crmcontracts.Activity, reader ids.UUID, record *time.Location) {
	assigned := "unassigned"
	if a.AssigneeId != nil {
		assigned = "another seller"
		if ids.UUID(*a.AssigneeId) == reader {
			assigned = "reader"
		}
	}
	fmt.Fprintf(b, " [assigned to %s, done=%t", assigned, a.IsDone != nil && *a.IsDone)
	if a.DueAt != nil {
		fmt.Fprintf(b, ", due %s", taskDue(a.DueAt, a.DueHasTime != nil && *a.DueHasTime, a.DueIntent, record))
	}
	b.WriteByte(']')
}

func touchHeader(b *strings.Builder, a crmcontracts.Activity) {
	at := occurredday.When(occurredday.Moment{At: a.OccurredAt, DateOnly: occurredday.IsDay(a.OccurredPrecision)})
	fmt.Fprintf(b, "\n%s %s %s", at, a.Kind, a.Id.String())
	if a.MeetingStatus != nil {
		fmt.Fprintf(b, " status=%s", *a.MeetingStatus)
	}
	if a.CallOutcome != nil {
		fmt.Fprintf(b, " outcome=%s", *a.CallOutcome)
	}
	if side := activities.WriterSide(a); side != "" {
		fmt.Fprintf(b, " %s", side)
	}
	if a.Voice != nil && a.Voice.Author != nil {
		author := a.Voice.Author
		fmt.Fprintf(b, " by %s (%s, seller=%t)", derefString(author.DisplayName), author.Kind, author.IsReader)
	}
}

func appendTouch(b *strings.Builder, f *homereview.Fact, a crmcontracts.Activity, inbound bool) {
	touchHeader(b, a)
	detail := derefString(a.Body)
	if mail := a.EmailSummary; mail != nil {
		if mail.DisplayStatus == crmcontracts.EmailAccessStatusWithheld {
			b.WriteString(" withheld")
			return
		}
		if detail == "" && !inbound {
			detail = derefString(mail.Preview)
		}
		fmt.Fprintf(b, " counterparty %s", derefString(mail.Counterparty))
		if f.Thread == "" {
			f.Thread = derefString(a.ThreadKey)
		}
	}
	if inbound {
		detail = textlang.OwnWords(detail)
	}
	if inbound && strings.TrimSpace(detail) != "" {
		f.BuyerEvidence = append(f.BuyerEvidence, fmt.Sprintf("%.800s", detail))
		fmt.Fprintf(b, " %s [buyer_evidence %d]", derefString(a.Subject), len(f.BuyerEvidence))
		return
	}
	if f.Kind == dealKind {
		if a.Kind == crmcontracts.ActivityKindEmail {
			detail = textlang.MessageOpening(detail, 300)
		}
		fmt.Fprintf(b, " %.120s %.300s", derefString(a.Subject), values.CollapseSpace(detail))
		return
	}
	fmt.Fprintf(b, " %s %.400s", derefString(a.Subject), detail)
}

// A global counter can be raised by another seller. Reusing an assessment
// then requires the same admitted facts, authority and clock boundaries.
func bindReview(in *homereview.Input, stamp reviewStamp, local time.Time, prior []byte) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	crossed := 0
	for _, fact := range in.Facts {
		if due, err := time.Parse(time.RFC3339, fact.Due); err == nil && deadline.Arrived(&due, local) {
			crossed++
		}
	}
	in.Policy = runner.HomeReviewSpec().Goal
	digest := sha256.Sum256(fmt.Appendf(body, "/%s/%d/%s", stamp.passport, crossed, in.Policy))
	in.Revision = ids.UUID(digest[:16]).String()
	if len(prior) == 0 {
		return nil
	}
	var previous publication
	if err := json.Unmarshal(prior, &previous); err != nil {
		return err
	}
	if previous.Access == stamp.access {
		in.Prior = &previous.Result
	}
	return nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Personal correspondence can be filed on a contact alone. Worklist already
// resolves the direct recipient, ownership, snoozes and duplicate mailboxes.
func (s Scheduler) reviewMail(ctx context.Context, in *homereview.Input, reader ids.UUID, now time.Time) error {
	rows, summaries, cut, err := s.Mail(ctx, now, attention.WaitingFor{Owner: &reader})
	if err != nil {
		return err
	}
	in.Partial = in.Partial || cut
	reminders := make(map[string][]int)
	for i, fact := range in.Facts {
		if fact.SourceActivity != "" {
			reminders[fact.SourceActivity] = append(reminders[fact.SourceActivity], i)
		}
	}
	for _, row := range rows {
		if row.AddressedElsewhere || row.BccOnly || row.JudgeWithheld || row.OwnerID != reader {
			continue
		}
		f := homereview.Fact{
			ID: "mail:" + row.ActivityID.String(), Kind: row.Kind, Owner: "me", Recipient: "me",
			Thread: row.ThreadKey, Record: row.ActivityID.String(),
			Obligation: row.OwedVerdict == activities.OwedVerdictAsksUs,
			Summary: fmt.Sprintf("%s direct from %s: %s %.400s", row.OccurredAt.Format(time.RFC3339),
				row.Sender, row.Subject, derefString(summaries[row.ActivityID].Preview)),
		}
		includeMail(in, reminders, f)
		in.Subjects.Activities = append(in.Subjects.Activities, row.ActivityID)
		if !row.ContactID.IsZero() {
			in.Subjects.Contacts = append(in.Subjects.Contacts, row.ContactID)
		}
	}
	sent, cut, err := s.Sent(ctx, now)
	if err != nil {
		return err
	}
	in.Partial = in.Partial || cut
	// Sent follow-ups are optional. Keep room for incoming requests and tasks
	// even when the follow-up scan returns hundreds of messages.
	if len(sent) > attention.ReviewFollowUpLimit {
		in.Partial = true
		sent = sent[:attention.ReviewFollowUpLimit]
	}
	for _, row := range sent {
		mail := row.EmailSummary
		if mail == nil || mail.DisplayStatus == crmcontracts.EmailAccessStatusWithheld {
			continue
		}
		id := row.ActivityID.String()
		f := homereview.Fact{
			ID: "sent:" + id, Kind: "sent", Owner: "me", Record: id, Thread: row.ThreadKey,
			Summary: fmt.Sprintf("%s sent by me to %s; no reply visible: %.180s %.400s", row.SentAt.In(now.Location()).Format(time.DateOnly),
				derefString(mail.Counterparty), row.Subject, derefString(mail.Preview)),
		}
		includeMail(in, reminders, f)
		in.Subjects.Activities = append(in.Subjects.Activities, row.ActivityID)
		if mail.CounterpartyContactId != nil {
			in.Subjects.Contacts = append(in.Subjects.Contacts, ids.UUID(*mail.CounterpartyContactId))
		}
	}
	return nil
}

func includeMail(in *homereview.Input, reminders map[string][]int, f homereview.Fact) {
	if linked := reminders[f.Record]; len(linked) > 0 {
		for _, i := range linked {
			in.Facts[i].Summary += "; " + f.Summary
			if f.Thread != "" {
				in.Facts[i].Thread = f.Thread
			}
		}
	} else {
		in.Facts = append(in.Facts, f)
	}
}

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
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const dealKind = "deal"

// touchRunes bounds the text of one message in a fact. A date or a missing
// document often sits late in a note; the evidence limit drops calm facts
// before a full day stops fitting.
const touchRunes = 800
const leadKind = "lead"

// reviewInput reads the reader's work as facts. ownFact names the activities
// already given a fact of their own; it grows with each open task.
func (s Scheduler) reviewInput(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, ownFact map[string]bool) (homereview.Input, error) {
	in := homereview.Input{Reader: reader.String(), Day: now.Format(time.DateOnly), Language: string(identity.ReaderLanguageForRecord(ctx, tx))}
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
		in.Facts = append(in.Facts, reviewTask(task, reader, now))
		ownFact[task.ID.String()] = true
	}
	leads, err := contacts.HomeLeadsTx(ctx, tx, reader, now.UTC(), s.SDRTeam)
	if err != nil {
		return in, err
	}
	includeLeads(&in, leads, reader, now)
	if err := leadHistory(ctx, tx, &in, leads, now, ownFact); err != nil {
		return in, err
	}
	err = s.includeDeals(ctx, tx, reader, now, ownFact, &in)
	return in, err
}

func includeLeads(in *homereview.Input, leads []contacts.HomeLead, reader ids.UUID, now time.Time) {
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
		in.Facts = append(in.Facts, reviewLead(lead, reader, now, state))
	}
}

func (s Scheduler) includeDeals(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, ownFact map[string]bool, in *homereview.Input) error {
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
	notRight := map[ids.UUID]string{}
	if s.NotRight != nil {
		if notRight, err = s.NotRight(ctx, tx, reader, now, keys); err != nil {
			return err
		}
	}
	// Open tasks are facts of their own, so the three slots go to exchanges.
	limit := 3
	touches, err := activities.ListActivitiesByDealTx(ctx, tx, keys, activities.ListActivitiesInput{
		Kinds: relstrength.InteractionKinds(), Limit: &limit, AsOf: &now, ConversationAsOf: &now, WrittenByHuman: true, AuthorsOnly: true,
	})
	if err != nil {
		return err
	}
	for _, d := range portfolio {
		in.Subjects.Deals = append(in.Subjects.Deals, d.ID)
		if d.CompanyID != nil {
			in.Subjects.Companies = append(in.Subjects.Companies, *d.CompanyID)
		}
		for _, a := range touches[d.ID].Activities {
			in.Subjects.Activities = append(in.Subjects.Activities, ids.UUID(a.Id))
		}
		fact := reviewDeal(d, reader, now, touches[d.ID].Activities, ownFact)
		if d.OwnerID != nil {
			if name := names[*d.OwnerID]; name != "" && !strings.Contains(name, "@") {
				fact.Owner = "colleague " + name
			}
		}
		fact.Summary += DismissedNote(notRight[d.ID])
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

func reviewOwner(owner *ids.UUID, reader ids.UUID) string {
	if owner == nil {
		return "unassigned"
	}
	if *owner == reader {
		return "me"
	}
	return "colleague " + owner.String()
}

// reviewInstant states a time on the reader's clock, as the goal promises. A
// UTC time beside local dates was read as the local hour.
func reviewInstant(at *time.Time, loc *time.Location) string {
	if at == nil {
		return ""
	}
	return at.In(loc).Format(time.RFC3339)
}

func taskDue(at *time.Time, timed bool, now time.Time) string {
	if at != nil && !timed {
		return at.In(now.Location()).Format(time.DateOnly)
	}
	return reviewInstant(at, now.Location())
}

func reviewTask(t activities.OpenTask, reader ids.UUID, now time.Time) homereview.Fact {
	f := homereview.Fact{
		ID: "activity:" + t.ID.String(), Kind: "task", Owner: reviewOwner(t.AssigneeID, reader),
		Summary: t.Subject, Due: taskDue(t.DueAt, t.DueHasTime, now), Obligation: true,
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

func reviewLead(l contacts.HomeLead, reader ids.UUID, now time.Time, state crmcontracts.HomeLeadRowState) homereview.Fact {
	needsReview := l.OwesReply || state == crmcontracts.HomeLeadRowStateAnswered
	detail := string(state)
	if state == "" {
		detail = "no action due"
		if l.AssessmentStatus != "" {
			detail = l.AssessmentStatus
		}

	}
	loc := now.Location()
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s (%s) status %s", l.Name, derefString(l.Company), l.Source, l.Status)
	if l.LastInboundAt == nil && l.LastOutboundAt == nil {
		b.WriteString("; no messages yet")
	}
	if l.LastInboundAt != nil {
		fmt.Fprintf(&b, "; inbound %s", reviewInstant(l.LastInboundAt, loc))
	}
	if l.LastOutboundAt != nil {
		fmt.Fprintf(&b, "; outbound %s", reviewInstant(l.LastOutboundAt, loc))
	}
	fmt.Fprintf(&b, "; first reply pending %t; Home state %s", l.OwesReply, detail)
	f := homereview.Fact{
		ID: "lead:" + l.ID.String(), Kind: leadKind, Record: l.ID.String(), Owner: reviewOwner(l.OwnerID, reader),
		Due: reviewInstant(l.Deadline, loc), Obligation: needsReview && l.Source != string(provenance.RecordSourceWebform) && l.OwnerID != nil && *l.OwnerID == reader,
		Summary: b.String(),
	}
	if l.NextTaskSubject != nil || l.NextTaskDueAt != nil {
		f.Summary += "; linked task (assignee unverified) " + derefString(l.NextTaskSubject)
		if due := taskDue(l.NextTaskDueAt, l.NextTaskHasTime, now); due != "" {
			f.Summary += " due " + due
			if state == crmcontracts.HomeLeadRowStateAttemptDue {
				f.Due = due
			}
		}
	}
	return f
}

func reviewDeal(d deals.HomeDeal, reader ids.UUID, now time.Time, touches []crmcontracts.Activity, ownFact map[string]bool) homereview.Fact {
	f := homereview.Fact{ID: "deal:" + d.ID.String(), Kind: dealKind, Record: d.ID.String(), Owner: reviewOwner(d.OwnerID, reader)}
	if d.PauseEndsAt != nil {
		f.WaitingUntil = d.PauseEndsAt.In(now.Location()).Format(time.DateOnly)
	}
	var b strings.Builder
	if f.Owner == "me" {
		b.WriteString("Your deal: ")
	}
	fmt.Fprintf(&b, "%s %s (%s)", d.Name, derefString(d.CompanyName), d.StageLabel)
	if d.AmountMinor != nil && d.Currency != nil {
		fmt.Fprintf(&b, " %s %s", values.MajorUnits(*d.AmountMinor, *d.Currency), *d.Currency)
	}
	for _, a := range touches {
		appendTouch(&b, &f, a, false, ownFact[a.Id.String()], now.Location())
	}
	f.Summary = b.String()
	return f
}

// appendTouch reads a mail through its preview, which drops the quoted earlier
// mail and the signature that the stored body keeps. A buyer's inbound words are
// read from the body instead: a flattened preview cannot tell their quote from
// ours. An activity with a fact of its own keeps only its line here.
func appendTouch(b *strings.Builder, f *homereview.Fact, a crmcontracts.Activity, inbound, ownFact bool, loc *time.Location) {
	fmt.Fprintf(b, "\n%s %s %s", a.OccurredAt.In(loc).Format(time.RFC3339), a.Kind, a.Id.String())
	if side := activities.WriterSide(a); side != "" {
		fmt.Fprintf(b, " %s", side)
	}
	if author := a.Voice; author != nil && author.Author != nil {
		if author.Author.IsReader {
			b.WriteString(" by you")
		} else {
			fmt.Fprintf(b, " by %s (%s)", derefString(author.Author.DisplayName), author.Author.Kind)
		}
	}
	detail := derefString(a.Body)
	if mail := a.EmailSummary; mail != nil {
		if mail.DisplayStatus == crmcontracts.EmailAccessStatusWithheld {
			b.WriteString(" withheld")
			return
		}
		if preview := derefString(mail.Preview); preview != "" && !inbound {
			detail = preview
		}
		fmt.Fprintf(b, " counterparty %s", derefString(mail.Counterparty))
		if f.Thread == "" {
			f.Thread = derefString(a.ThreadKey)
		}
	}
	if ownFact {
		fmt.Fprintf(b, " %s (listed as its own fact)", derefString(a.Subject))
		return
	}
	if inbound {
		detail = textlang.OwnWords(detail)
	}
	if inbound && strings.TrimSpace(detail) != "" {
		f.BuyerEvidence = append(f.BuyerEvidence, dealstatus.Clip(detail, touchRunes))
		fmt.Fprintf(b, " %s [buyer_evidence %d]", derefString(a.Subject), len(f.BuyerEvidence))
		return
	}
	fmt.Fprintf(b, " %s %s", derefString(a.Subject), dealstatus.Clip(detail, touchRunes))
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

// personalMail is the reader's direct and sent mail as facts. It is read before
// the deals, so a deal fact can leave out a mail that already has its own fact.
type personalMail struct {
	facts      []homereview.Fact
	activities []ids.UUID
	contacts   []ids.UUID
	partial    bool
}

// records names each mail that has a fact of its own.
func (m personalMail) records() map[string]bool {
	out := make(map[string]bool, len(m.facts))
	for _, f := range m.facts {
		out[f.Record] = true
	}
	return out
}

// include adds the mail after tasks, leads and deals. A mail a task was made
// from joins that task's fact instead of standing beside it.
func (m personalMail) include(in *homereview.Input) {
	in.Partial = in.Partial || m.partial
	reminders := make(map[string][]int)
	for i, fact := range in.Facts {
		if fact.SourceActivity != "" {
			reminders[fact.SourceActivity] = append(reminders[fact.SourceActivity], i)
		}
	}
	for _, f := range m.facts {
		includeMail(in, reminders, f)
	}
	in.Subjects.Activities = append(in.Subjects.Activities, m.activities...)
	in.Subjects.Contacts = append(in.Subjects.Contacts, m.contacts...)
}

// Personal correspondence can be filed on a contact alone. Worklist already
// resolves the direct recipient, ownership, snoozes and duplicate mailboxes.
func (s Scheduler) reviewMail(ctx context.Context, reader ids.UUID, now time.Time) (personalMail, error) {
	var m personalMail
	rows, summaries, cut, err := s.Mail(ctx, now, attention.WaitingFor{Owner: &reader})
	if err != nil {
		return m, err
	}
	m.partial = cut
	for _, row := range rows {
		if row.AddressedElsewhere || row.BccOnly || row.JudgeWithheld || row.OwnerID != reader {
			continue
		}
		m.facts = append(m.facts, homereview.Fact{
			ID: "mail:" + row.ActivityID.String(), Kind: row.Kind, Owner: "me", Recipient: "me",
			Thread: row.ThreadKey, Record: row.ActivityID.String(),
			Obligation: row.OwedVerdict == activities.OwedVerdictAsksUs,
			Summary: fmt.Sprintf("%s direct from %s: %s %s", row.OccurredAt.In(now.Location()).Format(time.RFC3339),
				row.Sender, row.Subject, dealstatus.Clip(derefString(summaries[row.ActivityID].Preview), touchRunes)),
		})
		m.activities = append(m.activities, row.ActivityID)
		if !row.ContactID.IsZero() {
			m.contacts = append(m.contacts, row.ContactID)
		}
	}
	sent, cut, err := s.Sent(ctx, now)
	if err != nil {
		return m, err
	}
	m.partial = m.partial || cut
	// Sent follow-ups are optional. Keep room for incoming requests and tasks
	// even when the follow-up scan returns hundreds of messages.
	const maxFollowUps = 12
	if len(sent) > maxFollowUps {
		m.partial = true
		sent = sent[:maxFollowUps]
	}
	for _, row := range sent {
		mail := row.EmailSummary
		if mail == nil || mail.DisplayStatus == crmcontracts.EmailAccessStatusWithheld {
			continue
		}
		id := row.ActivityID.String()
		m.facts = append(m.facts, homereview.Fact{
			ID: "sent:" + id, Kind: "sent", Owner: "me", Record: id, Thread: row.ThreadKey,
			Summary: fmt.Sprintf("%s sent by me to %s; no reply visible: %.180s %s", row.SentAt.In(now.Location()).Format(time.DateOnly),
				derefString(mail.Counterparty), row.Subject, dealstatus.Clip(derefString(mail.Preview), touchRunes)),
		})
		m.activities = append(m.activities, row.ActivityID)
		if mail.CounterpartyContactId != nil {
			m.contacts = append(m.contacts, ids.UUID(*mail.CounterpartyContactId))
		}
	}
	return m, nil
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

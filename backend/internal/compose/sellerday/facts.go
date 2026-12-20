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
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	dealKind = "deal"
	leadKind = "lead"
)

const (
	// touchRunes bounds the text of one entry. The review shortens it as the
	// day needs, so a light day reads a long recap to its action list.
	touchRunes = 3000
	// buyerRunes bounds a lead's own words, which no day shortens.
	buyerRunes = 800
	// memberNameLimit bounds the roster the review checks its advice against. A longer
	// roster is not checked, so the check never runs on a partial list.
	memberNameLimit = 500
)

// reviewInput reads the reader's tasks, leads and deals as facts.
func (s Scheduler) reviewInput(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, mail personalMail) (homereview.Input, error) {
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
	if in.Members, in.MembersPartial, err = identity.MemberNamesTx(ctx, tx, reader, memberNameLimit); err != nil {
		return in, err
	}
	in.TaskTitles = make(map[string]string, len(tasks))
	openTasks := make(map[string]bool, len(tasks))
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
		fact := reviewTask(task, reader, now, record)
		mail.linkDelivery(&fact, task, now.Location())
		in.TaskTitles[fact.ID] = task.Subject
		in.Facts = append(in.Facts, fact)
		openTasks[task.ID.String()] = true
	}
	leads, err := contacts.HomeLeadsTx(ctx, tx, reader, now.UTC(), s.SDRTeam)
	if err != nil {
		return in, err
	}
	includeLeads(&in, leads, reader, now, record)
	if err := leadHistory(ctx, tx, &in, leads, now, openTasks); err != nil {
		return in, err
	}
	err = s.includeDeals(ctx, tx, reader, now, openTasks, &in, record)
	return in, err
}

func includeLeads(in *homereview.Input, leads []contacts.HomeLead, reader ids.UUID, now time.Time, record *time.Location) {
	taskLeads := in.Subjects.Leads
	for _, lead := range urgentFirst(leads) {
		state, visible := attention.ReviewLead(lead, now)
		if contacts.LeadNotice(crmcontracts.LeadAssessmentStatus(lead.AssessmentStatus)) || (!visible && !leadConversation(lead, now)) {
			if slices.Contains(taskLeads, lead.ID) {
				in.Subjects.Contacts = append(in.Subjects.Contacts, lead.ContactIDs...)
			}
			continue
		}
		in.Subjects.Leads = append(in.Subjects.Leads, lead.ID)
		if lead.NextTaskID != nil {
			in.Subjects.Activities = append(in.Subjects.Activities, *lead.NextTaskID)
		}
		in.Subjects.Contacts = append(in.Subjects.Contacts, lead.ContactIDs...)
		in.Facts = append(in.Facts, reviewLead(lead, reader, now, record, state))
	}
}

// urgentFirst puts the leads that wait for our first reply first, the most
// overdue of them first, then the newest exchange. A review leaves out the
// leads past its room, so an owed enquiry must not queue behind quiet leads.
func urgentFirst(leads []contacts.HomeLead) []contacts.HomeLead {
	latest := func(l contacts.HomeLead) time.Time {
		var at time.Time
		for _, t := range []*time.Time{l.LastInboundAt, l.LastOutboundAt} {
			if t != nil && t.After(at) {
				at = *t
			}
		}
		return at
	}
	out := slices.Clone(leads)
	slices.SortStableFunc(out, func(a, b contacts.HomeLead) int {
		switch {
		case a.OwesReply != b.OwesReply && a.OwesReply:
			return -1
		case a.OwesReply != b.OwesReply:
			return 1
		case a.OwesReply && a.Deadline != nil && b.Deadline != nil && !a.Deadline.Equal(*b.Deadline):
			return a.Deadline.Compare(*b.Deadline)
		case a.OwesReply && (a.Deadline == nil) != (b.Deadline == nil):
			if a.Deadline != nil {
				return -1
			}
			return 1
		}
		return latest(b).Compare(latest(a))
	})
	return out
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

// taskDue names a dated task's day in the record zone that stored it, and a
// timed one on the reader's clock.
func taskDue(at *time.Time, timed bool, intent *crmcontracts.IntentTime, record, clock *time.Location) string {
	if at != nil && !timed {
		return deadline.TaskDueOn(at, timed, storekit.WallClock(intent), record).In(record).Format(time.DateOnly)
	}
	return reviewInstant(at, clock)
}

func reviewTask(t activities.OpenTask, reader ids.UUID, now time.Time, record *time.Location) homereview.Fact {
	f := homereview.Fact{
		WorkVersion: activities.ReviewVersion(t.FollowUpMove), ID: "activity:" + t.ID.String(), Kind: "task", Owner: reviewOwner(t.AssigneeID, reader),
		Summary: t.Subject, Due: taskDue(t.DueAt, t.DueHasTime, t.DueIntent, record, now.Location()), Obligation: true,
	}
	if t.DueAt != nil && !t.DueHasTime {
		f.Summary += "; due at end of day"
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

func reviewLead(l contacts.HomeLead, reader ids.UUID, now time.Time, record *time.Location, state crmcontracts.HomeLeadRowState) homereview.Fact {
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
		if due := taskDue(l.NextTaskDueAt, l.NextTaskHasTime, l.NextTaskDueIntent, record, now.Location()); due != "" {
			f.Summary += " due " + due
			if state == crmcontracts.HomeLeadRowStateAttemptDue {
				f.Due = due
			}
		}
	}
	return f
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
	digest := sha256.Sum256(fmt.Appendf(body, "/%s/%d/%s/%s", stamp.passport, crossed, in.Policy, in.RosterDigest()))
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

// personalMail is the reader's direct and sent mail as facts.
type personalMail struct {
	sent       map[ids.UUID][]attention.AwaitedReply
	facts      []homereview.Fact
	activities []ids.UUID
	contacts   []ids.UUID
	partial    bool
}

// include adds the mail after tasks, leads and deals. A mail a task was made
// from joins that task's fact instead of standing beside it.
func (m personalMail) include(in *homereview.Input) {
	in.Partial = in.Partial || m.partial
	reminders := make(map[string][]int)
	held := make(map[string]bool)
	for i, fact := range in.Facts {
		if fact.SourceActivity != "" && fact.Kind == dealKind {
			held[fact.SourceActivity] = true
		} else if fact.SourceActivity != "" {
			reminders[fact.SourceActivity] = append(reminders[fact.SourceActivity], i)
		}
	}
	for source := range held {
		for _, i := range reminders[source] {
			in.Facts[i].Summary += "; reader dismissed the suggested follow-up on this source; keep separate promises"
		}
	}
	for _, f := range m.facts {
		if f.Kind == "sent" && held[f.Record] {
			continue
		}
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
		mail := summaries[row.ActivityID]
		sender := row.Sender
		if name := derefString(mail.Counterparty); name != "" && name != sender {
			sender = name + " <" + sender + ">"
		}
		m.facts = append(m.facts, homereview.Fact{
			ID: "mail:" + row.ActivityID.String(), Kind: row.Kind, Owner: "me", Recipient: "me",
			Thread: row.ThreadKey, Record: row.ActivityID.String(),
			Obligation:  row.OwedVerdict == activities.OwedVerdictAsksUs,
			AsksNothing: row.OwedVerdict == activities.OwedVerdictInformsUs,
			Summary:     fmt.Sprintf("%s direct from %s: %s", row.OccurredAt.In(now.Location()).Format(clockMinute), sender, row.Subject),
			Entries: mailText(row.ActivityID, mail.Preview, homereview.Entry{
				Head: entryReceived, Keep: true, Open: row.OwedVerdict != activities.OwedVerdictInformsUs,
			}),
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
	m.addSent(sent, now)
	return m, nil
}

// Contact overlap identifies a candidate, never proof of fulfillment.
// Link the mail excerpt once so the reviewer can check the actual item.
func (m personalMail) linkDelivery(f *homereview.Fact, task activities.OpenTask, loc *time.Location) {
	if task.CreatedAt.IsZero() {
		return
	}
	for _, about := range task.About {
		if about.EntityType != "contact" {
			continue
		}
		for _, sent := range m.sent[about.EntityID] {
			if !sent.SentAt.After(task.CreatedAt) || (!sent.DealID.IsZero() && f.Record != "" && sent.DealID.String() != f.Record) {
				continue
			}
			f.Entries = append(f.Entries, homereview.Entry{Record: sent.ActivityID.String(), Head: "Sent to task contact on " + sent.SentAt.In(loc).Format(time.DateOnly) + "; verify whether it carries the promised item"})
			return
		}
	}
}

// addSent adds our mails that wait for an answer.
func (m *personalMail) addSent(sent []attention.AwaitedReply, now time.Time) {
	// Sent follow-ups are optional. Keep room for incoming requests and tasks
	// even when the follow-up scan returns hundreds of messages.
	if len(sent) > attention.ReviewFollowUpLimit {
		m.partial = true
		sent = sent[:attention.ReviewFollowUpLimit]
	}
	m.sent = make(map[ids.UUID][]attention.AwaitedReply)
	for _, row := range sent {
		mail := row.EmailSummary
		if mail == nil || mail.DisplayStatus == crmcontracts.EmailAccessStatusWithheld {
			continue
		}
		if !row.ContactID.IsZero() && mail.Preview != nil && sentLabel(crmcontracts.Activity{EmailSummary: mail}) == entrySent {
			m.sent[row.ContactID] = append(m.sent[row.ContactID], row)
		}
		id := row.ActivityID.String()
		m.facts = append(m.facts, homereview.Fact{
			ID: "sent:" + id, Kind: "sent", Owner: "me", Record: id, Thread: row.ThreadKey,
			Summary: fmt.Sprintf("%s sent by me to %s; no reply visible: %.180s", row.SentAt.In(now.Location()).Format(time.DateOnly),
				derefString(mail.Counterparty), row.Subject),
			Entries: mailText(row.ActivityID, mail.Preview, homereview.Entry{Head: entrySent}),
		})
		m.activities = append(m.activities, row.ActivityID)
		if mail.CounterpartyContactId != nil {
			m.contacts = append(m.contacts, ids.UUID(*mail.CounterpartyContactId))
		}
	}
}

// mailText is the text of a mail with a fact of its own. The review shortens it
// as the day needs, so a light day reads the whole mail.
func mailText(id ids.UUID, preview *string, e homereview.Entry) []homereview.Entry {
	e.Text = values.CollapseSpace(linkText.ReplaceAllString(derefString(preview), "[link]"))
	if e.Text == "" {
		return nil
	}
	e.Record = id.String()
	return []homereview.Entry{e}
}

func includeMail(in *homereview.Input, reminders map[string][]int, f homereview.Fact) {
	if linked := reminders[f.Record]; len(linked) > 0 {
		for _, i := range linked {
			in.Facts[i].Summary += "; " + f.Summary
			in.Facts[i].Entries = append(in.Facts[i].Entries, f.Entries...)
			if f.Thread != "" {
				in.Facts[i].Thread = f.Thread
			}
		}
	} else {
		in.Facts = append(in.Facts, f)
	}
}

// Compare only facts read under today's permissions. The saved day is for
// rebuilding the revision, never for authorizing the read.
func (s reviewStamp) bindOriginalDay(input *homereview.Input, saved homereview.Result) error {
	input.Day, input.Revision = saved.Day, ""
	return bindReview(input, s, saved.At, nil)
}

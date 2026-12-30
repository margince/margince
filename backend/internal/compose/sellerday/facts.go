// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package sellerday prepares and publishes a private review for each reader.
package sellerday

import (
	"cmp"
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
	"github.com/margince/margince/backend/internal/compose/momentaction"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	activityKind = "activity"
	sentKind     = "sent"
	dealKind     = "deal"
	projectKind  = "project"
	leadKind     = "lead"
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
func (s Scheduler) reviewInput(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time) (homereview.Input, error) {
	in := homereview.Input{Reader: reader.String(), Day: now.Format(time.DateOnly), Language: string(identity.ReaderLanguageForRecord(ctx, tx))}
	record, err := dayrule.Zone(ctx, tx, occurredday.Combined, ids.Nil)
	if err != nil {
		return in, err
	}
	tasks, more, err := s.Activities.ListOpenTasksTx(ctx, tx, activities.ListOpenTasksInput{ExcludePastSuggestions: true, AsOf: now, AssigneeID: &reader, Limit: 200})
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
			depend(&in, "activity:"+task.ID.String(), link.EntityType, link.EntityID)
			if err := in.IncludeSubject(link.EntityType, link.EntityID); err != nil {
				return in, err
			}
		}
		task.Subject = task.TitleIn(in.Language)
		fact := reviewTask(task, reader, now, record)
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
	if err := s.includeDeals(ctx, tx, reader, now, openTasks, &in, record); err != nil {
		return in, err
	}
	err = s.promiseMail(ctx, tx, tasks, &in, now)
	return in, err
}

func includeLeads(in *homereview.Input, leads []contacts.HomeLead, reader ids.UUID, now time.Time, record *time.Location) {
	taskLeads := in.Subjects.Leads
	for _, row := range attention.ReviewLeadOrder(leads, now) {
		lead := *row.HomeLead
		if contacts.LeadNotice(commonapi.LeadAssessmentStatus(lead.AssessmentStatus)) || (!row.Visible && !leadConversation(lead, now)) {
			if slices.Contains(taskLeads, lead.ID) {
				in.Subjects.Contacts = append(in.Subjects.Contacts, lead.ContactIDs...)
			}
			continue
		}
		in.Subjects.Leads = append(in.Subjects.Leads, lead.ID)
		key := "lead:" + lead.ID.String()
		for _, id := range lead.ContactIDs {
			depend(in, key, "contact", id)
		}
		if lead.NextTaskID != nil {
			depend(in, key, "activity", *lead.NextTaskID)
			in.Subjects.Activities = append(in.Subjects.Activities, *lead.NextTaskID)
		}
		in.Subjects.Contacts = append(in.Subjects.Contacts, lead.ContactIDs...)
		in.Facts = append(in.Facts, reviewLead(lead, reader, now, record, row.State))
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
func taskDue(at *time.Time, timed bool, intent *commonapi.IntentTime, record, clock *time.Location) string {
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

func reviewLead(l contacts.HomeLead, reader ids.UUID, now time.Time, record *time.Location, state briefapi.HomeLeadRowState) homereview.Fact {
	needsReview := l.OwesReply || state == briefapi.HomeLeadRowStateAnswered
	detail := cmp.Or(string(state), l.AssessmentStatus, "no action due")
	loc := now.Location()
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s (%s) status %s", l.Name, optional.OrEmpty(l.Company), l.Source, l.Status)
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
		HistoryOnly: state == "" && l.Historical(now),
		ID:          "lead:" + l.ID.String(), Kind: leadKind, Record: l.ID.String(), Owner: reviewOwner(l.OwnerID, reader),
		Due: reviewInstant(l.Deadline, loc), Obligation: needsReview && l.Source != string(provenance.RecordSourceWebform) && l.OwnerID != nil && *l.OwnerID == reader,
		Summary: b.String(),
	}
	if l.NextTaskSubject != nil || l.NextTaskDueAt != nil {
		f.Summary += "; linked task (assignee unverified) " + optional.OrEmpty(l.NextTaskSubject)
		if due := taskDue(l.NextTaskDueAt, l.NextTaskHasTime, l.NextTaskDueIntent, record, now.Location()); due != "" {
			f.Summary += " due " + due
			if state == briefapi.HomeLeadRowStateAttemptDue {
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

// personalMail is the reader's direct and sent mail as facts.
type personalMail struct {
	counterparties map[string]ids.UUID
	facts          []homereview.Fact
	activities     []ids.UUID
	contacts       []ids.UUID
	partial        bool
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
		if f.Kind == sentKind && held[f.Record] {
			continue
		}
		if len(reminders[f.Record]) == 0 {
			m.bindContact(in, f.ID, f.ID)
			in.Facts = append(in.Facts, f)
			continue
		}
		for _, index := range reminders[f.Record] {
			task := &in.Facts[index]
			m.bindContact(in, task.ID, f.ID)
			task.Summary += "; " + f.Summary
			task.Entries = append(task.Entries, f.Entries...)
			if f.Thread != "" {
				task.Thread = f.Thread
			}
		}
	}
	in.Subjects.Activities = append(in.Subjects.Activities, m.activities...)
	in.Subjects.Contacts = append(in.Subjects.Contacts, m.contacts...)
}

// Personal correspondence can be filed on a contact alone. Worklist already
// resolves the direct recipient, ownership, snoozes and duplicate mailboxes.
func (s Scheduler) reviewMail(ctx context.Context, reader ids.UUID, now time.Time) (personalMail, error) {
	var m personalMail
	var rows []activities.WaitingReply
	var summaries map[ids.UUID]commonapi.EmailSummary
	var cut bool
	// Each seller binds the same waiting query. Release the snapshot before reading sent mail.
	err := database.WithSnapshot(ctx, s.DB.Pool(), func(ctx context.Context) error {
		return database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
			var err error
			rows, summaries, cut, err = s.Mail(ctx, now, attention.WaitingFor{Owner: &reader})
			return err
		})
	})
	if err != nil {
		return m, err
	}
	m.partial = cut
	for _, row := range rows {
		mail := summaries[row.ActivityID]
		if row.AddressedElsewhere || row.BccOnly || row.JudgeWithheld || row.OwnerID != reader || mail.DisplayStatus == commonapi.EmailAccessStatusWithheld {
			continue
		}
		sender := row.Sender
		if name := optional.OrEmpty(mail.Counterparty); name != "" && name != sender {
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
			m.contact("mail:"+row.ActivityID.String(), row.ContactID)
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

// Ask the Worklist's question only for unedited promises to one recipient.
// One recipient's copy cannot resolve the other recipients' claims.
func (s Scheduler) promiseMail(ctx context.Context, tx pgx.Tx, tasks []activities.OpenTask, in *homereview.Input, now time.Time) error {
	var promises []momentaction.PromiseTask
	for _, task := range tasks {
		if task.Version == 1 {
			promises = append(promises, momentaction.PromiseTask{ID: task.ID, System: task.SourceSystem, Source: task.SourceActivityID, Assignee: task.AssigneeID})
		}
	}
	candidates, err := momentaction.DoneCandidates(database.WithHeldTx(ctx, tx), contacts.NewStore(s.DB), promises)
	if err != nil {
		return err
	}
	single := slices.DeleteFunc(candidates, func(c momentaction.DoneCandidate) bool { return len(c.Recipients) != 1 })
	asked, err := momentaction.TasksDoneTx(ctx, tx, single, now)
	if err != nil || len(asked) == 0 {
		return err
	}
	idsToRead := make([]ids.UUID, 0, len(asked))
	for _, q := range asked {
		idsToRead = append(idsToRead, q.Sent.EmailID)
	}
	mail, err := activities.EmailSummariesByIDBatch(ctx, tx, idsToRead, now)
	if err != nil {
		return err
	}
	byID := make(map[string]*homereview.Fact, len(tasks))
	for i, f := range in.Facts {
		if f.Kind == "task" {
			byID[f.ID] = &in.Facts[i]
		}
	}
	for _, task := range tasks {
		f := byID["activity:"+task.ID.String()]
		if q, ok := asked[task.ID]; ok && f != nil {
			linkDelivery(in, f, task.CreatedAt, q, mail[q.Sent.EmailID], now.Location())
		}
	}
	return nil
}

func linkDelivery(in *homereview.Input, f *homereview.Fact, created time.Time, q momentaction.TaskAsked, mail commonapi.EmailSummary, loc *time.Location) {
	id := q.Sent.EmailID
	if !sentEvidence(&mail) || mail.Preview == nil || ids.UUID(mail.ActivityId) != id ||
		mail.CounterpartyContactId == nil || ids.UUID(*mail.CounterpartyContactId) != q.Contact ||
		created.IsZero() || !q.Sent.At.After(created) {
		return
	}
	// A thread can cover two deals. Require this record's own filing.
	if f.Record != "" && !slices.ContainsFunc(in.Facts, func(record homereview.Fact) bool {
		return (record.Kind == dealKind || record.Kind == leadKind) && record.Record == f.Record &&
			slices.ContainsFunc(record.Entries, func(e homereview.Entry) bool { return e.Record == id.String() })
	}) {
		return
	}
	f.Entries = append(f.Entries, mailText(id, mail.Preview, homereview.Entry{Head: "SENT on promise thread to recipient " + q.Sent.At.In(loc).Format(time.DateOnly) + "; verify the exact item"})...)
	in.Subjects.Activities = append(in.Subjects.Activities, id)
	depend(in, f.ID, "contact", q.Contact)
	in.Subjects.Contacts = append(in.Subjects.Contacts, q.Contact)
}

func sentEvidence(mail *commonapi.EmailSummary) bool {
	return mail != nil && mail.DisplayStatus != commonapi.EmailAccessStatusWithheld &&
		mail.CalendarInvitation == nil && mail.CalendarChange == nil && sentLabel(mail.Delivery) == entrySent
}

// addSent adds our mails that wait for an answer.
func (m *personalMail) addSent(sent []attention.AwaitedReply, now time.Time) {
	// Sent follow-ups are optional. Keep room for incoming requests and tasks
	// even when the follow-up scan returns hundreds of messages.
	if len(sent) > attention.ReviewFollowUpLimit {
		m.partial = true
		sent = sent[:attention.ReviewFollowUpLimit]
	}
	for _, row := range sent {
		mail := row.EmailSummary
		if !sentEvidence(mail) {
			continue
		}
		id := row.ActivityID.String()
		m.facts = append(m.facts, homereview.Fact{
			ID: "sent:" + id, Kind: sentKind, Owner: "me", Record: id, Thread: row.ThreadKey,
			Summary: fmt.Sprintf("%s sent by me to %s; no reply visible: %.180s", row.SentAt.In(now.Location()).Format(time.DateOnly),
				optional.OrEmpty(mail.Counterparty), row.Subject),
			Entries: mailText(row.ActivityID, mail.Preview, homereview.Entry{Head: entrySent}),
		})
		m.activities = append(m.activities, row.ActivityID)
		if mail.CounterpartyContactId != nil {
			m.contact("sent:"+id, ids.UUID(*mail.CounterpartyContactId))
		}
	}
}

func (m *personalMail) contact(key string, id ids.UUID) {
	if m.counterparties == nil {
		m.counterparties = map[string]ids.UUID{}
	}
	m.counterparties[key] = id
	m.contacts = append(m.contacts, id)
}

func (m personalMail) bindContact(in *homereview.Input, key, mail string) {
	if id, ok := m.counterparties[mail]; ok {
		depend(in, key, "contact", id)
	}
}

// A quoted promise in a reply is not evidence that the sender kept it.
func mailText(id ids.UUID, preview *string, e homereview.Entry) []homereview.Entry {
	e.Text = entryText(textlang.OwnWords(optional.OrEmpty(preview)), "")
	if e.Text == "" {
		return nil
	}
	e.Record = id.String()
	return []homereview.Entry{e}
}

// Compare only facts read under today's permissions. The saved day is for
// rebuilding the revision, never for authorizing the read.
func (s reviewStamp) bindOriginalDay(input *homereview.Input, saved homereview.Result) error {
	input.Day, input.Revision = saved.Day, ""
	return bindReview(input, s, saved.At, nil)
}

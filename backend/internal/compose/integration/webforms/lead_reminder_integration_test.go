// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/webformlead"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	noticesapi "github.com/margince/margince/backend/internal/contracts/notices"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

const reminderZone = "Asia/Ho_Chi_Minh"

// reminderFixture is a form whose leads Mia alone hands out, with Tom as the
// backup and Rita as the colleague who gets one. The target is four business
// hours.
type reminderFixture struct {
	claimFixture
	ritaSeat *apptest.AppEnv
	ritaID   string
}

func setupReminder(t *testing.T) reminderFixture {
	t.Helper()
	f := reminderFixture{claimFixture: setupClaimTeam(t)}
	f.ritaSeat, f.ritaID = f.rita(t)
	if status := f.admin.Call(t, "DELETE", "/v1/teams/"+f.team+"/members/"+f.tID, nil, nil, nil); status >= http.StatusBadRequest {
		t.Fatalf("leave the leads to Mia: %d", status)
	}
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE app_user SET timezone = $1`, reminderZone); err != nil {
		t.Fatal(err)
	}
	var saved leadsapi.LeadSettings
	if status := f.admin.Call(t, "PATCH", "/v1/leads/settings", integration.AnyMap{
		"first_response_enabled": true, "first_response_target_minutes": 240,
		"first_response_business_hours": true, "unassigned_escalation_user_id": f.tID,
	}, nil, &saved); status != http.StatusOK || !saved.FirstResponseBusinessHours || saved.UnassignedEscalationUserId == nil {
		t.Fatalf("set the reminder up: %d %+v", status, saved)
	}
	return f
}

// arrivedAt files a website lead as if the visitor had written at when.
func (f reminderFixture) arrivedAt(t *testing.T, email string, when time.Time) string {
	t.Helper()
	f.post(t, email, "Please call me")
	lead, _, _ := f.lead(t, email)
	for _, move := range []string{
		`UPDATE lead SET created_at = $2 WHERE id = $1`,
		`UPDATE activity SET occurred_at = $2 WHERE id IN (SELECT activity_id FROM activity_link WHERE lead_id = $1)`,
	} {
		if _, err := f.admin.Owner.Exec(t.Context(), move, lead, when); err != nil {
			t.Fatal(err)
		}
	}
	return lead
}

// scan runs the deadline check as of now and delivers what it finds. It answers
// how many leads it found late.
func (f reminderFixture) scan(t *testing.T, now time.Time) int {
	t.Helper()
	return f.scanBefore(t, now, func() {})
}

// scanBefore is scan with something that happens between the check and the
// delivery.
func (f reminderFixture) scanBefore(t *testing.T, now time.Time, meanwhile func()) int {
	t.Helper()
	late, err := contacts.NewStore(f.admin.DB()).ScanLeadSLA(principal.SystemActing(t.Context(), "system:test-scan"), now)
	if err != nil {
		t.Fatal(err)
	}
	meanwhile()
	for _, lead := range late {
		event := f.event(t, "lead.sla_breached", lead.LeadID.String())
		f.handle(t, event)
		f.handle(t, event)
	}
	return len(late)
}

func (f reminderFixture) wantReminders(t *testing.T, want ...string) {
	t.Helper()
	rows, err := f.admin.Owner.Query(t.Context(), `SELECT u.display_name || CASE WHEN n.read_at IS NULL THEN ' unread: ' ELSE ' read: ' END || n.subject || CASE WHEN n.body = '' THEN '' ELSE ' | ' || n.body END
		FROM notice n JOIN app_user u ON u.id = n.recipient_user_id
		WHERE n.kind = $1 AND n.retracted_at IS NULL`, notices.KindLeadSLA)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("standing reminders:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// reminderOf is the one reminder in a colleague's bell.
func reminderOf(t *testing.T, seat *apptest.AppEnv) noticesapi.NotificationItem {
	t.Helper()
	lines := bellOf(t, seat, notices.KindLeadSLA)
	if len(lines) != 1 {
		t.Fatalf("%d reminders in the bell, want one: %+v", len(lines), lines)
	}
	return lines[0]
}

// called logs a call to the lead's visitor, their first reply.
func (f reminderFixture) called(t *testing.T, lead string, when time.Time) {
	t.Helper()
	if status := f.admin.Call(t, "POST", "/v1/activities", integration.AnyMap{
		"kind": "call", "subject": "Called Vera", "direction": "outbound", "occurred_at": when, "source": "manual",
		"links": []integration.AnyMap{{"entity_type": "lead", "entity_id": lead}},
	}, map[string]string{"Idempotency-Key": ids.NewV7().String()}, nil); status != http.StatusCreated {
		t.Fatalf("log the call: %d", status)
	}
}

// answer stamps the first reply as the subscriber of a logged call does.
func (f reminderFixture) answer(t *testing.T, lead string) {
	t.Helper()
	id, err := ids.Parse(lead)
	if err != nil {
		t.Fatal(err)
	}
	if set, err := contacts.NewStore(f.admin.DB()).RecordLeadFirstResponse(principal.SystemActing(t.Context(), "system:test-reply"),
		ids.From[ids.LeadKind](id), clocktest.Now(t)); err != nil || !set {
		t.Fatalf("stamp the first reply: %v (%v)", set, err)
	}
}

// merge folds one lead into another, as settling a duplicate does.
func (f reminderFixture) merge(t *testing.T, from, into string) {
	t.Helper()
	source, err := ids.Parse(from)
	if err != nil {
		t.Fatal(err)
	}
	target, err := ids.Parse(into)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contacts.NewStore(f.admin.DB()).MergeLead(principal.SystemActing(t.Context(), "system:test-merge"),
		ids.From[ids.LeadKind](source), ids.From[ids.LeadKind](target)); err != nil {
		t.Fatal(err)
	}
}

func (f reminderFixture) tasksOn(t *testing.T, lead string) int {
	t.Helper()
	var tasks int
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id WHERE l.lead_id = $1 AND a.kind = 'task'`, lead).Scan(&tasks); err != nil {
		t.Fatal(err)
	}
	return tasks
}

func fridayAfternoon(t *testing.T) time.Time {
	t.Helper()
	zone, err := time.LoadLocation(reminderZone)
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(2026, 1, 9, 16, 30, 0, 0, zone)
}

func TestALeadNobodyHandsOutRemindsTheTeamAndTheBackupOnce(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	due := time.Date(2026, 1, 12, 12, 30, 0, 0, arrived.Location())
	lead := f.arrivedAt(t, "vera@visitor.example", arrived)
	mailed := f.mails(t)

	if late := f.scan(t, due.Add(-time.Minute)); late != 0 {
		t.Fatalf("%d leads late a minute before Monday 12:30", late)
	}
	f.wantListed(t, "before the deadline", lead, map[*apptest.AppEnv]bool{f.mia: true, f.tom: false, f.ritaSeat: false})
	if late := f.scan(t, due.Add(time.Minute)); late != 1 {
		t.Fatalf("%d leads late a minute after Monday 12:30, want one", late)
	}
	f.wantReminders(t,
		"Mia unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet.",
		"Tom unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet, and you are the backup.")
	if got := f.mails(t) - mailed; got != 2 {
		t.Fatalf("%d mails queued for the reminder, want one each for Mia and Tom", got)
	}
	if tasks := f.tasksOn(t, lead); tasks != 0 {
		t.Errorf("%d tasks beside the lead's own row on both Worklists", tasks)
	}
	if line := reminderOf(t, f.tom); !assignable(line) || line.Target == nil {
		t.Errorf("the backup's reminder offers no hand-over: %+v", line)
	}
	f.wantListed(t, "overdue", lead, map[*apptest.AppEnv]bool{f.mia: true, f.tom: true, f.ritaSeat: false})

	_, version, _ := f.lead(t, "vera@visitor.example")
	if status := assign(t, f.tom, lead, version, f.ritaID); status != http.StatusOK {
		t.Fatalf("the backup assigns the lead: %d", status)
	}
	f.deliver(t, "lead.updated", lead)
	f.wantReminders(t, "Mia read: Rita has this lead now: Vera Visitor", "Tom read: Rita has this lead now: Vera Visitor")
	f.wantListed(t, "assigned", lead, map[*apptest.AppEnv]bool{f.mia: false, f.tom: false, f.ritaSeat: true})

	var row commonapi.Lead
	if status := f.ritaSeat.Call(t, "GET", "/v1/leads/"+lead, nil, nil, &row); status != http.StatusOK || row.SlaDeadlineAt == nil || !row.SlaDeadlineAt.Equal(due) {
		t.Fatalf("Rita's lead is due %v (%d), want it still due %s", row.SlaDeadlineAt, status, due)
	}
	if late := f.scan(t, due.AddDate(0, 1, 0)); late != 0 {
		t.Fatalf("the lead reminds %d more times after somebody got it", late)
	}
}

func TestALeadSomebodyHasRemindsOnlyThem(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	lead := f.arrivedAt(t, "owned@visitor.example", arrived)
	_, version, _ := f.lead(t, "owned@visitor.example")
	if status := assign(t, f.mia, lead, version, f.ritaID); status != http.StatusOK {
		t.Fatalf("assign: %d", status)
	}
	if late := f.scan(t, arrived.AddDate(0, 0, 4)); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	reminded := "Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12."
	f.wantReminders(t, "Rita unread: "+reminded)
	if tasks := f.tasksOn(t, lead); tasks != 1 {
		t.Errorf("%d tasks for the owner, want one", tasks)
	}
	// The event of the hand-over arrives after the reminder. Mia gave Rita the
	// lead, so Rita has answered nothing.
	f.deliver(t, "lead.updated", lead)
	f.wantReminders(t, "Rita unread: "+reminded)

	f.answer(t, lead)
	f.deliver(t, "lead.updated", lead)
	f.wantReminders(t, "Rita read: "+reminded)
}

// The lead goes back to nobody between the check and the reminder. The former
// owner is nobody's backup, and the event of the hand-back takes nothing away.
func TestALeadGivenBackBeforeItsReminderRemindsTheTeam(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	lead := f.arrivedAt(t, "returned@visitor.example", arrived)
	give := func(owner string) {
		_, version, _ := f.lead(t, "returned@visitor.example")
		if status := assign(t, f.admin, lead, version, owner); status != http.StatusOK {
			t.Fatalf("give the lead to %q: %d", owner, status)
		}
	}
	give(f.ritaID)
	mailed := f.mails(t)
	if late := f.scanBefore(t, arrived.AddDate(0, 0, 4), func() { give(nobody) }); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	want := []string{
		"Mia unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet.",
		"Tom unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet, and you are the backup.",
	}
	f.wantReminders(t, want...)
	f.deliver(t, "lead.updated", lead)
	f.wantReminders(t, want...)
	if got := f.mails(t) - mailed; got != 0 {
		t.Errorf("%d mails about a lead found long after its deadline", got)
	}
}

// A backup who takes the lead has nobody to hand it to. A lead given back is
// offered to the team again, without a second reminder.
func TestAReminderFollowsALeadThatIsKeptAndGivenBack(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	lead := f.arrivedAt(t, "kept@visitor.example", arrived)
	if late := f.scan(t, arrived.AddDate(0, 0, 4)); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	for _, step := range []struct {
		owner string
		want  []string
	}{
		{f.tID, []string{"Mia read: Tom has this lead now: Vera Visitor", "Tom read: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12."}},
		{nobody, []string{}},
	} {
		_, version, _ := f.lead(t, "kept@visitor.example")
		if status := assign(t, f.tom, lead, version, step.owner); status != http.StatusOK {
			t.Fatalf("give the lead to %q: %d", step.owner, status)
		}
		f.deliver(t, "lead.updated", lead)
		f.wantReminders(t, step.want...)
	}
}

func TestAReminderForgetsTheLeadWithItsReadersAccess(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	f.arrivedAt(t, "hidden@visitor.example", arrived)
	if late := f.scan(t, arrived.AddDate(0, 0, 4)); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE role SET permissions = jsonb_set(permissions, '{objects,lead,read}', 'false') WHERE key = 'rep'`); err != nil {
		t.Fatal(err)
	}
	if line := reminderOf(t, f.mia); line.Subject != "A lead you can no longer see" || line.Body != nil || line.Target != nil || assignable(line) {
		t.Fatalf("a reader who lost access still reads %+v", line)
	}
}

// Who has the lead now stays readable, since it is why the line changed. The
// visitor's name goes, in the reminder as in the announcement.
func TestATakenLeadForgetsTheVisitorWithItsReadersAccess(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	lead := f.arrivedAt(t, "taken@visitor.example", arrived)
	if late := f.scan(t, arrived.AddDate(0, 0, 4)); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	_, version, _ := f.lead(t, "taken@visitor.example")
	if status := assign(t, f.mia, lead, version, f.ritaID); status != http.StatusOK {
		t.Fatalf("assign: %d", status)
	}
	f.deliver(t, "lead.updated", lead)
	lines := func() []noticesapi.NotificationItem {
		return append(bellOf(t, f.mia, notices.KindLeadSLA), bellOf(t, f.mia, notices.KindWebsiteLead)...)
	}
	for _, line := range lines() {
		if line.Subject != "Rita has this lead now: Vera Visitor" {
			t.Fatalf("while the lead is open to Mia she reads %q", line.Subject)
		}
	}
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE role SET permissions = jsonb_set(permissions, '{objects,lead,read}', 'false') WHERE key = 'rep'`); err != nil {
		t.Fatal(err)
	}
	hidden := lines()
	if len(hidden) != 2 {
		t.Fatalf("%d lines after Mia lost access, want the reminder and the announcement", len(hidden))
	}
	for _, line := range hidden {
		if said, err := json.Marshal(line); err != nil || line.Subject != "Rita has this lead now" || strings.Contains(string(said), "Vera") || strings.Contains(string(said), "visitor.example") {
			t.Errorf("a reader who lost access still reads %s (%v)", said, err)
		}
	}
}

// The lead is merged away between the check and the reminder. Whoever answers
// for the lead that is left hears of it, once.
func TestALeadMergedBeforeItsReminderRemindsOfTheOneLeft(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	due := time.Date(2026, 1, 12, 12, 30, 0, 0, arrived.Location())
	merged := f.arrivedAt(t, "merged@visitor.example", arrived)
	left := f.arrivedAt(t, "left@visitor.example", due)
	late := f.scanBefore(t, due.Add(time.Minute), func() { f.merge(t, merged, left) })
	if late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	want := []string{
		"Mia unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet.",
		"Tom unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet, and you are the backup.",
	}
	f.wantReminders(t, want...)
	if line := reminderOf(t, f.mia); line.Target == nil || line.Target.Id.String() != left {
		t.Errorf("the reminder opens %+v, want the lead that is left", line.Target)
	}
	f.deliver(t, "lead.merged", merged)
	if late := f.scan(t, due.AddDate(0, 1, 0)); late != 0 {
		t.Fatalf("the lead that is left reminds %d more times", late)
	}
	f.wantReminders(t, want...)
}

// Both leads are late, and they become one before either reminder is out.
func TestTwoLateLeadsMergedBeforeTheirRemindersRemindOnce(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	merged := f.arrivedAt(t, "first@visitor.example", arrived)
	left := f.arrivedAt(t, "second@visitor.example", arrived.Add(time.Minute))
	if late := f.scanBefore(t, arrived.AddDate(0, 0, 4), func() { f.merge(t, merged, left) }); late != 2 {
		t.Fatalf("%d leads late, want both", late)
	}
	for _, seat := range []*apptest.AppEnv{f.mia, f.tom} {
		reminderOf(t, seat)
	}
}

// A reply after the deadline still beats the reminder. The mark that the reply
// was late stays.
func TestALateReplyBeforeTheReminderRemindsNobody(t *testing.T) {
	t.Parallel()
	for name, when := range map[string]string{"before the check": "scan", "before the reminder": "delivery"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupReminder(t)
			arrived := fridayAfternoon(t)
			lead := f.arrivedAt(t, "late@visitor.example", arrived)
			replied, now := arrived.AddDate(0, 0, 3).Add(time.Hour), arrived.AddDate(0, 0, 4)
			_, version, _ := f.lead(t, "late@visitor.example")
			if status := assign(t, f.mia, lead, version, f.ritaID); status != http.StatusOK {
				t.Fatalf("assign: %d", status)
			}
			if when == "scan" {
				f.called(t, lead, replied)
			}
			mailed := f.mails(t)
			late := f.scanBefore(t, now, func() {
				if when == "delivery" {
					f.called(t, lead, replied)
				}
			})
			if late != 1 {
				t.Fatalf("%d leads marked late, want the one answered after its deadline", late)
			}
			f.wantReminders(t)
			if tasks, mails := f.tasksOn(t, lead), f.mails(t)-mailed; tasks != 0 || mails != 0 {
				t.Errorf("%d tasks and %d mails about an answered lead", tasks, mails)
			}
		})
	}
}

// The mail is written as the lead stands when it leaves.
func TestTheBackupsMailStaysBackOnceTheLeadIsInHand(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	due := time.Date(2026, 1, 12, 12, 30, 0, 0, arrived.Location())
	lead := f.arrivedAt(t, "backup@visitor.example", arrived)
	_, version, _ := f.lead(t, "backup@visitor.example")
	if status := assign(t, f.mia, lead, version, f.ritaID); status != http.StatusOK {
		t.Fatalf("assign: %d", status)
	}
	standing := func(id, status string) {
		if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE app_user SET status = $2 WHERE id = $1`, id, status); err != nil {
			t.Fatal(err)
		}
	}
	standing(f.ritaID, "suspended")
	if late := f.scan(t, due.Add(time.Minute)); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	f.wantReminders(t, "Tom unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Its owner can no longer answer it, and you are the backup.")
	f.wantMail(t, "its owner has left", true)
	standing(f.ritaID, "active")
	f.wantMail(t, "its owner is back", false)
	standing(f.ritaID, "suspended")
	f.called(t, lead, due.Add(time.Hour))
	f.wantMail(t, "it is answered", false)
}

// wantMail asks whether the one reminder's mail would leave now.
func (f reminderFixture) wantMail(t *testing.T, when string, want bool) {
	t.Helper()
	f.wantMailTo(t, "", when, want)
}

// wantMailTo is wantMail for one of several readers.
func (f reminderFixture) wantMailTo(t *testing.T, reader, when string, want bool) {
	t.Helper()
	var recipient, target ids.UUID
	var text systemtext.Message
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT recipient_user_id, target_id, system_text FROM notice WHERE kind = $1 AND retracted_at IS NULL AND $2 IN ('', recipient_user_id::text)`, notices.KindLeadSLA, reader).Scan(&recipient, &target, &text); err != nil {
		t.Fatal(err)
	}
	attempt := notices.EmailAttempt{Recipient: ids.From[ids.UserKind](recipient), Notice: notices.Notice{
		Kind: notices.KindLeadSLA, Target: notices.Target{Type: "lead", ID: target}, SystemText: &text,
	}}
	_, stands, failure := webformlead.OverdueMail(principal.SystemActing(t.Context(), "system:test-mail"), f.admin.DB(), attempt, "https://crm.example", mailcopy.For("en"), func(at time.Time) time.Time { return at })
	if failure != "" || stands != want {
		t.Fatalf("when %s the mail leaves: %v (%s), want %v", when, stands, failure, want)
	}
}

// Only colleagues who may claim the lead count, as only they are told of it.
func TestBusinessHoursLeaveOutATeamMemberWhoMayNotClaim(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	_, early := f.joinAs(t, "early@claims.example", "Early", "read_only")
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE app_user SET seat_type = 'full', timezone = $2, work_start_minute = 300, work_end_minute = 1200, work_days = '{1,2,3,4,5,6,7}' WHERE id = $1`, early, reminderZone); err != nil {
		t.Fatal(err)
	}
	arrived := fridayAfternoon(t)
	due := time.Date(2026, 1, 12, 12, 30, 0, 0, arrived.Location())
	lead := f.arrivedAt(t, "hours@visitor.example", arrived)
	if late := f.scan(t, due.Add(-time.Minute)); late != 0 {
		t.Fatalf("%d leads late by the hours of a colleague who may not claim them", late)
	}
	var row commonapi.Lead
	if status := f.mia.Call(t, "GET", "/v1/leads/"+lead, nil, nil, &row); status != http.StatusOK || row.SlaDeadlineAt == nil || !row.SlaDeadlineAt.Equal(due) {
		t.Fatalf("the lead is due %v (%d), want %s", row.SlaDeadlineAt, status, due)
	}
}

func TestAnAnsweredLeadRemindsNobody(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	lead := f.arrivedAt(t, "answered@visitor.example", arrived)
	f.called(t, lead, arrived.Add(20*time.Minute))
	if late := f.scan(t, arrived.AddDate(0, 0, 4)); late != 0 {
		t.Fatalf("an answered lead reminded %d times", late)
	}
	f.wantReminders(t)
}

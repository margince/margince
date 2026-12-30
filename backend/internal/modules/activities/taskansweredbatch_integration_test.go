// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type storedAnswerFixture struct {
	e     *resolveEnv
	store *Store
	rep   context.Context
}

func (f storedAnswerFixture) seat(user ids.UUID) context.Context {
	return principal.WithActor(f.e.systemCtx(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, SeatType: principal.SeatFull, Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"activity": {Create: true, Read: true, Update: true}, "contact": {Read: true, Update: true}}}})
}

// task writes the rep's open task on a fresh contact reached at address.
func (f storedAnswerFixture) task(t *testing.T, address string) (ids.UUID, time.Time) {
	t.Helper()
	return f.typedTask(t, address, nil)
}

func (f storedAnswerFixture) typedTask(t *testing.T, address string, kind *commonapi.TaskType) (ids.UUID, time.Time) {
	t.Helper()
	contact := f.e.seedContact(t)
	f.e.exec(t, `INSERT INTO contact_email (contact_id,email,email_type,source,captured_by) VALUES ($1,$2,'work','manual','human:test')`, contact, address)
	task, _, err := f.store.LogActivity(f.rep, LogActivityInput{Kind: "task", TaskType: kind, Subject: new("Send the file"), Source: "manual", AssigneeID: new(ids.From[ids.UserKind](f.e.rep)), Links: []ActivityLinkInput{{EntityType: "contact", EntityID: contact}}})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(task.Id), task.CreatedAt
}

// mail stores an outbound mail the way capture does, without running the rule.
func (f storedAnswerFixture) mail(as context.Context, t *testing.T, to string, at time.Time) ids.UUID {
	t.Helper()
	return f.addressed(as, t, []string{to}, nil, at)
}

func (f storedAnswerFixture) addressed(as context.Context, t *testing.T, to, cc []string, at time.Time) ids.UUID {
	t.Helper()
	direction := "outbound"
	mail, _, err := f.store.LogActivity(as, LogActivityInput{Kind: "email", Subject: new("The file"), Direction: &direction, OccurredAt: &at, EmailFrom: "rep@resolve.test", EmailTo: to, EmailCc: cc, ThreadKey: "thread-" + ids.NewV7().String(), CounterpartyOutboundAttested: true, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(mail.Id)
}

func (f storedAnswerFixture) run(t *testing.T, limit int) int {
	t.Helper()
	completed := 0
	after := ids.UUID{}
	for {
		var scanned []ids.UUID
		err := f.store.tx(f.e.systemCtx(), func(tx pgx.Tx) error {
			var n int
			var err error
			scanned, n, err = f.store.CompleteAnsweredTasksTx(f.e.systemCtx(), tx, after, limit)
			completed += n
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(scanned) > limit {
			t.Fatalf("a page of %d inspected %d tasks", limit, len(scanned))
		}
		if len(scanned) == 0 {
			return completed
		}
		after = scanned[len(scanned)-1]
	}
}

func TestStoredMailClosesTheTasksItAnsweredOnce(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	colleague := ids.NewV7()
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Colleague')`, colleague, "colleague-"+colleague.String()+"@resolve.test")
	f := storedAnswerFixture{e: e, store: NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))}
	f.rep = f.seat(e.rep)

	answered, created := f.task(t, "answered@stored.test")
	f.mail(f.rep, t, "answered@stored.test", created.Add(time.Hour))
	newest := f.mail(f.rep, t, "answered@stored.test", created.Add(2*time.Hour))
	f.mail(f.seat(colleague), t, "answered@stored.test", created.Add(3*time.Hour))

	earlier, created := f.task(t, "earlier@stored.test")
	f.mail(f.rep, t, "earlier@stored.test", created.Add(-48*time.Hour))
	elsewhere, created := f.task(t, "elsewhere@stored.test")
	f.mail(f.rep, t, "someone-else@stored.test", created.Add(time.Hour))
	byColleague, created := f.task(t, "colleague@stored.test")
	f.mail(f.seat(colleague), t, "colleague@stored.test", created.Add(time.Hour))
	bulk, created := f.task(t, "bulk@stored.test")
	e.exec(t, `UPDATE activity SET bulk_mail_attested=true WHERE id=$1`, f.mail(f.rep, t, "bulk@stored.test", created.Add(time.Hour)))
	blind, created := f.task(t, "blind@stored.test")
	hidden := f.mail(f.rep, t, "blind@stored.test", created.Add(time.Hour))
	e.exec(t, `DELETE FROM activity_participant WHERE activity_id=$1 AND role IN ('to','cc')`, hidden)
	e.exec(t, `INSERT INTO activity_participant (activity_id, address, role) VALUES ($1, 'blind@stored.test', 'bcc')`, hidden)

	undone, created := f.task(t, "undone@stored.test")
	f.mail(f.rep, t, "undone@stored.test", created.Add(time.Hour))
	if n, err := f.store.completeContactTasksAnsweredBy(e.systemCtx(), ids.From[ids.ActivityKind](f.mail(f.rep, t, "undone@stored.test", created.Add(2*time.Hour)))); err != nil || n != 1 {
		t.Fatalf("live rule completed %d: %v", n, err)
	}
	if _, err := f.store.UpdateActivity(f.rep, ids.From[ids.ActivityKind](undone), UpdateActivityInput{IsDone: new(false)}); err != nil {
		t.Fatal(err)
	}
	if n, err := f.store.completeContactTasksAnsweredBy(e.systemCtx(), ids.From[ids.ActivityKind](f.mail(f.rep, t, "undone@stored.test", created.Add(3*time.Hour)))); err != nil || n != 0 {
		t.Fatalf("a mail after the reopen closed the task again: %d, %v", n, err)
	}
	copied, created := f.task(t, "copied@stored.test")
	f.addressed(f.rep, t, []string{"someone-else@stored.test"}, []string{"copied@stored.test"}, created.Add(time.Hour))
	among, created := f.task(t, "among@stored.test")
	f.addressed(f.rep, t, []string{"someone-else@stored.test", "among@stored.test"}, nil, created.Add(time.Hour))

	if n := f.run(t, 2); n != 2 {
		t.Fatalf("the batch completed %d tasks, want 2", n)
	}
	for name, closed := range map[string]ids.UUID{"stored mail": answered, "one of several To recipients": among} {
		if !e.isDone(t, closed) {
			t.Errorf("a task answered by %s stayed open", name)
		}
	}
	for name, open := range map[string]ids.UUID{"earlier mail": earlier, "another contact": elsewhere, "a colleague's mail": byColleague, "bulk mail": bulk, "Bcc-only mail": blind, "Cc-only mail": copied, "an undone completion": undone} {
		if e.isDone(t, open) {
			t.Errorf("%s closed its task", name)
		}
	}
	receipts, err := f.store.RecentTaskCompletions(f.rep, created.Add(-time.Hour), 10)
	cited := map[ids.UUID]ids.UUID{}
	for _, receipt := range receipts {
		cited[receipt.ID] = receipt.EvidenceID
	}
	if err != nil || len(receipts) != 2 || cited[answered] != newest {
		t.Fatalf("receipts=%+v, %v; want one per closed task, citing the newest mail", receipts, err)
	}
	if n := f.run(t, 2); n != 0 {
		t.Fatalf("a second run completed %d tasks", n)
	}
}

func TestMailRespectsTaskType(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	f := storedAnswerFixture{e: e, store: NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))}
	f.rep = f.seat(e.rep)
	for kind, want := range map[commonapi.TaskType]int{
		commonapi.TaskTypeReply: 1, commonapi.TaskTypeReachOut: 1, commonapi.TaskTypeMeet: 0,
		commonapi.TaskTypeReview: 0, commonapi.TaskTypeDecide: 0, commonapi.TaskTypeDo: 0,
	} {
		address := string(kind) + "@stored.test"
		_, created := f.typedTask(t, address, &kind)
		mail := f.mail(f.rep, t, address, created.Add(time.Hour))
		n, err := f.store.completeContactTasksAnsweredBy(e.systemCtx(), ids.From[ids.ActivityKind](mail))
		if err != nil || n != want {
			t.Fatalf("type %s closed %d, want %d: %v", kind, n, want, err)
		}
	}
	if n := f.run(t, 2); n != 0 {
		t.Fatalf("replay closed %d unrelated tasks", n)
	}
}

func TestMailSelectsOnlyOneObligationAcrossReplayPages(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"ambiguous", "same thread", "different thread", "older answer"} {
		t.Run(scenario, func(t *testing.T) {
			e := setupResolve(t)
			f := storedAnswerFixture{e: e, store: NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))}
			f.rep = f.seat(e.rep)
			buyer := f.e.seedContact(t)
			const address = "buyer@stored.test"
			f.e.exec(t, `INSERT INTO contact_email (contact_id,email,email_type,source,captured_by) VALUES ($1,$2,'work','manual','human:test')`, buyer, address)
			links := []ActivityLinkInput{{EntityType: "contact", EntityID: buyer}}
			origin, _, err := f.store.LogActivity(f.rep, LogActivityInput{Kind: "email", Direction: new("inbound"), Subject: new("Quote"), ThreadKey: "quote", EmailFrom: address, EmailTo: []string{"rep@resolve.test"}, Source: "manual", Links: links})
			if err != nil {
				t.Fatal(err)
			}
			task := func(source *ids.UUID) commonapi.Activity {
				t.Helper()
				row, _, err := f.store.LogActivity(f.rep, LogActivityInput{Kind: "task", Subject: new("Write to buyer"), SourceActivityID: source, Source: "manual", AssigneeID: new(ids.From[ids.UserKind](e.rep)), Links: links})
				if err != nil {
					t.Fatal(err)
				}
				return row
			}
			var anchor *ids.UUID
			if scenario != "ambiguous" {
				anchor = new(ids.UUID(origin.Id))
			}
			first := task(anchor)
			var other ids.UUID
			if scenario != "different thread" && scenario != "older answer" {
				other = ids.UUID(task(nil).Id)
			}
			thread := "quote"
			if scenario == "different thread" {
				thread = "another"
			}
			mail, _, err := f.store.LogActivity(f.rep, LogActivityInput{Kind: "email", Direction: new("outbound"), Subject: new("Follow-up"), ThreadKey: thread, OccurredAt: new(first.CreatedAt.Add(time.Hour)), EmailFrom: "rep@resolve.test", EmailTo: []string{address}, CounterpartyOutboundAttested: true, Source: "manual"})
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if scenario == "older answer" {
				f.mail(f.rep, t, address, first.CreatedAt.Add(2*time.Hour))
			}
			if scenario == "same thread" || scenario == "older answer" {
				want = 1
			}
			if n := f.run(t, 1); n != want {
				t.Fatalf("one-task pages completed %d, want %d", n, want)
			}
			if e.isDone(t, ids.UUID(first.Id)) != (want == 1) || (!other.IsZero() && e.isDone(t, other)) {
				t.Fatal("wrong obligation completed")
			}
			if want == 1 {
				if _, err := f.store.UpdateActivity(f.rep, ids.From[ids.ActivityKind](ids.UUID(first.Id)), UpdateActivityInput{IsDone: new(false)}); err != nil {
					t.Fatal(err)
				}
			}
			if n, err := f.store.completeContactTasksAnsweredBy(e.systemCtx(), ids.From[ids.ActivityKind](ids.UUID(mail.Id))); err != nil || n != 0 {
				t.Fatalf("replay completed %d: %v", n, err)
			}
			if n := f.run(t, 10); n != 0 {
				t.Fatalf("replay completed %d", n)
			}
		})
	}
}

func TestMailWithAConflictingDealDoesNotResolveTheContactTask(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	f := storedAnswerFixture{e: e, store: NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))}
	f.rep = f.seat(e.rep)
	deals := sendEnv{owner: e.owner}
	first := deals.seedDeal(t, "First")
	second := deals.seedDeal(t, "Second")
	link := func(activity, deal ids.UUID) {
		t.Helper()
		e.exec(t, `INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES ($1,'deal',$2)`, activity, deal)
	}
	const address = "buyer@deal.test"
	task, at := f.task(t, address)
	link(task, first)
	sent := f.mail(f.rep, t, address, at.Add(time.Hour))
	link(sent, second)
	if n := f.run(t, 1); n != 0 {
		t.Fatal("email about another deal closed the task")
	}
	unrelated := f.mail(f.rep, t, address, at.Add(90*time.Minute))
	link(unrelated, first)
	e.exec(t, `UPDATE activity_link SET deal_relevance='unrelated',relevance_source='human' WHERE activity_id=$1 AND deal_id=$2`, unrelated, first)
	if n := f.run(t, 1); n != 0 {
		t.Fatal("email marked unrelated closed the task")
	}
	f.mail(f.rep, t, address, at.Add(2*time.Hour))
	if n := f.run(t, 1); n != 1 || !e.isDone(t, task) {
		t.Fatal("single contact match was lost without an explicit deal")
	}
}

func TestOneMailCanSettleSeveralTiedTasksOnlyOnce(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"both", "one", "neither", "task edited", "mail subject edited", "mail body edited", "mail file added", "mail archived", "mail hidden", "mail audience narrowed", "mail hidden before the job", "mail held by hand before the job"} {
		t.Run(scenario, func(t *testing.T) {
			e := setupResolve(t)
			if err := storekit.RecordInstallationTx(e.systemCtx(), e.owner, e.ws, clocktest.Now(t)); err != nil {
				t.Fatal(err)
			}
			var stamp string
			store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).WithTieEnqueue(func(_ context.Context, _ pgx.Tx, _ ids.ActivityID, s string) error { stamp = s; return nil }).WithBlobstore(blobstore.NewMemory())
			f := storedAnswerFixture{e: e, store: store}
			f.rep = f.seat(e.rep)
			buyer := e.seedContact(t)
			const address = "buyer@compare.test"
			e.exec(t, `INSERT INTO contact_email (contact_id,email,email_type,source,captured_by) VALUES (@buyer,@address,'work','manual','human:test')`, pgx.StrictNamedArgs{"buyer": buyer, "address": address})
			task := func(title string) commonapi.Activity {
				row, _, err := store.LogActivity(f.rep, LogActivityInput{Kind: "task", Subject: &title, Source: "manual", AssigneeID: new(ids.From[ids.UserKind](e.rep)), Links: []ActivityLinkInput{{EntityType: "contact", EntityID: buyer}}})
				if err != nil {
					t.Fatal(err)
				}
				return row
			}
			first := ids.UUID(task("Send a quote").Id)
			next := task("Send the terms")
			second := ids.UUID(next.Id)
			mail := ids.From[ids.ActivityKind](f.mail(f.rep, t, address, next.CreatedAt.Add(time.Hour)))
			if n, err := store.completeContactTasksAnsweredBy(e.systemCtx(), mail); err != nil || n != 0 || stamp == "" {
				t.Fatalf("completed=%d stamp=%q err=%v", n, stamp, err)
			}
			edit := func(row ids.ActivityID, in UpdateActivityInput) func() error {
				return func() error {
					_, err := store.UpdateActivity(f.rep, row, in)
					return err
				}
			}
			admin := principal.WithActor(e.systemCtx(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep, SeatType: principal.SeatFull, Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"activity": {Read: true, Update: true, Delete: true}, "data_task": {Update: true}}}})
			hide := func() error {
				var thread string
				if err := e.owner.QueryRow(e.systemCtx(), `SELECT thread_key FROM activity WHERE id=@mail`, pgx.StrictNamedArgs{"mail": mail}).Scan(&thread); err != nil {
					return err
				}
				_, err := store.HideMailThread(admin, thread, "Not about the deal")
				return err
			}
			holdByHand := func() error {
				_, err := store.SetAudience(f.rep, mail, SetAudienceInput{Audience: audienceParticipants})
				return err
			}
			before := map[string]func() error{"mail hidden before the job": hide, "mail held by hand before the job": holdByHand}
			edits := map[string]func() error{
				"task edited":         edit(ids.From[ids.ActivityKind](first), UpdateActivityInput{Subject: new("Changed")}),
				"mail subject edited": edit(mail, UpdateActivityInput{Subject: new("Changed")}),
				"mail body edited":    edit(mail, UpdateActivityInput{Body: new("Changed")}),
				"mail file added": func() error {
					_, err := store.UploadAttachment(f.rep, AttachmentInput{EntityType: "activity", EntityID: mail.UUID, Filename: "quote.txt", ContentType: "text/plain", Content: strings.NewReader("Blue: 40")})
					return err
				},
				"mail archived": func() error {
					_, err := store.ArchiveActivity(admin, mail, nil)
					return err
				},
				"mail hidden":            hide,
				"mail audience narrowed": holdByHand,
			}
			prepare, unjudgeable := before[scenario]
			if unjudgeable {
				if err := prepare(); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			judge := func(rows []ComparisonRow) (map[ids.UUID]bool, error) {
				calls++
				if len(rows) != 3 || rows[0].ID != mail.UUID {
					t.Fatal("missing comparison evidence")
				}
				change, changed := edits[scenario]
				if changed {
					if err := change(); err != nil {
						t.Fatal(err)
					}
				}
				return map[ids.UUID]bool{first: scenario != "neither", second: scenario == "both" || changed || unjudgeable}, nil
			}
			for range 2 {
				if err := store.CompareAnswers(e.systemCtx(), mail, stamp, judge); err != nil {
					t.Fatal(err)
				}
			}
			if (calls == 0) != unjudgeable {
				t.Fatalf("the model was asked %d times", calls)
			}
			if e.isDone(t, first) != (scenario == "one" || scenario == "both") || e.isDone(t, second) != (scenario == "both") {
				t.Fatal("unexpected task completion")
			}
		})
	}
}

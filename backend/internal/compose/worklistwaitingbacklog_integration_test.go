// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/correspondence"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/worklistsnap"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// waitingBacklog is who is waiting on three seats, written through the
// activity writer and the owed-verdict writer. cards is each seat's waiting
// cards the list must reach; never is what it must never serve.
type waitingBacklog struct {
	r       reminderEnv
	contact ids.UUID
	cards   map[ids.UUID]map[string]bool
	never   map[string]bool
	// held is the request past the horizon that Rep1 took; its task stays.
	held string
}

// waitsPastTheCap outgrows activities.WaitingScanCap, so Rep1's lane is cut.
const waitsPastTheCap = activities.WaitingScanCap + 5

func seedWaitingBacklog(t *testing.T) waitingBacklog {
	t.Helper()
	r := setupReminders(t)
	w := waitingBacklog{
		r: r, contact: r.e.SeedContact(t, "Dana Buyer", nil),
		cards: map[ids.UUID]map[string]bool{}, never: map[string]bool{},
	}
	// The plain requests are the newest, so the lane's first scan page is all
	// cards and its read is cut. The other cases sit below them.
	plain := func(seat ids.UUID, count int) []ids.UUID {
		return w.plainRequests(t, seat, count)
	}
	rep1 := plain(r.e.Rep1, waitsPastTheCap)
	plain(r.e.Rep2, 10)
	plain(r.e.Rep3, 5)
	// Done on three of Rep1's: the reader's own Done leaves them off.
	var done []activities.WorklistRowRef
	for _, id := range rep1[40:43] {
		done = append(done, activities.WorklistRowRef{Source: string(briefapi.WorklistItemSourceCustomerWaiting), RowID: id.String()})
		w.never[id.String()] = true
		delete(w.cards[r.e.Rep1], id.String())
	}
	if err := r.e.Activities.MarkWorklistRowsDone(w.seat(r.e.Rep1), done); err != nil {
		t.Fatalf("marking waits done: %v", err)
	}
	// One conversation of three requests is one card, its newest.
	for i := range 3 {
		w.mail(t, r.e.Rep1, "dana@buyer.example", fmt.Sprintf("Follow-up %d", i), "fold-thread",
			w.older().Add(-time.Duration(i+1)*time.Hour), true)
	}
	// A sending system's mail leaves unless it asks us something.
	w.mail(t, r.e.Rep1, "bounces@sendgrid.net", "Delivery report", "", w.older().Add(-5*time.Hour), false)
	w.mail(t, r.e.Rep1, "notify@sendgrid.net", "Please confirm your account", "", w.older().Add(-6*time.Hour), true)
	// Unjudged mail with one sender and subject is one card, its newest.
	w.mail(t, r.e.Rep1, "dana@buyer.example", "Price list", "", w.older().Add(-7*time.Hour), false)
	w.mail(t, r.e.Rep1, "dana@buyer.example", "Price list", "price-list-again", w.older().Add(-8*time.Hour), false)
	// Mail captured before the stamp existed carries none; the rule still drops it.
	legacy := w.mail(t, r.e.Rep1, "alerts@sendgrid.net", "Weekly digest", "", w.older().Add(-9*time.Hour), false)
	r.e.WsExec(t, `UPDATE activity SET sender_is_machine = false WHERE id = $1`, legacy)
	// Past the horizon a request leaves, unless a human took it.
	w.mail(t, r.e.Rep1, "dana@buyer.example", "An old question", "", r.now.AddDate(0, 0, -200), true)
	taken := w.mail(t, r.e.Rep1, "dana@buyer.example", "An old request Rep1 took", "", r.now.AddDate(0, 0, -201), true)
	w.takeRequest(t, taken)
	w.expectFold(t)
	return w
}

// plainRequests logs count confirmed requests to seat, each twenty minutes older
// than the last, and answers their ids newest first. The first goes through the
// mail and owed-verdict writers. The rest copy its rows, with their own subject,
// thread and time.
func (w *waitingBacklog) plainRequests(t *testing.T, seat ids.UUID, count int) []ids.UUID {
	t.Helper()
	r := w.r
	first := w.mail(t, seat, "dana@buyer.example", "Question 0", "", r.now.Add(-20*time.Minute), true)
	copies := r.e.CloneActivity(t, ids.From[ids.ActivityKind](first), count-1, map[string]string{
		"source_id":    "r.source_id || '-' || n.ord",
		"identity_key": "r.identity_key || '-' || n.ord",
	})
	subjects, threads, times := []string{}, []string{}, []time.Time{}
	for i, id := range copies {
		subject := fmt.Sprintf("Question %d", i+1)
		subjects, threads = append(subjects, subject), append(threads, "thread-"+subject+"-"+seat.String())
		times = append(times, r.now.Add(-time.Duration(i+2)*20*time.Minute))
		w.cards[seat][id.String()] = true
	}
	r.e.WsExec(t, `UPDATE activity a SET subject = v.subject, thread_key = v.thread, occurred_at = v.at
		FROM unnest($1::uuid[], $2::text[], $3::text[], $4::timestamptz[]) AS v(id, subject, thread, at) WHERE a.id = v.id`,
		copies, subjects, threads, times)
	return append([]ids.UUID{first}, copies...)
}

// older is where the cases below the plain requests start.
func (w *waitingBacklog) older() time.Time { return w.r.now.AddDate(0, 0, -5) }

// mail logs one inbound mail to seat, filed under the contact. A request is
// confirmed by the owed-verdict writer; thread "" gives the mail its own.
// cards learns which mails the fold keeps, by the rule the test states.
func (w *waitingBacklog) mail(t *testing.T, seat ids.UUID, from, subject, thread string, at time.Time, asks bool) ids.UUID {
	t.Helper()
	inbound := "inbound"
	if thread == "" {
		thread = "thread-" + subject + "-" + seat.String()
	}
	to := w.r.e.WsScalar(t, `SELECT lower(email) FROM app_user WHERE id = $1`, seat)
	row, _, err := w.r.e.Activities.LogActivity(w.r.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &inbound, OccurredAt: &at, Source: "manual",
		ThreadKey: thread, CounterpartyEmail: from, EmailFrom: from, EmailTo: []string{to},
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: w.contact}},
	})
	if err != nil {
		t.Fatalf("logging %q: %v", subject, err)
	}
	id := ids.UUID(row.Id)
	if asks {
		integration.ConfirmWaitingRequest(t, w.r.e, id, at)
	}
	if w.cards[seat] == nil {
		w.cards[seat] = map[string]bool{}
	}
	w.cards[seat][id.String()] = true
	return id
}

func (w *waitingBacklog) seat(user ids.UUID) context.Context {
	return w.r.e.As(user, []ids.UUID{w.r.e.Team1}, integration.AdminPerms)
}

// takeRequest has Rep1 take an old request as their own task, due yesterday.
func (w *waitingBacklog) takeRequest(t *testing.T, request ids.UUID) {
	t.Helper()
	due := w.r.now.AddDate(0, 0, -1)
	row, _, err := w.r.e.Activities.LogActivity(w.seat(w.r.e.Rep1), activities.LogActivityInput{
		Kind: "task", Source: "manual", RequestActivityID: &request, DueAt: &due,
	})
	if err != nil {
		t.Fatalf("taking the request: %v", err)
	}
	w.held = ids.UUID(row.Id).String()
}

// expectFold names what the queue drops of Rep1's mail. That is the two earlier
// requests of a conversation, the older mail on one subject, two sending
// systems' mails and both requests past the horizon. A fixture that stops
// reaching a rule fails here rather than passing the walk below.
func (w *waitingBacklog) expectFold(t *testing.T) {
	t.Helper()
	rep1 := w.cards[w.r.e.Rep1]
	dropped := 0
	for id := range rep1 {
		var mail struct {
			Subject string    `json:"s"`
			Thread  string    `json:"t"`
			At      time.Time `json:"a"`
		}
		encoded := w.r.e.WsScalar(t, `SELECT json_build_object('s', subject, 't', thread_key, 'a', occurred_at)::text
			FROM activity WHERE id = $1`, ids.MustParse(id))
		if err := json.Unmarshal([]byte(encoded), &mail); err != nil {
			t.Fatal(err)
		}
		earlier := mail.Thread == "fold-thread" && mail.At.Before(w.older().Add(-90*time.Minute)) ||
			mail.Thread == "price-list-again"
		switch mail.Subject {
		case "Delivery report", "Weekly digest", "An old question", "An old request Rep1 took":
			earlier = true
		}
		if earlier {
			delete(rep1, id)
			w.never[id] = true
			dropped++
		}
	}
	if dropped != 7 {
		t.Fatalf("the fixture names %d mails the queue drops, want 7", dropped)
	}
}

// servedRow is one row the walk served, with its place in the tail's order.
type servedRow struct {
	id     string
	source briefapi.WorklistItemSource
	at     *time.Time
	move   *commonapi.WorklistMove
}

// walkWorklist follows next_cursor to the end. It answers every row served,
// the first page, and the rows the first page froze as the ranked top.
func walkWorklist(
	ctx context.Context, t *testing.T, r reminderEnv, scope string, owner ids.UUID,
) ([]servedRow, briefapi.Worklist, map[string]bool) {
	t.Helper()
	svc := newAttentionServiceCapped(r.e.Pool, approvals.NewService(r.e.DB()), func() time.Time { return r.now }, laneScanCaps{slipping: riskSweepForTest})
	var served []servedRow
	var first briefapi.Worklist
	frozen := map[string]bool{}
	cursor := ""
	for page := 0; ; page++ {
		if page > 60 {
			t.Fatalf("%s: the walk did not end in 60 pages", scope)
		}
		day, err := svc.Worklist(ctx, scope, "", owner, 25, cursor)
		if err != nil {
			t.Fatalf("%s page %d: %v", scope, page, err)
		}
		for _, row := range day.Queue {
			at := row.DueAt
			if row.Source == briefapi.WorklistItemSourceCustomerWaiting {
				at = row.OccurredAt
			}
			served = append(served, servedRow{id: row.Id, source: row.Source, at: at, move: row.Move})
		}
		if page == 0 {
			first = day
			if day.NextCursor != nil {
				frozen = frozenTop(t, r.e, *day.NextCursor)
			}
		}
		if day.NextCursor == nil {
			return served, first, frozen
		}
		cursor = *day.NextCursor
	}
}

// frozenTop reads the ranked rows a first page froze, from the walk its
// cursor names.
func frozenTop(t *testing.T, e *integration.Env, token string) map[string]bool {
	t.Helper()
	// storekit.EncodeSigned appends a dot and a MAC to the opaque body. The
	// server checks the MAC, so this reads only the body.
	body, _, signed := strings.Cut(token, ".")
	if !signed {
		t.Fatalf("the worklist cursor %q carries no signature", token)
	}
	cursor, err := storekit.DecodeOpaque[struct {
		Snapshot ids.UUID `json:"s"`
	}](body)
	if err != nil {
		t.Fatal(err)
	}
	var rows []worklistsnap.Row
	encoded := e.WsScalar(t, `SELECT rows::text FROM worklist_snapshot WHERE id = $1`, cursor.Snapshot)
	if err := json.Unmarshal([]byte(encoded), &rows); err != nil {
		t.Fatal(err)
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.RowID] = true
	}
	return out
}

// placedBefore orders two served rows as the tail merges them.
func placedBefore(a, b servedRow) bool {
	switch {
	case a.at == nil || b.at == nil:
		return b.at == nil && a.at != nil
	case !a.at.Equal(*b.at):
		return a.at.Before(*b.at)
	}
	return a.source < b.source
}

// assertCardsReached holds that a walk to the end reached each of the scope's
// waiting cards once, and nothing the queue drops. The lane's scan was cut and
// no count fits the first page, so the category is a floor.
func (w *waitingBacklog) assertCardsReached(t *testing.T, scope string, served []servedRow, first briefapi.Worklist, cards map[string]bool) {
	t.Helper()
	seen := map[string]bool{}
	waited := 0
	for _, row := range served {
		if seen[row.id] {
			t.Fatalf("%s %s was served twice", row.source, row.id)
		}
		seen[row.id] = true
		if w.never[row.id] {
			t.Errorf("%s was served, and the queue drops it", row.id)
		}
		if row.source == briefapi.WorklistItemSourceCustomerWaiting {
			waited++
		}
	}
	for id := range cards {
		if !seen[id] {
			t.Errorf("waiting card %s was never reached", id)
		}
	}
	if total, stated := totalOf(first, "customer_waiting"); stated || waited != len(cards) {
		t.Errorf("customer_waiting: total %d (stated %v), walked %d, want a floor and %d", total, stated, waited, len(cards))
	}
	if scope == "mine" && !seen[w.held] {
		t.Error("the task Rep1 took for an old request was never reached")
	}
}

// assertTailOrder holds that every row past the ranked top comes after all of
// it, in the tail's order, and that both sources reach the tail.
func assertTailOrder(t *testing.T, served []servedRow, frozen map[string]bool) {
	t.Helper()
	start := 0
	for i, row := range served {
		if frozen[row.id] {
			start = i + 1
		}
	}
	tail := served[start:]
	sources := map[briefapi.WorklistItemSource]bool{}
	for i, row := range tail {
		if frozen[row.id] {
			t.Fatalf("ranked row %s came after the tail began", row.id)
		}
		sources[row.source] = true
		if i > 0 && placedBefore(row, tail[i-1]) {
			t.Fatalf("tail row %d (%s %v) came after %s %v, out of the shared order", i, row.source, row.at, tail[i-1].source, tail[i-1].at)
		}
	}
	if !sources[briefapi.WorklistItemSourceTask] || !sources[briefapi.WorklistItemSourceCustomerWaiting] {
		t.Errorf("the tail merged %v, want tasks and waiting cards both", sources)
	}
}

// assertTailIsTheFold holds that the tail's cards are the lane's own fold over
// every row the scan reads. "Who is waiting" has one answer, whichever side
// draws it.
func (w *waitingBacklog) assertTailIsTheFold(t *testing.T) {
	r := w.r
	ctx := w.seat(r.e.Rep1)
	seam := correspondence.Waiting{Activities: activities.NewStore(r.e.DB())}
	owner := r.e.Rep1
	narrow := attention.WaitingFor{Owner: &owner}
	var scanned []activities.WaitingReply
	var before activities.WaitingPosition
	for {
		rows, err := seam.Activities.WaitingRepliesNarrowedBefore(ctx, r.now, before, correspondence.WaitingNarrow(narrow))
		if err != nil {
			t.Fatal(err)
		}
		scanned = append(scanned, rows...)
		if len(rows) < activities.WaitingScanCap {
			break
		}
		last := rows[len(rows)-1]
		before = activities.WaitingPosition{At: last.OccurredAt, ID: last.ActivityID}
	}
	folded := map[ids.UUID]bool{}
	for _, row := range correspondence.KeepWaitingCustomers(scanned) {
		folded[row.ActivityID] = true
	}
	tailed := map[ids.UUID]bool{}
	for after := ""; ; {
		read, err := seam.WaitingAfter(ctx, r.now, narrow, after, 7)
		if err != nil {
			t.Fatal(err)
		}
		for _, card := range read.Cards {
			tailed[card.Row.ActivityID] = true
		}
		if !read.More {
			break
		}
		after = read.Through
	}
	if len(tailed) != len(folded) || len(tailed) != len(w.cards[r.e.Rep1]) {
		t.Fatalf("the tail draws %d cards, the lane's fold of the whole scan %d, the fixture names %d",
			len(tailed), len(folded), len(w.cards[r.e.Rep1]))
	}
	for id := range folded {
		if !tailed[id] {
			t.Errorf("the lane's card %s is not one the tail draws", id)
		}
	}
}

// A message the reader may not read is never judged by the tail. No position
// the tail hands out names it, and the cards are the lane's fold of the rest.
func TestNoTailPositionNamesAMessageTheReaderCannotRead(t *testing.T) {
	t.Parallel()
	r := setupReminders(t)
	w := waitingBacklog{
		r: r, contact: r.e.SeedContact(t, "Dana Buyer", nil),
		cards: map[ids.UUID]map[string]bool{}, never: map[string]bool{},
	}
	var hidden ids.UUID
	for i := range 6 {
		id := w.mail(t, r.e.Rep2, "dana@buyer.example", fmt.Sprintf("Question %d", i), "", r.now.Add(-time.Duration(6-i)*time.Hour), true)
		if i == 3 {
			hidden = id
		}
	}
	r.e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, hidden)
	var hiddenAt time.Time
	if err := json.Unmarshal([]byte(`"`+r.e.WsScalar(t, `SELECT to_json(occurred_at)#>>'{}' FROM activity WHERE id = $1`, hidden)+`"`), &hiddenAt); err != nil {
		t.Fatal(err)
	}
	ctx := r.e.As(r.e.Rep1, []ids.UUID{r.e.Team1}, integration.AdminPerms)
	seam := correspondence.Waiting{Activities: activities.NewStore(r.e.DB())}
	narrow := attention.WaitingFor{Team: true, Seats: []ids.UUID{r.e.Rep1, r.e.Rep2}}
	scanned, err := seam.Activities.WaitingRepliesNarrowedBefore(ctx, r.now, activities.WaitingPosition{}, correspondence.WaitingNarrow(narrow))
	if err != nil {
		t.Fatal(err)
	}
	tailed := 0
	for after := ""; ; {
		read, err := seam.WaitingAfter(ctx, r.now, narrow, after, 1)
		if err != nil {
			t.Fatal(err)
		}
		positions := []string{read.Through}
		for _, card := range read.Cards {
			positions = append(positions, card.After)
			tailed++
		}
		for _, token := range positions {
			if token == "" {
				continue
			}
			at, err := storekit.DecodeOpaque[activities.WaitingPosition](token)
			if err != nil {
				t.Fatal(err)
			}
			if at.ID == hidden || at.At.Equal(hiddenAt) {
				t.Fatalf("a tail position names the message the reader may not read: %+v", at)
			}
		}
		if !read.More {
			break
		}
		after = read.Through
	}
	if folded := len(correspondence.KeepWaitingCustomers(scanned)); tailed != folded || tailed != 5 {
		t.Errorf("the tail drew %d cards, the lane's fold %d, want the 5 the reader may read", tailed, folded)
	}
}

// generatedDateTask has the lead writer file Rep1 a task about a refused lead,
// with the creation-time due date older writers stored. The task keyset reads
// that as no date, so the tail must place it after every dated task.
func generatedDateTask(t *testing.T, r reminderEnv) string {
	t.Helper()
	owner := ids.From[ids.UserKind](r.e.Rep1)
	if _, err := r.e.Contacts.CreateContact(r.e.Admin(), contacts.CreateContactInput{
		FullName: "Mara Held", Source: "manual", OwnerID: &owner,
		Emails: []contacts.ContactEmailInput{{Email: "mara@customer.example", EmailType: "work", IsPrimary: true}},
	}); err != nil {
		t.Fatalf("creating the contact: %v", err)
	}
	leads := r.e.Contacts.WithLeadArrivals(newLeadWorkTasks(InstallationDB(r.e.Pool), slog.Default()))
	in := contacts.CreateLeadInput{FullName: new("Mara H."), Email: new("mara@customer.example"), Source: "web_form"}
	if _, _, err := leads.CreateLead(r.e.Admin(), in); err == nil {
		t.Fatal("a lead for a contact's address was created")
	}
	id := r.e.WsScalar(t, `SELECT id::text FROM activity WHERE kind = 'task' AND source_system = $1 AND assignee_id = $2`,
		provenance.LeadForContactSource, r.e.Rep1)
	// An older writer stamped the task's creation time as its due date. Placed
	// among the dated tasks, so a merge reading the stored date would misorder it.
	r.e.WsExec(t, `UPDATE activity SET occurred_at = $2, due_at = $2 WHERE id = $1`, ids.MustParse(id), r.now.Add(-30*time.Hour))
	return id
}

// assertLastTask holds that the task with an undated keyset came after every
// other task the walk served, and once.
func assertLastTask(t *testing.T, served []servedRow, id string) {
	t.Helper()
	last := ""
	for _, row := range served {
		if row.source == briefapi.WorklistItemSourceTask {
			last = row.id
		}
	}
	if last != id {
		t.Errorf("the walk's last task is %s, want the undated generated task %s", last, id)
	}
}

// assertDoneTakesACardOff holds that Done on a waiting card past the lane's
// scan succeeds, the card leaves the reader's next walk, and a second Done succeeds. The Done check
// finds it through the tail's own cards, on a walk of its own, so it runs alone.
func (w *waitingBacklog) assertDoneTakesACardOff(t *testing.T) {
	r := w.r
	ctx := w.seat(r.e.Rep1)
	served, _, frozen := walkWorklist(ctx, t, r, "mine", ids.Nil)
	card := ""
	for _, row := range served {
		if row.source == briefapi.WorklistItemSourceCustomerWaiting && !frozen[row.id] {
			card = row.id
		}
	}
	if card == "" {
		t.Fatal("no waiting card was served below the ranked top, so this proves nothing")
	}
	svc := newAttentionService(r.e.Pool, approvals.NewService(r.e.DB()), func() time.Time { return r.now })
	if err := svc.MarkRowsDone(ctx, []attention.RowRef{{Source: string(briefapi.WorklistItemSourceCustomerWaiting), RowID: card}}); err != nil {
		t.Fatalf("Done on a waiting card below the ranked top: %v", err)
	}
	again, _, _ := walkWorklist(ctx, t, r, "mine", ids.Nil)
	for _, row := range again {
		if row.id == card {
			t.Fatal("the card marked done was served again")
		}
	}
	// A second tab still draws the card. Its Done finds the card off the list
	// already, which is what it asked for.
	if err := svc.MarkRowsDone(ctx, []attention.RowRef{{Source: string(briefapi.WorklistItemSourceCustomerWaiting), RowID: card}}); err != nil {
		t.Fatalf("a second Done on the waiting card answered %v, want success", err)
	}
}

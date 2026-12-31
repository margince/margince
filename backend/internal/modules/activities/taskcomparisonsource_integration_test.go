// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// quotedTie is two mails of a buyer's thread, the promise and the request of the rep's made from them, and the reply that fits both.
type quotedTie struct {
	storedAnswerFixture
	thread, stamp string
	reply         ids.ActivityID
	// sources[i] is the mail that tasks[i] quotes.
	sources []ids.ActivityID
	tasks   []ids.UUID
}

const (
	quotingBuyer  = "buyer@quoted.test"
	quotedPromise = "the-quote"
)

func setupQuotedTie(t *testing.T) *quotedTie {
	t.Helper()
	e := setupResolve(t)
	if err := storekit.RecordInstallationTx(e.systemCtx(), e.owner, e.ws, clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}
	q := &quotedTie{thread: "thread-" + ids.NewV7().String()}
	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).WithTieEnqueue(func(_ context.Context, _ pgx.Tx, _ ids.ActivityID, stamp string) error {
		q.stamp = stamp
		return nil
	})
	q.storedAnswerFixture = storedAnswerFixture{e: e, store: store}
	q.rep = q.seat(e.rep)
	buyer := e.seedContact(t)
	e.exec(t, `INSERT INTO contact_email (contact_id,email,email_type,source,captured_by) VALUES (@buyer,@address,'work','manual','human:test')`, pgx.StrictNamedArgs{"buyer": buyer, "address": quotingBuyer})
	links := []ActivityLinkInput{{EntityType: "contact", EntityID: buyer}}
	for _, title := range []string{"Send a quote", "Send the terms"} {
		quote := title + ", our budget is 40000."
		source := q.log(t, LogActivityInput{Kind: "email", Subject: new("Budget"), Body: &quote, Direction: new("inbound"), EmailFrom: quotingBuyer, EmailTo: []string{"rep@resolve.test"}, ThreadKey: q.thread, Links: links})
		task := q.log(t, LogActivityInput{Kind: "task", Subject: &title, Body: &quote, AssigneeID: new(ids.From[ids.UserKind](e.rep)), SourceActivityID: &source.UUID, Links: links})
		q.sources, q.tasks = append(q.sources, source), append(q.tasks, task.UUID)
	}
	e.exec(t, `UPDATE activity SET source_system=$2, source_id=$3 WHERE id=$1`, q.tasks[0], CommitmentTaskSource, quotedPromise)
	e.exec(t, `UPDATE activity SET source_system=$2, source_id=$3 WHERE id=$1`, q.tasks[1], EmailRequestTaskSource, q.sources[1].String())
	return q
}

func (q *quotedTie) log(t *testing.T, in LogActivityInput) ids.ActivityID {
	t.Helper()
	in.Source = "manual"
	row, _, err := q.store.LogActivity(q.rep, in)
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(row.Id))
}

// answer sends the reply and queues its comparison with the two tasks.
func (q *quotedTie) answer(t *testing.T) {
	t.Helper()
	q.reply = q.log(t, LogActivityInput{Kind: "email", Subject: new("Re: Budget"), Body: new("Here is the quote."), Direction: new("outbound"), OccurredAt: new(clocktest.Now(t).Add(time.Hour)), EmailFrom: "rep@resolve.test", EmailTo: []string{quotingBuyer}, ThreadKey: q.thread, CounterpartyOutboundAttested: true})
	if n, err := q.store.completeContactTasksAnsweredBy(q.e.systemCtx(), q.reply); err != nil || n != 0 || q.stamp == "" {
		t.Fatalf("completed=%d stamp=%q err=%v, want a queued comparison", n, q.stamp, err)
	}
}

// compare answers how often the model was asked. during runs inside that call.
func (q *quotedTie) compare(during func()) (int, error) {
	calls := 0
	err := q.store.CompareAnswers(q.e.systemCtx(), q.reply, q.stamp, func([]ComparisonRow) (map[ids.UUID]bool, error) {
		calls++
		during()
		return map[ids.UUID]bool{q.tasks[0]: true}, nil
	})
	return calls, err
}

func (q *quotedTie) seatID(t *testing.T) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	q.e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Colleague')`, id, id.String()+"@resolve.test")
	return id
}

func (q *quotedTie) admin(t *testing.T) context.Context {
	t.Helper()
	id := q.seatID(t)
	return principal.WithActor(q.e.systemCtx(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + id.String(), UserID: id, SeatType: principal.SeatFull, Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"activity": {Read: true, Update: true, Delete: true}, "data_task": {Update: true}}}})
}

// hideThread is an admin's hide, which a later reply of the rep's does not take over.
func (q *quotedTie) hideThread(t *testing.T) {
	t.Helper()
	if _, err := q.store.HideMailThread(q.admin(t), q.thread, "Not about the deal"); err != nil {
		t.Fatal(err)
	}
}

func (q *quotedTie) holdFirstSource(t *testing.T) {
	t.Helper()
	if _, err := q.store.SetAudience(q.rep, q.sources[0], SetAudienceInput{Audience: audienceParticipants}); err != nil {
		t.Fatal(err)
	}
}

// holdRenewal rewords the first task's promise from a later mail, and holds that mail alone.
func (q *quotedTie) holdRenewal(t *testing.T) {
	t.Helper()
	renewal := q.log(t, LogActivityInput{Kind: "email", Subject: new("Budget"), Body: new("Our budget is now 50000."), Direction: new("inbound"), EmailFrom: quotingBuyer, EmailTo: []string{"rep@resolve.test"}, ThreadKey: q.thread})
	decision := commonapi.CommitmentAdmission{
		Locator: quotedPromise, Summary: "Send a quote", SourceQuote: "Send a quote", Outcome: string(CommitmentCurrent), CurrentWork: true,
		RuleVersion: "test", EvidenceIds: []commonapi.Id{}, EvaluatedAt: clocktest.Now(t), RenewedBy: new(commonapi.Id(renewal.UUID)), RenewedAt: new(clocktest.Now(t)),
	}
	if err := database.WithTx(q.rep, q.e.pool, func(tx pgx.Tx) error {
		return RecordCommitmentAdmissionTx(q.rep, tx, q.sources[0], decision)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.store.SetAudience(q.rep, renewal, SetAudienceInput{Audience: audienceParticipants}); err != nil {
		t.Fatal(err)
	}
}

// archiveRequest archives the mail behind the second task, a captured request that stays open.
func (q *quotedTie) archiveRequest(t *testing.T) {
	t.Helper()
	if _, err := q.store.ArchiveActivity(q.admin(t), q.sources[1], nil); err != nil {
		t.Fatal(err)
	}
}

// restrictFirstSource copies a contact under a restriction of processing on that mail, never on the reply.
func (q *quotedTie) restrictFirstSource(t *testing.T) {
	t.Helper()
	copied := q.e.seedContact(t)
	q.e.exec(t, `INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'cc')`, q.sources[0], copied)
	q.e.exec(t, `INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
		VALUES ($1, 'processing_restriction', 'manual', 'human:test', 'subject')`, copied)
}

func TestTasksAreComparedOnlyWhenAModelMayReadTheirSourceMail(t *testing.T) {
	t.Parallel()
	nothing := func(*quotedTie, *testing.T) {}
	for name, c := range map[string]struct {
		beforeReply, beforeModel, duringModel func(*quotedTie, *testing.T)
		calls                                 int
		completes                             bool
	}{
		"both sources are readable":               {nothing, nothing, nothing, 1, true},
		"the thread was hidden before the reply":  {(*quotedTie).hideThread, nothing, nothing, 0, false},
		"one source is held by hand":              {nothing, (*quotedTie).holdFirstSource, nothing, 0, false},
		"a restricted contact is on one source":   {nothing, (*quotedTie).restrictFirstSource, nothing, 0, false},
		"the mail that renewed a promise is held": {(*quotedTie).holdRenewal, nothing, nothing, 0, false},
		"the mail behind a request is archived":   {nothing, (*quotedTie).archiveRequest, nothing, 0, false},
		"one source is held during the call":      {nothing, nothing, (*quotedTie).holdFirstSource, 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			q := setupQuotedTie(t)
			c.beforeReply(q, t)
			q.answer(t)
			c.beforeModel(q, t)
			calls, err := q.compare(func() { c.duringModel(q, t) })
			if err != nil || calls != c.calls {
				t.Fatalf("the model was asked %d times, err=%v, want %d", calls, err, c.calls)
			}
			if q.e.isDone(t, q.tasks[0]) != c.completes || q.e.isDone(t, q.tasks[1]) {
				t.Fatal("unexpected task completion")
			}
		})
	}
}

// The reply is the rep's own shared mail, so only the quoted mail waits for its verdict.
func TestAComparisonWaitsForTheVerdictOnASourceMail(t *testing.T) {
	t.Parallel()
	q := setupQuotedTie(t)
	colleague := q.seatID(t)
	q.e.exec(t, `INSERT INTO capture_import (activity_id, user_id, posture_at_import, verdict_status) VALUES ($1, $2, 'classified', 'pending')`, q.sources[0], colleague)
	q.e.exec(t, `INSERT INTO capture_thread_verdict (thread_key, user_id, status) VALUES ($1, $2, 'pending')`, q.thread, colleague)
	q.settleAudience(t)
	q.answer(t)
	q.e.exec(t, `INSERT INTO capture_import (activity_id, user_id, posture_at_import) VALUES ($1, $2, 'shared')`, q.reply, q.e.rep)
	if calls, err := q.compare(func() {}); !errors.Is(err, ErrThreadVerdictPending) || calls != 0 {
		t.Fatalf("calls=%d err=%v, want a wait before any model call", calls, err)
	}

	q.e.exec(t, `UPDATE capture_thread_verdict SET status='cleared' WHERE thread_key=$1`, q.thread)
	q.e.exec(t, `UPDATE capture_import SET verdict_status='cleared' WHERE activity_id=$1`, q.sources[0])
	q.settleAudience(t)
	if calls, err := q.compare(func() {}); err != nil || calls != 1 || !q.e.isDone(t, q.tasks[0]) {
		t.Fatalf("calls=%d err=%v, want the cleared thread compared", calls, err)
	}
}

func (q *quotedTie) settleAudience(t *testing.T) {
	t.Helper()
	system := q.e.systemCtx()
	if err := database.WithTx(system, q.e.pool, func(tx pgx.Tx) error { return RecomputeAudienceTx(system, tx, q.sources[0]) }); err != nil {
		t.Fatal(err)
	}
}

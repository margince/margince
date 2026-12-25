// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package leadwork

// What a call's answer follows after the lead read it. The call can be restored,
// moved in time or filed on another lead, and its lead can be merged or closed.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/qualifytasks"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// noLinksRestore restores an activity that sits on no list and has no tag.
var noLinksRestore = storekit.RestoreWith{
	Erased: func(context.Context, pgx.Tx, ids.UUID) (bool, error) { return false, nil },
	Links: storekit.LinkRestore{
		Membership: func(context.Context, pgx.Tx, string, ids.UUID, storekit.ListMembership) (bool, error) {
			return false, nil
		},
		Tag: func(context.Context, pgx.Tx, string, ids.UUID, storekit.TagAssignment) (bool, error) {
			return false, nil
		},
	},
}

func (d *callDesk) restore(t *testing.T, call ids.ActivityID) {
	t.Helper()
	if err := database.WithTx(d.rep, d.e.Pool, func(tx pgx.Tx) error {
		_, err := d.e.Activities.RestoreActivityTx(d.rep, tx, call, nil, noLinksRestore)
		return err
	}); err != nil {
		t.Fatalf("undo the deletion: %v", err)
	}
}

func (d *callDesk) refile(t *testing.T, call ids.ActivityID, lead ids.UUID, replace bool) {
	t.Helper()
	if _, err := d.e.Activities.RelinkActivity(d.rep, call, activities.RelinkActivityInput{
		EntityType: "lead", EntityID: lead, ReplaceExistingOfType: replace,
	}); err != nil {
		t.Fatalf("file the call on another lead: %v", err)
	}
}

// markContacted moves the lead by hand and returns the reply that recorded.
func (d *callDesk) markContacted(t *testing.T, lead ids.UUID) time.Time {
	t.Helper()
	d.place(t, lead, "contacted")
	var marked time.Time
	if err := d.owner.QueryRow(context.Background(), `SELECT first_response_at FROM lead WHERE id = $1`, lead).Scan(&marked); err != nil {
		t.Fatal(err)
	}
	return marked
}

func (d *callDesk) place(t *testing.T, lead ids.UUID, status string) {
	t.Helper()
	if _, err := d.e.Contacts.UpdateLead(d.rep, ids.From[ids.LeadKind](lead), contacts.UpdateLeadInput{Status: &status}); err != nil {
		t.Fatal(err)
	}
}

func (d *callDesk) createdAt(t *testing.T, lead ids.UUID, at time.Time) {
	t.Helper()
	if _, err := d.owner.Exec(context.Background(), `UPDATE lead SET created_at = $2 WHERE id = $1`, lead, at); err != nil {
		t.Fatal(err)
	}
}

func TestARestoredCallAnswersItsLeadAgain(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at := d.now.Add(-time.Hour)
	lead := d.newLead(t)
	call := d.logCall(d.rep, t, lead, "reached", at)
	d.deliver(t, call)
	d.remove(t, call)
	d.deliver(t, call)
	d.requireLead(t, "deleted", lead, nil, "contacted")
	d.restore(t, call)
	d.deliver(t, call)
	d.requireLead(t, "deletion undone", lead, &at, "contacted")
}

func TestARefiledCallTakesItsAnswerAlong(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at := d.now.Add(-time.Hour)

	wrong, right := d.newLead(t), d.newLead(t)
	call := d.logCall(d.rep, t, wrong, "reached", at)
	d.deliver(t, call)
	d.refile(t, call, right, true)
	d.deliver(t, call)
	d.requireLead(t, "the lead it was moved from", wrong, nil, "contacted")
	d.requireLead(t, "the lead it was moved to", right, &at, "contacted")

	first, also := d.newLead(t), d.newLead(t)
	shared := d.logCall(d.rep, t, first, "reached", at)
	d.deliver(t, shared)
	d.refile(t, shared, also, false)
	d.deliver(t, shared)
	d.requireLead(t, "a call filed on a second lead too", first, &at, "contacted")
	d.requireLead(t, "the second lead", also, &at, "contacted")
}

func TestAMergedLeadStillFollowsItsCall(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	younger := d.now.AddDate(0, 0, -2)
	for name, undo := range map[string]func(ids.ActivityID){
		"deleted": func(call ids.ActivityID) { d.remove(t, call) },
		"corrected": func(call ids.ActivityID) {
			d.correct(t, call, activities.UpdateActivityInput{CallOutcome: new("voicemail")})
		},
	} {
		merged, survivor := d.newLead(t), d.newLead(t)
		d.createdAt(t, merged, younger)
		// The call predates the younger lead, so its stamp is that lead's creation.
		call := d.logCall(d.rep, t, merged, "reached", younger.Add(-12*time.Hour))
		d.deliver(t, call)
		d.requireLead(t, name+", before the merge", merged, &younger, "contacted")
		if _, err := d.e.Contacts.MergeLead(d.e.Admin(), ids.From[ids.LeadKind](merged), ids.From[ids.LeadKind](survivor)); err != nil {
			t.Fatal(err)
		}
		undo(call)
		d.deliver(t, call)
		var at *time.Time
		if err := d.owner.QueryRow(context.Background(), `SELECT first_response_at FROM lead WHERE id = $1`, survivor).Scan(&at); err != nil {
			t.Fatal(err)
		}
		if at != nil {
			t.Errorf("%s after a merge: first reply = %v, want none", name, at)
		}
	}
}

func TestAnEarlierCallGivesBackAReplyAColleagueMarked(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	early := d.now.Add(-5 * time.Hour)

	kept := d.newLead(t)
	marked := d.markContacted(t, kept)
	call := d.logCall(d.rep, t, kept, "reached", early)
	d.deliver(t, call)
	d.requireLead(t, "an earlier call", kept, &early, "contacted")
	d.correct(t, call, activities.UpdateActivityInput{CallOutcome: new("voicemail")})
	d.deliver(t, call)
	d.requireLead(t, "the earlier call corrected", kept, &marked, "contacted")
	d.place(t, kept, "new")
	d.requireLead(t, "the mark taken back by hand", kept, nil, "new")

	withdrawn := d.newLead(t)
	d.markContacted(t, withdrawn)
	call = d.logCall(d.rep, t, withdrawn, "reached", early)
	d.deliver(t, call)
	d.place(t, withdrawn, "new")
	d.remove(t, call)
	d.deliver(t, call)
	d.requireLead(t, "a colleague moved it back to New first", withdrawn, nil, "new")
}

func TestAClosedLeadDoesNotStopACallsCorrection(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at := d.now.Add(-time.Hour)
	for name, undo := range map[string]func(ids.ActivityID){
		"deleted": func(call ids.ActivityID) { d.remove(t, call) },
		"corrected": func(call ids.ActivityID) {
			d.correct(t, call, activities.UpdateActivityInput{CallOutcome: new("voicemail")})
		},
		"moved in outcome": func(call ids.ActivityID) {
			d.correct(t, call, activities.UpdateActivityInput{CallOutcome: new("put_through")})
		},
	} {
		closed, open := d.newLead(t), d.newLead(t)
		call := d.logCall(d.rep, t, closed, "reached", at)
		d.refile(t, call, open, false)
		d.deliver(t, call)
		if _, err := d.owner.Exec(context.Background(), `UPDATE lead SET status = 'disqualified', archived_at = now() WHERE id = $1`, closed); err != nil {
			t.Fatal(err)
		}
		undo(call)
		d.deliver(t, call)
		want := &at
		if name != "moved in outcome" {
			want = nil
		}
		d.requireLead(t, name+": the open lead", open, want, "contacted")
		d.requireLead(t, name+": the closed lead", closed, &at, "disqualified")
	}
}

func TestACallMovedInTimeMovesTheFirstReply(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at, later, earlier := d.now.Add(-3*time.Hour), d.now.Add(-time.Hour), d.now.Add(-6*time.Hour)
	lead := d.newLead(t)
	call := d.logCall(d.rep, t, lead, "reached", at)
	d.deliver(t, call)
	for _, to := range []time.Time{later, earlier} {
		d.correct(t, call, activities.UpdateActivityInput{OccurredAt: &to})
		d.deliver(t, call)
		d.requireLead(t, "moved from "+at.String(), lead, &to, "contacted")
	}
}

// whileHeld runs work against a lead another transaction holds. Once work waits
// for that lead, the transaction makes its change and commits.
func (d *callDesk) whileHeld(t *testing.T, lead ids.UUID, change func(context.Context, pgx.Tx) error, work func()) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.ConnectConfig(ctx, d.owner.Config())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM lead WHERE id = $1 FOR UPDATE`, lead); err != nil {
		t.Fatal(err)
	}
	var holder int32
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holder); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); work() }()
	testdb.AwaitQueuedBehind(t, conn, holder, 1, done, "the handler")
	if err := change(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-done
}

func TestACallCorrectedWhileItIsReadLeavesNoAnswer(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	lead := d.newLead(t)
	call := d.logCall(d.rep, t, lead, "reached", d.now.Add(-time.Hour))
	d.whileHeld(t, lead, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE activity SET call_outcome = 'voicemail' WHERE id = $1`, call)
		return err
	}, func() { d.deliver(t, call) })
	d.requireLead(t, "corrected meanwhile", lead, nil, "contacted")
}

func TestTheLoggedCallsTaskLeavesALeadAColleagueJustPutBack(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	lead := d.newLead(t)
	d.logCall(d.rep, t, lead, "voicemail", d.now.Add(-time.Hour))
	d.whileHeld(t, lead, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE lead SET status = 'new', status_set_by = 'human' WHERE id = $1`, lead)
		return err
	}, func() {
		d.e.RunDataTask(d.system, t, qualifytasks.LoggedCallsDataTask(func() time.Time { return d.now }))
	})
	d.requireLead(t, "put back to New meanwhile", lead, nil, "new")
}

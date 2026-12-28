// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/colleagueleads"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// memberLogin is the address a member signs in with, which makes it a colleague's.
func memberLogin(t *testing.T, l *leadMailEnv, member ids.UUID) string {
	t.Helper()
	var email string
	if err := database.WithTx(l.e.Admin(), l.e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT lower(email) FROM app_user WHERE id = $1`, member).Scan(&email)
	}); err != nil {
		t.Fatalf("reading the member's login: %v", err)
	}
	return email
}

// webLead is a lead the website form made, whatever the address.
func webLead(t *testing.T, l *leadMailEnv, address string) ids.LeadID {
	t.Helper()
	created, _, err := l.e.Contacts.CreateLead(l.e.Admin(), contacts.CreateLeadInput{
		FullName: new("Visitor"), Email: new(address), Source: string(provenance.RecordSourceWebform),
	})
	if err != nil {
		t.Fatalf("creating the website lead for %s: %v", address, err)
	}
	return ids.From[ids.LeadKind](ids.UUID(created.Id))
}

// A colleague is a login, a mailbox a provider proved, or an own domain that is
// not webmail. A legacy claim on gmail.com makes no gmail customer one.
func TestCaptureFilesNothingOnALeadHoldingAColleaguesAddress(t *testing.T) {
	t.Parallel()
	l := setupLeadMail(t)
	l.e.WsExec(t, `INSERT INTO workspace_email_domain (domain, source, verified) VALUES ('gmail.com', 'admin', true)`)
	login := memberLogin(t, l, l.e.Rep2)
	alias := seatAddress(t, l.e, l.e.Rep1)
	held := map[string]ids.LeadID{
		"login": l.lead(t, login), "proved alias": l.lead(t, alias),
		"gmail customer": l.lead(t, "buyer@gmail.com"), "outside": l.lead(t, "lena@prospect.example"),
	}
	meeting := l.meetingWith(t, "Weekly sync", login, alias, "buyer@gmail.com", "lena@prospect.example")
	for name, want := range map[string]bool{"login": false, "proved alias": false, "gmail customer": true, "outside": true} {
		if got := l.filedUnderLead(t, meeting, held[name]); got != want {
			t.Errorf("live capture filed the meeting under the %s lead: %v, want %v", name, got, want)
		}
	}
}

// The backfill reads the same rule: an imported lead sees mail from before it existed.
func TestTheBackfillFilesNothingOnAColleaguesLeadButStillFilesOthers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		colleague bool
		filed     int
	}{{"a colleague's address", true, 0}, {"an outside address", false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := setupLeadMail(t)
			address := "ben@prospect.example"
			if tc.colleague {
				address = memberLogin(t, l, l.e.Rep1)
			}
			earlier := l.meetingWith(t, "Earlier sync", address, "carol@prospect.example")
			historicalImportedLead(t, l, address)
			asLeadReadingSeat(t, l)
			leadFilingPass(principal.SystemActing(l.e.Admin(), "system:datatask-test"), t, l, false)
			if got := l.e.WsCount(t, `SELECT count(*) FROM activity_link a JOIN lead ld ON ld.id = a.lead_id WHERE a.activity_id = $1 AND ld.email = $2`, earlier, address); got != tc.filed {
				t.Errorf("the backfill filed the earlier meeting under %d leads, want %d", got, tc.filed)
			}
		})
	}
}

func TestTheColleagueLeadTaskMarksOnlyFormLeadsAndTakesTheFilingsOff(t *testing.T) {
	t.Parallel()
	l := setupLeadMail(t)
	ctx := principal.SystemActing(l.e.Admin(), "system:datatask-test")
	l.e.WsExec(t, `INSERT INTO workspace_email_domain (domain, source, verified) VALUES ('gmail.com', 'admin', true)`)
	login := memberLogin(t, l, l.e.Rep2)
	alias := seatAddress(t, l.e, l.e.Rep1)
	test, proved := webLead(t, l, login), webLead(t, l, alias)
	byHand, gmail := l.lead(t, memberLogin(t, l, l.e.Rep1)), webLead(t, l, "buyer@gmail.com")
	other := l.lead(t, "lena@prospect.example")
	l.e.WsExec(t, `UPDATE lead SET created_at = now() - interval '30 days', score = 40, score_computed = 40 WHERE id = $1`, test)
	l.e.WsExec(t, `INSERT INTO lead_score_history (lead_id, score, score_computed, factors, raw_sum, rounded_sum) VALUES ($1, 40, 40, '[]', 40, 40)`, test)

	meeting := l.meetingWith(t, "Weekly sync", login, "lena@prospect.example")
	task := ids.NewV7()
	l.e.WsExec(t, `INSERT INTO activity (id, kind, subject, source_activity_id, source, captured_by)
		VALUES ($1, 'task', 'Send the notes', $2, 'manual', 'agent:transcript-proposer')`, task, meeting)
	err := database.WithTx(ctx, l.e.Pool, func(tx pgx.Tx) error {
		for _, lead := range []ids.LeadID{test, byHand} {
			for _, id := range []ids.UUID{meeting, task} {
				if _, err := activities.FileOnLeadTx(ctx, tx, ids.From[ids.ActivityKind](id), lead.UUID, map[string]any{"reason": "seeded"}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("filing what an older release filed: %v", err)
	}

	runMachineAddressTask(ctx, t, l.e, colleagueleads.DataTask(capture.IsColleagueAddressTx))

	for name, want := range map[string]int{"test": 1, "proved": 1, "byHand": 0, "gmail": 0, "other": 0} {
		lead := map[string]ids.LeadID{"test": test, "proved": proved, "byHand": byHand, "gmail": gmail, "other": other}[name]
		if got := l.e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND colleague_test_at IS NOT NULL`, lead); got != want {
			t.Errorf("the %s lead is marked %d, want %d", name, got, want)
		}
	}
	if got := l.e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND colleague_test_at > now() - interval '1 hour'`, test); got != 1 {
		t.Error("the mark carries the lead's creation time, so the week would be over before it began")
	}
	if got := l.e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND score = 0 AND score_computed IS NULL`, test); got != 1 {
		t.Error("the marked lead keeps its stored score")
	}
	if got := l.e.WsCount(t, `SELECT count(*) FROM lead_score_history WHERE lead_id = $1`, test); got != 0 {
		t.Errorf("the marked lead keeps %d score history rows", got)
	}
	if l.filedUnderLead(t, meeting, test) || l.filedUnderLead(t, task, test) {
		t.Error("the meeting or its task is still filed under the colleague's test lead")
	}
	if !l.filedUnderLead(t, meeting, byHand) || !l.filedUnderLead(t, task, byHand) {
		t.Error("the repair took the filings off a lead made by hand")
	}
	if !l.filedUnderLead(t, meeting, other) {
		t.Error("the meeting lost its link to the outside lead")
	}
	if l.e.WsCount(t, `SELECT count(*) FROM activity WHERE id = ANY($1)`, []ids.UUID{meeting, task}) != 2 {
		t.Error("the repair deleted an activity")
	}
	if l.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'activity' AND action = 'activity_relink' AND entity_id = $1`, meeting) == 0 {
		t.Error("the unlink left no audit row to put it back from")
	}

	audits := l.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type IN ('lead', 'activity')`)
	runMachineAddressTask(ctx, t, l.e, colleagueleads.DataTask(capture.IsColleagueAddressTx))
	if again := l.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type IN ('lead', 'activity')`); again != audits {
		t.Errorf("a second run wrote %d more audit rows", again-audits)
	}
}

// The task lists a lead and marks it in a later statement. The mark re-reads
// the lead under its lock, so an address or source that changed leaves it alone.
func TestTheMarkReadsTheLeadAgainUnderItsLock(t *testing.T) {
	t.Parallel()
	l := setupLeadMail(t)
	ctx := principal.SystemActing(l.e.Admin(), "system:datatask-test")
	login := memberLogin(t, l, l.e.Rep2)
	moved, handmade := webLead(t, l, login), l.lead(t, memberLogin(t, l, l.e.Rep1))
	l.e.WsExec(t, `UPDATE lead SET email = 'now-outside@prospect.example', email_domain_folded = 'prospect.example' WHERE id = $1`, moved)
	for name, lead := range map[string]ids.LeadID{"an address that left": moved, "a lead made by hand": handmade} {
		var marked bool
		err := database.WithTx(ctx, l.e.Pool, func(tx pgx.Tx) error {
			var err error
			marked, err = contacts.MarkColleagueTestTx(ctx, tx, lead.UUID, capture.IsColleagueAddressTx)
			return err
		})
		if err != nil || marked {
			t.Errorf("%s was marked (%v, %v)", name, marked, err)
		}
	}
}

func TestAColleagueTestIsClosedAWeekAfterThePost(t *testing.T) {
	t.Parallel()
	l := setupLeadMail(t)
	ctx := principal.SystemActing(l.e.Admin(), "system:colleague-test-close")
	old := l.lead(t, "old-test@ws.example")
	fresh := l.lead(t, "fresh-test@ws.example")
	l.e.WsExec(t, `UPDATE lead SET colleague_test_at = now() - interval '8 days' WHERE id = $1`, old)
	l.e.WsExec(t, `UPDATE lead SET colleague_test_at = now() - interval '1 day' WHERE id = $1`, fresh)

	closed, err := contacts.NewStore(InstallationDB(l.e.Pool)).CloseColleagueTests(ctx, clocktest.Now(t))
	if err != nil || closed != 1 {
		t.Fatalf("closed %d, err %v; want exactly the week-old test", closed, err)
	}
	if got := l.e.WsCount(t, `SELECT count(*) FROM lead ld JOIN lead_disqualify_reason r ON r.id = ld.disqualify_reason_id
		WHERE ld.id = $1 AND ld.status = 'disqualified' AND ld.archived_at IS NOT NULL AND r.label = 'Test by a colleague'`, old); got != 1 {
		t.Error("the old test is not disqualified with the built-in reason")
	}
	if got := l.e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND archived_at IS NULL`, fresh); got != 1 {
		t.Error("a test younger than a week was closed")
	}
}

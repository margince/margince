// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/overnightnotice"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// stoppedBrief gives the admin a Morning brief whose passport has run out, and
// tells them. A second call is a later stop.
func (e *noticeMailEnv) stoppedBrief(t *testing.T) ids.UUID {
	t.Helper()
	owner := integration.OwnerConn(t)
	if _, err := owner.Exec(t.Context(), `
		WITH spent AS (
			INSERT INTO passport (on_behalf_of, granted_by, scopes, token_hash, created_at, expires_at)
			VALUES ($1, $1, ARRAY['read','write'], md5(gen_random_uuid()::text)||md5('x'), now()-interval '40 days', now()-interval '2 days')
			RETURNING id
		)
		INSERT INTO agent_standing_grant (user_id, agent_spec, state, passport_id) SELECT $1, 'morning_brief', 'granted', id FROM spent
		ON CONFLICT (user_id, agent_spec) DO UPDATE SET passport_id=EXCLUDED.passport_id, stop_told_at=NULL`, e.e.AdminUser); err != nil {
		t.Fatal(err)
	}
	var staged ids.UUID
	teller := overnightnotice.Teller{
		DB: e.worker.db, Specs: grantableAgentNames(),
		StageMail: func(_ context.Context, _ pgx.Tx, notice ids.UUID) error { staged = notice; return nil },
	}
	monday := clocktest.Now(t).UTC()
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}
	monday = time.Date(monday.Year(), monday.Month(), monday.Day(), 12, 0, 0, 0, time.UTC)
	if err := teller.Tell(schedulerContext(t.Context()), monday); err != nil {
		t.Fatal(err)
	}
	if staged.IsZero() {
		t.Fatal("no mail was staged for the stop")
	}
	return staged
}

func TestAStoppedBriefIsMailedOnlyWhileItIsStopped(t *testing.T) {
	t.Parallel()
	e := setupNoticeMail(t)
	notice := e.stoppedBrief(t)
	e.work(t, notice)
	e.work(t, notice)
	if got := e.relay.count(); got != 1 || e.relay.subjects[0] != "Morning brief stopped" {
		t.Fatalf("the relay got %d mails, first %q", got, e.relay.subjects)
	}
	for _, want := range []string{
		"No Morning brief has been prepared for you since ", "The permission for it ran out.",
		"Sign in to Margince to start it again.", noticeMailOrigin + "/#/home",
	} {
		if !strings.Contains(e.relay.bodies[0], want) {
			t.Errorf("the mail does not say %q:\n%s", want, e.relay.bodies[0])
		}
	}

	// Started again before the mail went out: nothing is wrong any more.
	notice = e.stoppedBrief(t)
	if _, err := integration.OwnerConn(t).Exec(t.Context(), `
		UPDATE passport SET expires_at=now()+interval '30 days'
		 WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE user_id=$1 AND agent_spec='morning_brief')`, e.e.AdminUser); err != nil {
		t.Fatal(err)
	}
	e.work(t, notice)
	if got := e.relay.count(); got != 1 {
		t.Errorf("a brief that runs again was still mailed about: %d mails", got)
	}
	if _, cause := e.emailState(t, notice); cause != nil {
		t.Errorf("the skip was recorded as a failure: %q", *cause)
	}
}

// A member who moved this class to the app is told there and nowhere else.
func TestAStoppedBriefStaysInTheAppWhenItsMemberChoseThat(t *testing.T) {
	t.Parallel()
	e := setupNoticeMail(t)
	notice := e.stoppedBrief(t)
	if _, err := integration.OwnerConn(t).Exec(t.Context(), `
		INSERT INTO notification_preference (user_id, class, delivery) VALUES ($1, $2, $3)`,
		e.e.AdminUser, notices.ClassOvernight, notices.DeliveryInApp); err != nil {
		t.Fatal(err)
	}
	e.work(t, notice)
	if got := e.relay.count(); got != 0 {
		t.Errorf("the member was mailed %d times", got)
	}
}

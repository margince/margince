// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

// A member hears once that something they turned on has stopped: at the start of
// a working day, on the screen and by email.

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
)

type stopNotice struct {
	Subject, Body string
	Read          bool
}

func (re *runnerEnv) stopNotices(t *testing.T) []stopNotice {
	t.Helper()
	rows, err := re.Owner.Query(t.Context(), `
		SELECT subject, body, read_at IS NOT NULL FROM notice WHERE kind='overnight_stopped' ORDER BY created_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []stopNotice
	for rows.Next() {
		var n stopNotice
		if err := rows.Scan(&n.Subject, &n.Body, &n.Read); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (re *runnerEnv) stopMails(t *testing.T) (queued int) {
	t.Helper()
	if err := re.Owner.QueryRow(t.Context(), `SELECT count(*) FROM river_job WHERE kind='notification_email'`).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	return queued
}

// nextMonday is a Monday at least two days away, at hour o'clock UTC.
func nextMonday(t *testing.T, hour int) time.Time {
	t.Helper()
	day := clocktest.Now(t).UTC().AddDate(0, 0, 2)
	for day.Weekday() != time.Monday {
		day = day.AddDate(0, 0, 1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, time.UTC)
}

func (re *runnerEnv) passAt(t *testing.T, at time.Time) {
	t.Helper()
	if err := re.svc.Tick(re.wsCtx, at); err != nil {
		t.Fatal(err)
	}
}

func (re *runnerEnv) expire(t *testing.T, specs ...string) {
	t.Helper()
	if _, err := re.Owner.Exec(t.Context(), `
		UPDATE passport SET created_at=now()-interval '38 days', expires_at=now()-interval '1 second'
		 WHERE id IN (SELECT passport_id FROM agent_standing_grant WHERE agent_spec=ANY($1))`, specs); err != nil {
		t.Fatal(err)
	}
}

func TestAMemberHearsOnceThatTheirBriefStopped(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	if _, err := re.Owner.Exec(t.Context(), `UPDATE app_user SET timezone='UTC' WHERE email=$1`, runnerEmail); err != nil {
		t.Fatal(err)
	}
	re.turnOnEverything(t)
	monday := nextMonday(t, 9)
	re.passAt(t, monday)
	if told := re.stopNotices(t); len(told) != 0 {
		t.Fatalf("a member whose brief runs was told %+v", told)
	}

	re.expire(t, "morning_brief", "overnight_at_risk_sweep")
	re.passAt(t, monday.Add(-time.Hour))
	re.passAt(t, monday.AddDate(0, 0, -1))
	if told := re.stopNotices(t); len(told) != 0 {
		t.Fatalf("before their working day the member was told %+v", told)
	}
	for range 3 {
		re.passAt(t, monday)
	}
	since := clocktest.Now(t).UTC().Format(time.DateOnly)
	want := []stopNotice{{Subject: "Morning brief stopped", Body: "No Morning brief has been prepared for you since " + since + ". The permission for it ran out."}}
	if told := re.stopNotices(t); !slices.Equal(told, want) || re.stopMails(t) != 1 {
		t.Fatalf("the member was told %+v in %d mails, want %+v in one", told, re.stopMails(t), want)
	}

	// Signing in starts it again, so the notice asks for nothing any more.
	re.logIn(t, apptest.AdminPassword)
	want[0].Read = true
	if told := re.stopNotices(t); !slices.Equal(told, want) {
		t.Fatalf("after the sign-in the notice reads %+v", told)
	}

	// Stopping again is a new stop, and here it takes Home with it.
	re.passDays(t, 1)
	re.expire(t, standingSpecs...)
	re.passAt(t, monday.AddDate(0, 0, 7))
	told := re.stopNotices(t)
	if len(told) != 2 || told[1].Subject != "Overnight preparation stopped" || re.stopMails(t) != 2 {
		t.Fatalf("the second stop was told as %+v in %d mails", told, re.stopMails(t))
	}

	// Keeping both off is an answer too.
	for _, spec := range standingSpecs {
		if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/"+spec, integration.AnyMap{"granted": false}, nil, nil); status != http.StatusOK {
			t.Fatalf("keeping %s off returned %d", spec, status)
		}
	}
	if told := re.stopNotices(t); !told[1].Read {
		t.Error("the notice still waits for an answer the member gave")
	}
	re.passAt(t, monday.AddDate(0, 0, 14))
	if told := re.stopNotices(t); len(told) != 2 {
		t.Errorf("a member who said no was told again: %+v", told)
	}
}

func TestNobodyHearsOfTheirOwnNoOrAfterTheyLeft(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	seller, id := re.aSeller(t)
	seller.answerGrant(t, false)
	if status := re.Call(t, http.MethodPost, "/v1/users/"+id+"/deactivate", integration.AnyMap{}, nil, nil); status >= http.StatusMultipleChoices {
		t.Fatalf("deactivating returned %d", status)
	}
	// A member who was suspended by some other road still hears nothing.
	other := re.colleague(t, "suspended@fable.test")
	passport := re.mintPassportForColleague(t, other)
	if err := re.recordDecision(t, other, "granted", &passport); err != nil {
		t.Fatal(err)
	}
	re.expire(t, grantSpec)
	if _, err := re.Owner.Exec(t.Context(), `UPDATE app_user SET status='deactivated' WHERE id=$1`, other); err != nil {
		t.Fatal(err)
	}
	re.passAt(t, nextMonday(t, 10))
	if told := re.stopNotices(t); len(told) != 0 {
		t.Fatalf("somebody was told %+v", told)
	}
}

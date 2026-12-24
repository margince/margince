// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"slices"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *promoteConsentEnv) countBusinessHours(t *testing.T) {
	t.Helper()
	on := true
	if _, err := e.store.UpdateLeadSettings(e.ctx, UpdateLeadSettingsInput{FirstResponseEnabled: &on, FirstResponseBusinessHours: &on}); err != nil {
		t.Fatalf("count business hours: %v", err)
	}
}

func (e *promoteConsentEnv) worksFrom(t *testing.T, seat ids.UUID, zone string, start, end int) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE app_user SET timezone = $2, work_start_minute = $3, work_end_minute = $4, work_days = '{1,2,3,4,5}' WHERE id = $1`,
		seat, zone, start*60, end*60); err != nil {
		t.Fatal(err)
	}
}

// The row, the filter, the queue and the reminder each judge the deadline, one
// in Go and three in SQL. So each instant asks all of them.
func (e *promoteConsentEnv) requireLeadStands(t *testing.T, lead ids.LeadID, now time.Time, want commonapi.LeadSlaState, due time.Time) {
	t.Helper()
	ctx := withPinnedSLANow(e.ctx, now)
	row, err := e.store.GetLead(ctx, lead, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if row.SlaState == nil || *row.SlaState != want || row.SlaDeadlineAt == nil || !row.SlaDeadlineAt.Equal(due) {
		t.Fatalf("at %s the lead reads %v due %v, want %s due %s", now, row.SlaState, row.SlaDeadlineAt, want, due)
	}
	for _, state := range []commonapi.LeadSlaState{
		commonapi.LeadSlaStateLeadSlaStateBreached, commonapi.LeadSlaStateLeadSlaStateAtRisk, commonapi.LeadSlaStateLeadSlaStateWithinTarget,
	} {
		asked := leadsapi.ListLeadsParamsSlaState(state)
		rows, _, err := e.store.ListLeads(ctx, ListLeadsInput{SLAState: &asked})
		if err != nil {
			t.Fatal(err)
		}
		listed := slices.ContainsFunc(rows, func(l commonapi.Lead) bool { return ids.UUID(l.Id) == lead.UUID })
		if listed != (state == want) {
			t.Errorf("at %s the %s filter lists the lead: %v, but the row reads %s", now, state, listed, want)
		}
	}
}

func TestBusinessHoursCountTheOwnersWeek(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.countBusinessHours(t)
	e.worksFrom(t, e.user, "Asia/Ho_Chi_Minh", 9, 17)
	saigon, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	friday := time.Date(2026, 1, 9, 16, 30, 0, 0, saigon)
	due := time.Date(2026, 1, 12, 12, 30, 0, 0, saigon)
	lead := e.seedLeadCreatedAt(t, "weekend@example.test", friday)

	e.requireLeadStands(t, lead, friday.AddDate(0, 0, 2), commonapi.LeadSlaStateLeadSlaStateWithinTarget, due)
	e.requireLeadStands(t, lead, due.Add(-30*time.Minute), commonapi.LeadSlaStateLeadSlaStateAtRisk, due)
	if early, err := e.store.ScanLeadSLA(e.ctx, due.Add(-time.Minute)); err != nil || len(early) != 0 {
		t.Fatalf("a reminder went out before the deadline: %v (%v)", early, err)
	}
	e.requireLeadStands(t, lead, due.Add(time.Minute), commonapi.LeadSlaStateLeadSlaStateBreached, due)
	late, err := e.store.ScanLeadSLA(e.ctx, due.Add(time.Minute))
	if err != nil || len(late) != 1 || late[0].LeadID != lead || !late[0].Deadline.Equal(due) {
		t.Fatalf("the reminder is %v (%v), want one lead due %s", late, err, due)
	}
}

// Nobody has the lead and no team hands it out, so the backup's hours count.
func TestBusinessHoursFallBackToTheBackup(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.countBusinessHours(t)
	e.nameIntakeSeat(t, e.user)
	e.worksFrom(t, e.user, "Europe/Berlin", 8, 12)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	lead := e.seedOwnerlessLeadCreatedAt(t, "nobody@example.test", time.Date(2026, 1, 9, 11, 0, 0, 0, berlin))
	due := time.Date(2026, 1, 12, 11, 0, 0, 0, berlin)
	e.requireLeadStands(t, lead, due.Add(-time.Minute), commonapi.LeadSlaStateLeadSlaStateAtRisk, due)
	e.requireLeadStands(t, lead, due.Add(time.Minute), commonapi.LeadSlaStateLeadSlaStateBreached, due)
}

// A name added long ago owes a reply only once it writes in.
func TestTheClockStartsWhenTheLeadWritesIn(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.enableFirstResponseSLA(t)
	wrote := clocktest.Now(t).UTC().Truncate(time.Second).Add(-time.Hour)
	id := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO lead (id, full_name, email, status, source, captured_by, owner_id, created_at)
		 VALUES ($1, 'Old Name', 'old-name@example.test', 'new', 'inbound', 'human:x', $2, $3)`, id, e.user, wrote.AddDate(0, -6, 0)); err != nil {
		t.Fatal(err)
	}
	lead := ids.From[ids.LeadKind](id)
	e.seedLeadTouch(t, lead, "email", "inbound", "human:x", "manual", wrote)
	e.requireLeadStands(t, lead, wrote.Add(time.Hour), commonapi.LeadSlaStateLeadSlaStateWithinTarget, wrote.Add(DefaultFirstResponseTarget))
}

// We wrote first and they answered weeks later. Nothing was owed before that, so
// the reply time counts from the record.
func TestALeadWeWroteToFirstArrivedWithItsRecord(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	made := clocktest.Now(t).UTC().Truncate(time.Second).AddDate(0, -1, 0)
	lead := e.seedLeadCreatedAt(t, "outreach@example.test", made)
	e.mustExec(t, `UPDATE activity SET occurred_at = $2 WHERE id IN (SELECT activity_id FROM activity_link WHERE lead_id = $1)`, lead, made.AddDate(0, 0, 21))
	if set, err := e.store.RecordLeadFirstResponse(e.ctx, lead, made.Add(5*time.Hour)); err != nil || !set {
		t.Fatalf("record our mail: %v (%v)", set, err)
	}
	row, err := e.store.GetLead(e.ctx, lead, storekit.LiveOnly)
	if err != nil || row.ArrivedAt == nil || !row.ArrivedAt.Equal(made) {
		t.Fatalf("the lead arrived at %v (%v), want %s", row.ArrivedAt, err, made)
	}
}

// The owner has left, so their hours judge nobody's reply any more.
func TestBusinessHoursLeaveOutAColleagueWhoHasLeft(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.countBusinessHours(t)
	backup := e.seedColleague(t, "backup@example.test")
	e.nameIntakeSeat(t, backup)
	e.worksFrom(t, e.user, "Asia/Ho_Chi_Minh", 6, 22)
	e.worksFrom(t, backup, "Europe/Berlin", 8, 16)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	lead := e.seedLeadCreatedAt(t, "left-behind@example.test", time.Date(2026, 1, 9, 6, 0, 0, 0, berlin))
	e.mustExec(t, `UPDATE app_user SET status = 'suspended' WHERE id = $1`, e.user)
	due := time.Date(2026, 1, 9, 12, 0, 0, 0, berlin)
	e.requireLeadStands(t, lead, due.Add(-time.Minute), commonapi.LeadSlaStateLeadSlaStateAtRisk, due)
	e.requireLeadStands(t, lead, due.Add(time.Minute), commonapi.LeadSlaStateLeadSlaStateBreached, due)
}

// Both leads are late and only one was reminded of. Its reminders move to the
// survivor, which therefore reminds nobody again.
func TestAMergedLeadIsNotRemindedOfTwice(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.enableFirstResponseSLA(t)
	now := clocktest.Now(t).UTC().Truncate(time.Second)
	reminded := e.seedLeadCreatedAt(t, "reminded@example.test", now.AddDate(0, 0, -2))
	if late, err := e.store.ScanLeadSLA(e.ctx, now.AddDate(0, 0, -1)); err != nil || len(late) != 1 {
		t.Fatalf("%d leads late (%v), want one", len(late), err)
	}
	survivor := e.seedLeadCreatedAt(t, "survivor@example.test", now.Add(-time.Hour))
	if _, err := e.store.MergeLead(e.ctx, reminded, survivor); err != nil {
		t.Fatal(err)
	}
	if late, err := e.store.ScanLeadSLA(e.ctx, now.AddDate(0, 0, 1)); err != nil || len(late) != 0 {
		t.Fatalf("the survivor reminds %d more times (%v)", len(late), err)
	}
	if e.breachStampOf(t, survivor) == nil {
		t.Error("the survivor does not read as late")
	}
}

// The lead that is left was made later, and the visitor first wrote to the other
// one. Its arrival and its first reply come along.
func TestAMergedLeadKeepsItsArrivalAndFirstReply(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.enableFirstResponseSLA(t)
	nine := clocktest.Now(t).UTC().Truncate(time.Hour).AddDate(0, 0, -2)
	ten := nine.Add(time.Hour)
	for name, test := range map[string]struct {
		source, survivor *time.Time
		want             *time.Time
	}{
		"nobody replied":                  {},
		"the merged lead was answered":    {source: &ten, want: &ten},
		"the lead left was answered":      {survivor: new(nine.Add(5 * time.Hour)), want: new(nine.Add(5 * time.Hour))},
		"both were, the merged one first": {source: &ten, survivor: new(nine.Add(5 * time.Hour)), want: &ten},
	} {
		merged := e.seedLeadCreatedAt(t, "merged-"+ids.NewV7().String()+"@example.test", nine)
		left := e.seedLeadCreatedAt(t, "left-"+ids.NewV7().String()+"@example.test", nine.Add(3*time.Hour))
		for lead, at := range map[ids.LeadID]*time.Time{merged: test.source, left: test.survivor} {
			if at == nil {
				continue
			}
			if set, err := e.store.RecordLeadFirstResponse(e.ctx, lead, *at); err != nil || !set {
				t.Fatalf("%s: record the reply: %v (%v)", name, set, err)
			}
		}
		if _, err := e.store.MergeLead(e.ctx, merged, left); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		row, err := e.store.GetLead(e.ctx, left, storekit.LiveOnly)
		if err != nil || row.ArrivedAt == nil || !row.ArrivedAt.Equal(nine) {
			t.Errorf("%s: the lead arrived at %v (%v), want %s", name, row.ArrivedAt, err, nine)
		}
		if (row.FirstResponseAt == nil) != (test.want == nil) || (test.want != nil && !row.FirstResponseAt.Equal(*test.want)) {
			t.Errorf("%s: first replied at %v, want %v", name, row.FirstResponseAt, test.want)
		}
	}
}

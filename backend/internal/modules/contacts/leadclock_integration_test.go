// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"slices"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
// in Go and three in SQL, so each instant asks all of them.
func (e *promoteConsentEnv) requireLeadStands(t *testing.T, lead ids.LeadID, now time.Time, want crmcontracts.LeadSlaState, due time.Time) {
	t.Helper()
	ctx := withPinnedSLANow(e.ctx, now)
	row, err := e.store.GetLead(ctx, lead, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if row.SlaState == nil || *row.SlaState != want || row.SlaDeadlineAt == nil || !row.SlaDeadlineAt.Equal(due) {
		t.Fatalf("at %s the lead reads %v due %v, want %s due %s", now, row.SlaState, row.SlaDeadlineAt, want, due)
	}
	for _, state := range []crmcontracts.LeadSlaState{
		crmcontracts.LeadSlaStateLeadSlaStateBreached, crmcontracts.LeadSlaStateLeadSlaStateAtRisk, crmcontracts.LeadSlaStateLeadSlaStateWithinTarget,
	} {
		asked := crmcontracts.ListLeadsParamsSlaState(state)
		rows, _, err := e.store.ListLeads(ctx, ListLeadsInput{SLAState: &asked})
		if err != nil {
			t.Fatal(err)
		}
		listed := slices.ContainsFunc(rows, func(l crmcontracts.Lead) bool { return ids.UUID(l.Id) == lead.UUID })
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

	e.requireLeadStands(t, lead, friday.AddDate(0, 0, 2), crmcontracts.LeadSlaStateLeadSlaStateWithinTarget, due)
	e.requireLeadStands(t, lead, due.Add(-30*time.Minute), crmcontracts.LeadSlaStateLeadSlaStateAtRisk, due)
	if early, err := e.store.ScanLeadSLA(e.ctx, due.Add(-time.Minute)); err != nil || len(early) != 0 {
		t.Fatalf("a reminder went out before the deadline: %v (%v)", early, err)
	}
	e.requireLeadStands(t, lead, due.Add(time.Minute), crmcontracts.LeadSlaStateLeadSlaStateBreached, due)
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
	e.requireLeadStands(t, lead, due.Add(-time.Minute), crmcontracts.LeadSlaStateLeadSlaStateAtRisk, due)
	e.requireLeadStands(t, lead, due.Add(time.Minute), crmcontracts.LeadSlaStateLeadSlaStateBreached, due)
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
	e.requireLeadStands(t, lead, wrote.Add(time.Hour), crmcontracts.LeadSlaStateLeadSlaStateWithinTarget, wrote.Add(DefaultFirstResponseTarget))
}

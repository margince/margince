// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/dormancy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// The list filter puts each company on the rung the page's reading names, on
// both sides of every boundary day. The installation zone is Berlin, where half
// past midnight is still the day before in UTC, so only the zone gets it right.
func TestTheDormancyFilterAgreesWithTheLadderOnEveryBoundaryDay(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	owner := e.as()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	now := clocktest.Now(t).In(berlin)
	e.store.SetClock(func() time.Time { return now })
	if err := e.store.tx(owner, func(tx pgx.Tx) error {
		_, err := tx.Exec(owner, `INSERT INTO setting (key, value) VALUES ('installation.timezone', '"Europe/Berlin"')
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`)
		return err
	}); err != nil {
		t.Fatalf("setting the installation zone: %v", err)
	}

	lastActivity := map[ids.UUID]*time.Time{}
	for _, days := range []int{0, 29, 30, 59, 60, 89, 90} {
		day := now.AddDate(0, 0, -days)
		at := time.Date(day.Year(), day.Month(), day.Day(), 0, 30, 0, 0, berlin)
		company := seedLogoCompany(owner, t, e, fmt.Sprintf("Silent %d", days), fmt.Sprintf("silent%d.test", days))
		lastActivity[company.UUID] = &at
	}
	// Two accounts nobody has spoken to, either side of the day a new one
	// turns stale. Every other account is old enough that only its clock counts.
	created := map[ids.UUID]time.Time{}
	for id := range lastActivity {
		created[id] = now.AddDate(0, 0, -400)
	}
	for _, days := range []int{29, 30} {
		quiet := seedLogoCompany(owner, t, e, fmt.Sprintf("Never Spoken %d", days), fmt.Sprintf("never%d.test", days))
		lastActivity[quiet.UUID] = nil
		day := now.AddDate(0, 0, -days)
		created[quiet.UUID] = time.Date(day.Year(), day.Month(), day.Day(), 0, 30, 0, 0, berlin)
	}
	if err := e.store.tx(owner, func(tx pgx.Tx) error {
		for id, at := range lastActivity {
			if _, err := tx.Exec(owner, `UPDATE company SET last_activity_at = $2, created_at = $3 WHERE id = $1`,
				id, at, created[id]); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("placing the companies' clocks: %v", err)
	}

	named := make([]ids.UUID, 0, len(lastActivity))
	for id := range lastActivity {
		named = append(named, id)
	}
	for _, rung := range dormancy.Rungs() {
		listed, _, err := e.store.ListCompanies(owner, ListCompaniesInput{IDs: named, Dormancy: new(string(rung))})
		if err != nil {
			t.Fatalf("listing the %s companies: %v", rung, err)
		}
		for id, at := range lastActivity {
			var last *occurredday.Moment
			if at != nil {
				last = &occurredday.Moment{At: *at}
			}
			want := dormancy.Default.ReadAccount(last, created[id], now, berlin).Rung == rung
			got := slices.ContainsFunc(listed, func(c companiesapi.Company) bool { return c.Id == openapiUUID(ids.From[ids.CompanyKind](id)) })
			if got != want {
				t.Errorf("rung %s: company with last activity %v listed=%v, want %v", rung, at, got, want)
			}
		}
	}

	// Each row states the rung the filter put it on, with no filter set.
	rows, _, err := e.store.ListCompanies(owner, ListCompaniesInput{IDs: named})
	if err != nil {
		t.Fatalf("listing the companies: %v", err)
	}
	for _, row := range rows {
		id := ids.UUID(row.Id)
		var last *occurredday.Moment
		if at := lastActivity[id]; at != nil {
			last = &occurredday.Moment{At: *at}
		}
		want := dormancy.Default.ReadAccount(last, created[id], now, berlin).Rung
		if row.Dormancy == nil || string(*row.Dormancy) != string(want) {
			t.Errorf("company with last activity %v states rung %v, want %s", lastActivity[id], row.Dormancy, want)
		}
	}

	if _, _, err := e.store.ListCompanies(owner, ListCompaniesInput{Dormancy: new("frozen")}); err == nil {
		t.Error("an unknown rung was accepted, want a validation error")
	}
}

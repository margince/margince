// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/installtrial"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/runtimeenv"
)

func postureOf(state licensecheck.State) func() licensecheck.Posture {
	return func() licensecheck.Posture { return licensecheck.Posture{State: state} }
}

// workspaceCreated is the instant the trial counts from, read rather than
// assumed. Every clock below is dated from the stored row, none from the wall.
func workspaceCreated(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	var created time.Time
	// pool-exempt: test fixture reads the installation's trial start.
	if err := pool.QueryRow(context.Background(), `SELECT (value->>'started_at')::timestamptz FROM installation_state WHERE key = 'installation_trial'`).Scan(&created); err != nil {
		t.Fatal(err)
	}
	return created
}

// Only a production installation with no license runs on a trial: a license,
// valid or refused, and a development or test installation never lock.
func TestATrialAppliesOnlyToAnUnlicensedProductionInstallation(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	ctx := context.Background()
	late := workspaceCreated(t, e.Pool).Add(365 * 24 * time.Hour)
	at := func() time.Time { return late }
	cases := map[string]*installtrial.Trial{
		"licensed":          installtrial.New(e.Pool, runtimeenv.Production, postureOf(licensecheck.StateValid), at),
		"refused license":   installtrial.New(e.Pool, runtimeenv.Production, postureOf(licensecheck.StateRejected), at),
		"development":       installtrial.New(e.Pool, runtimeenv.Development, postureOf(licensecheck.StateAbsent), at),
		"test":              installtrial.New(e.Pool, runtimeenv.Test, postureOf(licensecheck.StateAbsent), at),
		"no trial wired in": nil,
	}
	for name, trial := range cases {
		if _, ok, err := trial.Current(ctx); err != nil || ok {
			t.Errorf("%s: Current ok = %v, err = %v; want no trial", name, ok, err)
		}
		if ended, err := trial.Ended(ctx); err != nil || ended {
			t.Errorf("%s: Ended = %v, err = %v; want false", name, ended, err)
		}
	}
}

// An unlicensed production installation, through the real server. Its trial
// starts with its workspace, and it works and reports the trial while it runs.
// From the instant the trial ends it refuses every change and tells every seat
// on /me, and reads still answer.
func TestAnUnlicensedInstallationLocksWhenItsTrialEnds(t *testing.T) {
	t.Parallel()
	var now time.Time
	unlicensed := postureOf(licensecheck.StateAbsent)
	e := apptest.SetupAppWithOptions(t,
		compose.WithLicensePosture(unlicensed),
		compose.WithInstallationTrial(runtimeenv.Production, unlicensed, func() time.Time { return now }))
	e.BootstrapWorkspace(t)
	e.DescribeCompany(t)
	now = workspaceCreated(t, e.Pool)

	var during struct {
		Trial *struct {
			StartedAt time.Time `json:"started_at"`
			EndsAt    time.Time `json:"ends_at"`
			Ended     bool      `json:"ended"`
		} `json:"trial"`
	}
	if status := e.Call(t, "GET", "/v1/installation/license", nil, nil, &during); status != http.StatusOK {
		t.Fatalf("read the entitlement on the trial → %d", status)
	}
	if during.Trial == nil || during.Trial.Ended || !during.Trial.StartedAt.Equal(now) ||
		!during.Trial.EndsAt.Equal(now.Add(licensecheck.TrialLength)) {
		t.Fatalf("entitlement trial = %+v, want a running 14-day trial from the workspace's creation %v", during.Trial, now)
	}
	if status := e.Call(t, "POST", "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "On The Trial"}, nil, nil); status != http.StatusCreated {
		t.Fatalf("create a contact on the trial → %d, want 201", status)
	}

	now = during.Trial.EndsAt
	var refusal struct {
		Code string `json:"code"`
	}
	if status := e.Call(t, "POST", "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "After The Trial"}, nil, &refusal); status != http.StatusForbidden || refusal.Code != "trial_ended" {
		t.Fatalf("create a contact after the trial → %d %q, want 403 trial_ended", status, refusal.Code)
	}
	var me struct {
		TrialEnded *bool `json:"trial_ended"`
	}
	if status := e.Call(t, "GET", "/v1/me", nil, nil, &me); status != http.StatusOK || me.TrialEnded == nil || !*me.TrialEnded {
		t.Fatalf("/me after the trial → %d trial_ended=%v, want 200 and true", status, me.TrialEnded)
	}
	if status := e.Call(t, "GET", "/v1/contacts", nil, nil, nil); status != http.StatusOK {
		t.Errorf("list contacts after the trial → %d, want 200: the data stays readable", status)
	}
}

// lapseOnMe is what /me says about a license lock.
type lapseOnMe struct {
	TrialEnded    *bool      `json:"trial_ended"`
	LicenseLapsed *bool      `json:"license_lapsed"`
	ReadOnlyUntil *time.Time `json:"license_read_only_until"`
}

// licensedUntil is a verified license that expires at expiry.
func licensedUntil(expiry time.Time) licensecheck.Posture {
	return licensecheck.Posture{State: licensecheck.StateValid, License: licensecheck.License{Expiry: expiry}}
}

// A license that was refused, or that expired, refuses every change through
// the real server with license_lapsed, and reads still answer. For
// ReadOnlyLength after the expiry /me names the end of the read-only period.
// From that end on /me reports the lock alone, and so does a refused license
// at once.
func TestALapsedLicenseLocksTheInstallation(t *testing.T) {
	t.Parallel()
	now := clocktest.Now(t)
	// Expired so that now is the period's last instant: it ends a nanosecond later.
	periodEnd := now.Add(time.Nanosecond)
	cases := map[string]struct {
		posture licensecheck.Posture
		until   *time.Time
	}{
		"refused":                        {posture: licensecheck.Posture{State: licensecheck.StateRejected}},
		"last instant of the period":     {posture: licensedUntil(periodEnd.Add(-licensecheck.ReadOnlyLength)), until: &periodEnd},
		"first instant after the period": {posture: licensedUntil(now.Add(-licensecheck.ReadOnlyLength))},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			posture := func() licensecheck.Posture { return c.posture }
			e := apptest.SetupAppWithOptions(t,
				compose.WithLicensePosture(posture),
				compose.WithInstallationTrial(runtimeenv.Development, posture, func() time.Time { return now }))
			// Describing the company is a change too, so the lock refuses it.
			e.BootstrapWorkspace(t)

			var refusal struct {
				Code string `json:"code"`
			}
			if status := e.Call(t, "POST", "/v1/contacts", AnyMap{"source": "manual", "full_name": "On A Lapsed License"}, nil, &refusal); status != http.StatusForbidden || refusal.Code != "license_lapsed" {
				t.Fatalf("create a contact → %d %q, want 403 license_lapsed", status, refusal.Code)
			}
			var me lapseOnMe
			if status := e.Call(t, "GET", "/v1/me", nil, nil, &me); status != http.StatusOK || me.LicenseLapsed == nil || !*me.LicenseLapsed || me.TrialEnded != nil {
				t.Fatalf("/me → %d license_lapsed=%v trial_ended=%v, want 200, true and absent", status, me.LicenseLapsed, me.TrialEnded)
			}
			if (me.ReadOnlyUntil == nil) != (c.until == nil) || (c.until != nil && !me.ReadOnlyUntil.Equal(*c.until)) {
				t.Errorf("/me license_read_only_until = %v, want %v", me.ReadOnlyUntil, c.until)
			}
			if status := e.Call(t, "GET", "/v1/contacts", nil, nil, nil); status != http.StatusOK {
				t.Errorf("list contacts → %d, want 200: the data stays readable", status)
			}
		})
	}
}

// A key entered inside the read-only period makes the installation fully
// usable on the next request, with no restart.
func TestAKeyEnteredInTheReadOnlyPeriodUnlocksAtOnce(t *testing.T) {
	t.Parallel()
	now := clocktest.Now(t)
	current := licensedUntil(now.Add(-time.Hour))
	posture := func() licensecheck.Posture { return current }
	e := apptest.SetupAppWithOptions(t,
		compose.WithLicensePosture(posture),
		compose.WithInstallationTrial(runtimeenv.Development, posture, func() time.Time { return now }))
	e.BootstrapWorkspace(t)
	contact := AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "After The New Key"}
	if status := e.Call(t, "POST", "/v1/contacts", contact, nil, nil); status != http.StatusForbidden {
		t.Fatalf("create a contact in the read-only period → %d, want 403", status)
	}

	current = licensedUntil(now.AddDate(1, 0, 0))
	if status := e.Call(t, "POST", "/v1/contacts", contact, nil, nil); status != http.StatusCreated {
		t.Errorf("create a contact after the new key → %d, want 201", status)
	}
	var me lapseOnMe
	if status := e.Call(t, "GET", "/v1/me", nil, nil, &me); status != http.StatusOK || me.LicenseLapsed != nil || me.ReadOnlyUntil != nil {
		t.Errorf("/me after the new key → %d license_lapsed=%v until=%v, want both absent", status, me.LicenseLapsed, me.ReadOnlyUntil)
	}
}

// Under the lock a signed-in member can end access, and an agent cannot.
func TestOnlyAMemberEndsAccessUnderTheLock(t *testing.T) {
	t.Parallel()
	now := clocktest.Now(t)
	current := licensedUntil(now.AddDate(1, 0, 0))
	posture := func() licensecheck.Posture { return current }
	e := apptest.SetupAppWithOptions(t,
		compose.WithLicensePosture(posture),
		compose.WithInstallationTrial(runtimeenv.Development, posture, func() time.Time { return now }))
	e.BootstrapWorkspace(t)
	agent := apptest.PassportBearer(t, e, "tidy", "read", "write")
	current = licensecheck.Posture{State: licensecheck.StateRejected}

	unknown := "/v1/passports/" + ids.NewV7().String()
	var refusal struct {
		Code string `json:"code"`
	}
	if status := e.Call(t, "DELETE", unknown, nil, agent, &refusal); status != http.StatusForbidden || refusal.Code != "license_lapsed" {
		t.Errorf("an agent ending access under the lock → %d %q, want 403 license_lapsed", status, refusal.Code)
	}
	// The member gets past the lock, to the answer for an unknown passport.
	if status := e.Call(t, "DELETE", unknown, nil, nil, nil); status != http.StatusNotFound {
		t.Errorf("a member ending access under the lock → %d, want 404 for an unknown passport", status)
	}
}

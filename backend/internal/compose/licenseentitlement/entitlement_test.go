// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package licenseentitlement

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/licensecheck"
)

var resolvedAt = time.Date(2026, 8, 14, 9, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

func TestToContractLicenseEntitlement(t *testing.T) {
	t.Parallel()
	granted := func(seats int) licensecheck.Posture {
		return licensecheck.Posture{
			State:     licensecheck.StateValid,
			Grants:    licensecheck.Grants{licensecheck.SeatsAttribute: float64(seats)},
			CheckedAt: resolvedAt,
		}
	}
	for _, tc := range []struct {
		name        string
		posture     licensecheck.Posture
		used        int
		wantState   string
		wantGranted *int
		wantOver    bool
	}{
		{
			name:        "inside the grant",
			posture:     granted(10),
			used:        9,
			wantState:   "valid",
			wantGranted: new(10),
		},
		{
			name:        "exactly at the grant is not over it",
			posture:     granted(10),
			used:        10,
			wantState:   "valid",
			wantGranted: new(10),
		},
		{
			name:        "one past the grant",
			posture:     granted(10),
			used:        11,
			wantState:   "valid",
			wantGranted: new(10),
			wantOver:    true,
		},
		{
			// Why the field is nullable. Rendering absent as 0 would tell an admin
			// their license permits nobody, and every seat would read as over it.
			name:      "no license caps nothing",
			posture:   licensecheck.Posture{State: licensecheck.StateAbsent, CheckedAt: resolvedAt},
			used:      40,
			wantState: "absent",
		},
		{
			name:      "a valid license that carries no seat count caps nothing either",
			posture:   licensecheck.Posture{State: licensecheck.StateValid, Grants: licensecheck.Grants{"feature": true}, CheckedAt: resolvedAt},
			used:      40,
			wantState: "valid",
		},
		{
			name:      "a grant of zero seats is a cap, and one seat exceeds it",
			posture:   granted(0),
			used:      1,
			wantState: "valid",
			// Distinct from the absent case above: this license really does permit
			// nobody, and the meter has to be able to say so.
			wantGranted: new(0),
			wantOver:    true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Entitlement(tc.posture, tc.used)
			if string(got.State) != tc.wantState {
				t.Errorf("State = %q, want %q", got.State, tc.wantState)
			}
			if got.SeatsUsed != tc.used {
				t.Errorf("SeatsUsed = %d, want %d", got.SeatsUsed, tc.used)
			}
			switch {
			case tc.wantGranted == nil && got.SeatsGranted != nil:
				t.Errorf("SeatsGranted = %d, want it absent", *got.SeatsGranted)
			case tc.wantGranted != nil && got.SeatsGranted == nil:
				t.Errorf("SeatsGranted is absent, want %d", *tc.wantGranted)
			case tc.wantGranted != nil && *got.SeatsGranted != *tc.wantGranted:
				t.Errorf("SeatsGranted = %d, want %d", *got.SeatsGranted, *tc.wantGranted)
			}
			if got.OverLimit != tc.wantOver {
				t.Errorf("OverLimit = %v, want %v", got.OverLimit, tc.wantOver)
			}
			if !got.CheckedAt.Equal(resolvedAt) {
				t.Errorf("CheckedAt = %v, want %v", got.CheckedAt, resolvedAt)
			}
		})
	}
}

func TestLicenseEntitlementNeverCarriesTheRefusalReason(t *testing.T) {
	t.Parallel()
	rejected := licensecheck.Posture{
		State:     licensecheck.StateRejected,
		Reason:    "licensecheck: signature is not trusted",
		CheckedAt: resolvedAt,
	}
	got := Entitlement(rejected, 3)
	if string(got.State) != "rejected" {
		t.Errorf("State = %q, want rejected", got.State)
	}
	if got.SeatsGranted != nil {
		t.Errorf("a refused license granted %d seats", *got.SeatsGranted)
	}
	if got.OverLimit {
		t.Error("a refused license reports being over a limit it never granted")
	}
}

func TestToContractLicenseHolder(t *testing.T) {
	t.Parallel()
	full := licensecheck.License{
		ID:           "0199c4f2-1d6e-7a41-9f0b-7b2a2c1d5e30",
		Subject:      "acme-prod",
		Company:      "Acme GmbH",
		ContactName:  "Ada Lovelace",
		ContactEmail: "ada@acme.example",
		Expiry:       resolvedAt.AddDate(1, 0, 0),
		GraceUntil:   resolvedAt.AddDate(1, 0, 0).Add(90 * day),
	}

	t.Run("a complete license renders every claim", func(t *testing.T) {
		t.Parallel()
		got := Holder(full, resolvedAt)
		if got.Id != full.ID || got.Subject != "acme-prod" {
			t.Errorf("identifiers = %q / %q", got.Id, got.Subject)
		}
		for name, field := range map[string]*string{
			"company": got.Company, "contact_name": got.ContactName, "contact_email": got.ContactEmail,
		} {
			if field == nil {
				t.Errorf("%s is absent for a license that carries it", name)
			}
		}
		if got.RenewalDue {
			t.Error("a license a year from expiry asks for a renewal")
		}
	})

	// A license issued before those claims existed verifies like any other. Its
	// rows are absent, so a client renders what it has rather than three empty
	// placeholders.
	t.Run("a license from before the claims existed renders none of them", func(t *testing.T) {
		t.Parallel()
		got := Holder(licensecheck.License{
			ID: full.ID, Subject: full.Subject, Expiry: full.Expiry, GraceUntil: full.GraceUntil,
		}, resolvedAt)
		if got.Company != nil || got.ContactName != nil || got.ContactEmail != nil {
			t.Errorf("absent claims rendered as %v / %v / %v", got.Company, got.ContactName, got.ContactEmail)
		}
		if got.Id == "" || got.Subject == "" {
			t.Error("the identifiers every license carries went missing")
		}
	})

	// The window is the module's grace length, read from the license. Two grace
	// lengths other than the one the module ships with catch a second copy of it.
	t.Run("the renewal window is as long as the module's grace period", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name   string
			grace  time.Duration
			expiry time.Time
			want   bool
		}{
			{name: "30-day grace, 31 days out", grace: 30 * day, expiry: resolvedAt.Add(31 * day)},
			{name: "30-day grace, exactly 30 days out", grace: 30 * day, expiry: resolvedAt.Add(30 * day), want: true},
			{name: "120-day grace, 121 days out", grace: 120 * day, expiry: resolvedAt.Add(121 * day)},
			{name: "120-day grace, 100 days out", grace: 120 * day, expiry: resolvedAt.Add(100 * day), want: true},
			{name: "already past", grace: 30 * day, expiry: resolvedAt.Add(-time.Hour), want: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				license := full
				license.Expiry = tc.expiry
				license.GraceUntil = tc.expiry.Add(tc.grace)
				got := Holder(license, resolvedAt)
				if got.RenewalDue != tc.want {
					t.Errorf("RenewalDue = %v, want %v", got.RenewalDue, tc.want)
				}
				if got.GraceUntil == nil || !got.GraceUntil.Equal(license.GraceUntil) {
					t.Errorf("GraceUntil = %v, want %s", got.GraceUntil, license.GraceUntil)
				}
			})
		}
	})

	// With no window to measure, a warning too early beats none before the lock.
	t.Run("a grace end that is missing or not after expiry asks for a renewal at once", func(t *testing.T) {
		t.Parallel()
		for name, graceUntil := range map[string]time.Time{
			"not reported":    {},
			"before expiry":   full.Expiry.Add(-day),
			"equal to expiry": full.Expiry,
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				license := full
				license.GraceUntil = graceUntil
				got := Holder(license, resolvedAt)
				if !got.RenewalDue {
					t.Error("a license a year from expiry with no usable grace end does not ask for a renewal")
				}
				if got.GraceUntil != nil {
					t.Errorf("GraceUntil = %s, want it absent", got.GraceUntil)
				}
			})
		}
	})

	// A client that reads only `renewal_due` must still warn about a license
	// living on its grace period.
	t.Run("a license on its grace period always asks for a renewal", func(t *testing.T) {
		t.Parallel()
		license := full
		license.InGrace = true
		got := Holder(license, resolvedAt)
		if !got.InGrace {
			t.Error("InGrace was dropped")
		}
		if !got.RenewalDue {
			t.Error("a license in grace does not ask for a renewal; a client reading one field would say nothing")
		}
	})
}

func TestLicenseEntitlementCarriesTheHolderOnlyWhenValid(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		posture licensecheck.Posture
		want    bool
	}{
		{
			name: "valid",
			posture: licensecheck.Posture{
				State:     licensecheck.StateValid,
				Grants:    licensecheck.Grants{licensecheck.SeatsAttribute: float64(10)},
				License:   licensecheck.License{ID: "0199", Subject: "acme-prod", Expiry: resolvedAt.AddDate(1, 0, 0), GraceUntil: resolvedAt.AddDate(1, 3, 0)},
				CheckedAt: resolvedAt,
			},
			want: true,
		},
		{name: "absent", posture: licensecheck.Posture{State: licensecheck.StateAbsent, CheckedAt: resolvedAt}},
		{name: "rejected", posture: licensecheck.Posture{State: licensecheck.StateRejected, CheckedAt: resolvedAt}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Entitlement(tc.posture, 3)
			if (got.License != nil) != tc.want {
				t.Errorf("License present = %v, want %v", got.License != nil, tc.want)
			}
		})
	}
}

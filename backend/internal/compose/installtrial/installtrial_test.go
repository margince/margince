// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package installtrial

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/runtimeenv"
)

// validUntil is a verified license that expires at expiry.
func validUntil(expiry time.Time) licensecheck.Posture {
	return licensecheck.Posture{State: licensecheck.StateValid, License: licensecheck.License{Expiry: expiry}}
}

// lockAt is Lock for a licensed installation at now, under posture.
func lockAt(posture licensecheck.Posture, now time.Time) error {
	return New(nil, runtimeenv.Production, func() licensecheck.Posture { return posture }, func() time.Time { return now }).Lock(context.Background())
}

// A license refuses changes from its expiry on. For ReadOnlyLength after it the
// lock is the read-only period, which names its own end. From that end on, and
// for a refused license at once, it is the full lock.
func TestALapsedLicenseIsReadOnlyForTenDaysThenLocks(t *testing.T) {
	expiry := clocktest.Now(t)
	until := expiry.Add(licensecheck.ReadOnlyLength)
	cases := map[string]struct {
		posture  licensecheck.Posture
		now      time.Time
		lapsed   bool
		readOnly bool
	}{
		"before expiry":                  {validUntil(expiry), expiry.Add(-time.Nanosecond), false, false},
		"at expiry":                      {validUntil(expiry), expiry, true, true},
		"last instant of the period":     {validUntil(expiry), until.Add(-time.Nanosecond), true, true},
		"first instant after the period": {validUntil(expiry), until, true, false},
		"refused":                        {licensecheck.Posture{State: licensecheck.StateRejected}, expiry, true, false},
	}
	for name, c := range cases {
		err := lockAt(c.posture, c.now)
		if got := errors.Is(err, apperrors.ErrLicenseLapsed); got != c.lapsed {
			t.Errorf("%s: Lock = %v, lapsed %v, want %v", name, err, got, c.lapsed)
		}
		period, readOnly := errors.AsType[*licensecheck.ReadOnlyPeriod](err)
		if readOnly != c.readOnly {
			t.Errorf("%s: Lock = %v, read-only %v, want %v", name, err, readOnly, c.readOnly)
		}
		if readOnly && !period.Until.Equal(until) {
			t.Errorf("%s: the period ends %v, want %v", name, period.Until, until)
		}
	}
}

// The module's in_grace locks even where its expiry did not come through, so a
// license the module calls lapsed never reads as current.
func TestALicenseTheModuleCallsInGraceIsLapsed(t *testing.T) {
	posture := licensecheck.Posture{State: licensecheck.StateValid, License: licensecheck.License{InGrace: true}}
	if err := lockAt(posture, clocktest.Now(t)); !errors.Is(err, apperrors.ErrLicenseLapsed) {
		t.Errorf("Lock = %v, want %v", err, apperrors.ErrLicenseLapsed)
	}
}

// A key entered inside the period lifts the lock on the next read, with no
// restart: the posture is read at call time.
func TestAKeyEnteredInThePeriodLiftsTheLockAtOnce(t *testing.T) {
	expiry := clocktest.Now(t)
	now := expiry.Add(licensecheck.ReadOnlyLength / 2)
	posture := validUntil(expiry)
	trial := New(nil, runtimeenv.Production, func() licensecheck.Posture { return posture }, func() time.Time { return now })

	if err := trial.Lock(context.Background()); !errors.Is(err, apperrors.ErrLicenseLapsed) {
		t.Fatalf("Lock before the new key = %v, want %v", err, apperrors.ErrLicenseLapsed)
	}
	posture = validUntil(now.AddDate(1, 0, 0))
	if err := trial.Lock(context.Background()); err != nil {
		t.Errorf("Lock after the new key = %v, want nil", err)
	}
}

// Capture runs through the read-only period and waits once it ends. Every
// other lane waits from the expiry on.
func TestCaptureRunsThroughTheReadOnlyPeriodOnly(t *testing.T) {
	expiry := clocktest.Now(t)
	until := expiry.Add(licensecheck.ReadOnlyLength)
	cases := map[string]struct {
		now           time.Time
		paused        bool
		capturePaused bool
	}{
		"before expiry":                  {expiry.Add(-time.Nanosecond), false, false},
		"last instant of the period":     {until.Add(-time.Nanosecond), true, false},
		"first instant after the period": {until, true, true},
	}
	for name, c := range cases {
		trial := New(nil, runtimeenv.Production, func() licensecheck.Posture { return validUntil(expiry) }, func() time.Time { return c.now })
		if got := trial.Paused(slog.New(slog.DiscardHandler))(context.Background()); got != c.paused {
			t.Errorf("%s: Paused = %v, want %v", name, got, c.paused)
		}
		if got := trial.CapturePaused(slog.New(slog.DiscardHandler))(context.Background()); got != c.capturePaused {
			t.Errorf("%s: CapturePaused = %v, want %v", name, got, c.capturePaused)
		}
	}
}

// Lock decides on one posture read. A posture that turns from no license to a
// refused one between two reads must not let an ended trial through unlocked.
func TestLockDecidesOnOnePostureRead(t *testing.T) {
	reads := 0
	posture := func() licensecheck.Posture {
		reads++
		if reads == 1 {
			return licensecheck.Posture{State: licensecheck.StateAbsent}
		}
		return licensecheck.Posture{State: licensecheck.StateRejected}
	}
	started := clocktest.Now(t)
	ended := started.Add(licensecheck.TrialLength)
	trial := New(nil, runtimeenv.Production, posture, func() time.Time { return ended })
	trial.started.Store(&started)

	if err := trial.Lock(context.Background()); !errors.Is(err, apperrors.ErrTrialEnded) {
		t.Errorf("Lock = %v, want %v", err, apperrors.ErrTrialEnded)
	}
	if reads != 1 {
		t.Errorf("Lock read the posture %d times, want 1", reads)
	}
}

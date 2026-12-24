// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package installtrial answers the trial of a production installation that has
// no license, and whether the installation is locked. Its two inputs live in
// different layers: the license posture is platform's, and the start is the
// creation time of the first company.
package installtrial

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/runtimeenv"
)

// Trial answers whether this installation runs on its trial, and whether that
// trial has ended. Both serving roles hold one, so the api and the worker lock
// on the same day.
type Trial struct {
	pool    *pgxpool.Pool
	env     runtimeenv.Environment
	posture func() licensecheck.Posture
	now     func() time.Time
	// started caches the start once a workspace exists. It never changes after
	// that, so only an installation not yet set up reads the table again.
	started atomic.Pointer[time.Time]
}

// New reads the license posture at call time, so a key entered while the
// process runs ends the trial without a restart.
func New(pool *pgxpool.Pool, env runtimeenv.Environment, posture func() licensecheck.Posture, now func() time.Time) *Trial {
	return &Trial{pool: pool, env: env, posture: posture, now: now}
}

// Contract is the trial as the entitlement read reports it, or nil when the
// installation runs on none.
func (t *Trial) Contract(ctx context.Context) (*identityapi.LicenseTrial, error) {
	trial, ok, err := t.Current(ctx)
	if err != nil || !ok {
		return nil, err
	}
	return &identityapi.LicenseTrial{StartedAt: trial.StartedAt, EndsAt: trial.EndsAt(), Ended: trial.Ended(t.now())}, nil
}

// Current answers the trial this installation runs on. ok is false when it runs
// on none. That is a configured license (valid or refused), a development or
// test installation, or one with no workspace yet.
func (t *Trial) Current(ctx context.Context) (licensecheck.Trial, bool, error) {
	if t == nil {
		return licensecheck.Trial{}, false, nil
	}
	return t.currentUnder(ctx, t.posture())
}

// currentUnder is Current judged against one posture snapshot, so a caller that
// already read the posture decides on the same one.
func (t *Trial) currentUnder(ctx context.Context, posture licensecheck.Posture) (licensecheck.Trial, bool, error) {
	if t.env.IsNonProduction() || posture.State != licensecheck.StateAbsent {
		return licensecheck.Trial{}, false, nil
	}
	start, ok, err := t.start(ctx)
	if err != nil || !ok {
		return licensecheck.Trial{}, false, err
	}
	return licensecheck.Trial{StartedAt: start}, true, nil
}

// Ended reports whether this installation's trial is over.
func (t *Trial) Ended(ctx context.Context) (bool, error) {
	trial, ok, err := t.Current(ctx)
	if err != nil || !ok {
		return false, err
	}
	return trial.Ended(t.now()), nil
}

// Lock answers why this installation refuses a change, and nil when it does
// not. apperrors.ErrLicenseLapsed is a license refused or past its expiry; in
// the read-only period after the expiry it is a *licensecheck.ReadOnlyPeriod.
// apperrors.ErrTrialEnded is an unlicensed installation whose trial is over.
// Any other error is a failed read.
func (t *Trial) Lock(ctx context.Context) error {
	if t == nil {
		return nil
	}
	posture := t.posture()
	now := t.now()
	if lapse := lapseOf(posture, now); lapse != nil {
		return lapse
	}
	trial, ok, err := t.currentUnder(ctx, posture)
	if err != nil {
		return err
	}
	if ok && trial.Ended(now) {
		return apperrors.ErrTrialEnded
	}
	return nil
}

// lapseOf answers the lock a license puts on the installation at now, and nil
// when it puts none. Expiry is judged on now and not on the module's in_grace,
// which is only as fresh as the last re-check. A refused license leaves no
// read-only period: it is past the grace period, or it was never valid.
func lapseOf(posture licensecheck.Posture, now time.Time) error {
	license := posture.License
	switch {
	case posture.State == licensecheck.StateRejected:
		return apperrors.ErrLicenseLapsed
	case posture.State != licensecheck.StateValid || !expired(license, now):
		return nil
	case now.Before(license.ReadOnlyUntil()):
		return &licensecheck.ReadOnlyPeriod{Until: license.ReadOnlyUntil()}
	}
	return apperrors.ErrLicenseLapsed
}

func expired(license licensecheck.License, now time.Time) bool {
	return license.InGrace || (!license.Expiry.IsZero() && !now.Before(license.Expiry))
}

// Paused is the question every background lane asks before it works. A lane
// waits under every lock, the read-only period included. A failed read does
// not pause: the lane meets the same database failure and reports it.
func (t *Trial) Paused(log *slog.Logger) func(context.Context) bool {
	return t.pausedWhen(log, func(error) bool { return true })
}

// CapturePaused is Paused for inbound mail and calendar capture. Capture goes
// on through the read-only period, so records keep what arrives in it.
func (t *Trial) CapturePaused(log *slog.Logger) func(context.Context) bool {
	return t.pausedWhen(log, func(lock error) bool {
		_, readOnly := errors.AsType[*licensecheck.ReadOnlyPeriod](lock)
		return !readOnly
	})
}

func (t *Trial) pausedWhen(log *slog.Logger, pauses func(lock error) bool) func(context.Context) bool {
	return func(ctx context.Context) bool {
		err := t.Lock(ctx)
		if errors.Is(err, apperrors.ErrLicenseLapsed) || errors.Is(err, apperrors.ErrTrialEnded) {
			return pauses(err)
		}
		if err != nil {
			log.WarnContext(ctx, "reading whether the installation is locked failed", "err", err)
		}
		return false
	}
}

// start is the creation time of the installation's first company, archived
// ones included. Archiving the workspace and creating another begins no second
// trial.
func (t *Trial) start(ctx context.Context) (time.Time, bool, error) {
	if cached := t.started.Load(); cached != nil {
		return *cached, true, nil
	}
	var trial storekit.InstallationTrial
	var found bool
	if err := database.WithInfraTx(ctx, t.pool, func(tx pgx.Tx) error {
		var err error
		trial, found, err = storekit.InstallationStateTx[storekit.InstallationTrial](ctx, tx, storekit.StateInstallationTrial)
		return err
	}); err != nil {
		return time.Time{}, false, fmt.Errorf("installtrial: reading when the trial started: %w", err)
	}
	if !found {
		return time.Time{}, false, nil
	}
	t.started.Store(&trial.StartedAt)
	return trial.StartedAt, true, nil
}

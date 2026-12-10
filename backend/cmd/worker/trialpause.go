// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/installtrial"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/runtimeenv"
)

// lockedRecheck is how often a locked worker reads the license again. The api
// re-checks the moment an admin enters a key; this role learns of it here.
const lockedRecheck = 5 * time.Minute

type workPauseKey struct{}

// workPauses are the two questions a lane asks before it works: is this
// installation locked, and, for inbound capture, is it locked past the
// read-only period?
type workPauses struct {
	all, capture func(context.Context) bool
}

// pauseAfterTrial binds the question every lane and job asks before it works:
// is this installation locked? It rides the context because every lane is
// started on it, and a parameter would thread through each one. The daily
// re-check is what lets a license that expires while the worker runs lock it.
func pauseAfterTrial(ctx context.Context, pool *pgxpool.Pool, license *licensecheck.Watcher, env runtimeenv.Environment, log *slog.Logger) context.Context {
	trial := installtrial.New(pool, env, license.Posture, time.Now)
	pauses := workPauses{all: trial.Paused(log), capture: trial.CapturePaused(log)}
	go license.RunRecheck(ctx)
	go recheckWhileLocked(ctx, license, pauses.all)
	return context.WithValue(ctx, workPauseKey{}, pauses)
}

// workPause is the pause pauseAfterTrial bound, or nil for a context without
// one, which never pauses.
func workPause(ctx context.Context) func(context.Context) bool {
	pauses, _ := ctx.Value(workPauseKey{}).(workPauses)
	return pauses.all
}

// capturePause is workPause for inbound mail and calendar capture, which goes
// on through the read-only period.
func capturePause(ctx context.Context) func(context.Context) bool {
	pauses, _ := ctx.Value(workPauseKey{}).(workPauses)
	return pauses.capture
}

// recheckWhileLocked re-reads the license while the worker is paused, so a key
// sealed through the api resumes this role without a restart.
func recheckWhileLocked(ctx context.Context, license *licensecheck.Watcher, paused func(context.Context) bool) {
	ticker := time.NewTicker(lockedRecheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if paused(ctx) {
				//craft:ignore swallowed-errors Recheck logs its own fault and keeps the last posture; the loop has nobody to tell
				_ = license.Recheck(ctx)
			}
		}
	}
}

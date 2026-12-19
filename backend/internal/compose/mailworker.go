// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func mailPressure(db *database.DB) bool {
	s := db.Pool().Stat()
	return s.AcquiredConns()*5 >= s.MaxConns()*4
}

func drainOwnerMail(ctx context.Context, db *database.DB, route *mailRoute, pressure func(*database.DB) bool) error {
	if !capture.MailQueueEnabled(ctx) || pressure(db) {
		return nil
	}
	var leases []capture.MailLease
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		leases, err = capture.ClaimOwnerMail(ctx, tx)
		return err
	}); err != nil {
		return err
	}
	store := activities.NewStore(db)

	for _, l := range leases {
		if pressure(db) {
			break
		}
		start := time.Now()
		stop, err := assessOwnerMail(ctx, db, store, route, l, start)
		switch {
		case errors.Is(err, apperrors.ErrNotFound), errors.Is(err, apperrors.ErrPermissionDenied):
			stop = mailBlocked
		case errors.Is(err, apperrors.ErrConflict):
			stop = "stale"
		case err != nil:
			stop = mailFailed
		}
		done := err == nil && (stop == mailAccepted || stop == "reuse" || stop == mailLocal)
		if err := db.Tx(ctx, func(tx pgx.Tx) error { return l.Checkpoint(ctx, tx, done) }); err != nil {
			stop = "checkpoint_failed"
		}
		slog.InfoContext(ctx, "mail assessment", "result", stop, "queue_seconds", start.Sub(l.Imported).Seconds(), "latency_ms", time.Since(start).Milliseconds())
	}
	return ctx.Err()
}

func assessOwnerMail(ctx context.Context, db *database.DB, store *activities.Store, route *mailRoute, l capture.MailLease, now time.Time) (string, error) {
	work, err := agentFor(ctx, identityServiceFor(db), l.Reader, "agent:mail_assessment")
	if err != nil {
		return mailBlocked, err
	}
	ctx = work
	s, err := store.MailSnapshot(ctx, l.Activity)
	if err != nil {
		return mailBlocked, err
	}
	decision := route.assess(ctx, s, now)
	if decision.Stop == "disabled" && route.owner != nil && s.Evidence.Delivery.Original {
		call, cancel := context.WithDeadline(ctx, l.Until)
		defer cancel()
		decision, err = runOwnerAssessment(call, route.owner, s, l.Activity, now, func() error {
			live, err := store.MailSnapshot(call, l.Activity)
			if err != nil {
				return err
			}
			if live.Version != s.Version || live.Evidence.Digest != s.Evidence.Digest || live.SourceVersion != s.SourceVersion {
				return apperrors.ErrConflict
			}
			return call.Err()
		})
		if err != nil {
			return mailFailed, err
		}
		ctx = call
	}
	if decision.Stop != mailAccepted && decision.Stop != mailLocal {
		return decision.Stop, nil
	}
	key := activities.MailDecisionKey{Digest: s.Evidence.Digest, Version: s.Version}
	return decision.Stop, store.SaveMailPrediction(ctx, l.Activity, key, decision.Assessment)
}

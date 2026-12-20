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
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

const (
	mailSpent      = "already_attempted"
	mailIneligible = "ineligible"
)

var errReviewSpent = errors.New("mail revision already attempted")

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
		done := err == nil && (stop == mailAccepted || stop == "reuse" || stop == mailLocal || stop == mailSpent || stop == mailIneligible)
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
	if decision.Stop == "disabled" && route.owner != nil {
		return reviewOwnerMail(ctx, db, store, route.owner, l, s, now)
	}
	return saveOwnerResult(ctx, store, l, s, decision)
}

func sameMailRevision(live, saved activities.MailSnapshot) bool {
	return live.Version == saved.Version && live.SourceVersion == saved.SourceVersion && live.Evidence.Digest == saved.Evidence.Digest
}

func reviewOwnerMail(ctx context.Context, db *database.DB, store *activities.Store, brain completer, l capture.MailLease, s activities.MailSnapshot, now time.Time) (string, error) {
	if !s.Evidence.Delivery.Original {
		return mailIneligible, nil
	}
	call, cancel := context.WithDeadline(ctx, l.Until)
	defer cancel()
	checks := 0
	reserved := false
	digest := s.Evidence.Digest
	decision, err := runOwnerAssessment(call, brain, s, l.Activity, now, func() error {
		live, err := store.MailSnapshot(call, l.Activity)
		if err != nil {
			return err
		}
		if !sameMailRevision(live, s) {
			return apperrors.ErrConflict
		}
		checks++
		if checks == 1 {
			if err := db.Tx(call, func(tx pgx.Tx) error {
				var err error
				reserved, err = l.ReserveReview(call, tx, digest)
				return err
			}); err != nil {
				return err
			}
			if !reserved {
				return errReviewSpent
			}
		}
		if err := call.Err(); err != nil && checks == 1 {
			return errors.Join(ai.ErrMailNotAttempted, err)
		}
		return call.Err()
	})
	if errors.Is(err, errReviewSpent) {
		return mailSpent, nil
	}
	if err != nil {
		if reserved && checks == 1 && errors.Is(err, ai.ErrMailNotAttempted) {
			cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer stop()
			release := db.Tx(cleanup, func(tx pgx.Tx) error { return l.ReleaseReview(cleanup, tx, digest) })
			return mailBlocked, errors.Join(err, release)
		}
		return mailFailed, err
	}
	return saveOwnerResult(call, store, l, s, decision)
}

func saveOwnerResult(ctx context.Context, store *activities.Store, l capture.MailLease, s activities.MailSnapshot, decision mailResult) (string, error) {
	if decision.Stop != mailAccepted && decision.Stop != mailLocal {
		return decision.Stop, nil
	}
	key := activities.MailDecisionKey{Digest: s.Evidence.Digest, Version: s.Version}
	return decision.Stop, store.SaveMailPrediction(ctx, l.Activity, key, decision.Assessment)
}

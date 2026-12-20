// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

const (
	mailWaiting    = "waiting_for_body"
	mailIncomplete = "incomplete"
	mailSpent      = "already_attempted"
	mailIneligible = "ineligible"
)

var errReviewSpent = errors.New("mail revision already attempted")

func mailPressure(db *database.DB) bool {
	s := db.Pool().Stat()
	return s.AcquiredConns()*5 >= s.MaxConns()*4
}

func drainOwnerMail(ctx context.Context, db *database.DB, owner completer, pressure func(*database.DB) bool) error {
	if !capture.MailQueueEnabled(ctx) || pressure(db) {
		return nil
	}
	var leases []capture.MailLease
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		leases, err = capture.PendingOwnerMail(ctx, tx)
		return err
	}); err != nil {
		return err
	}
	store := activities.NewStore(db)

	users := identityServiceFor(db)
	for _, l := range leases {
		if pressure(db) || ctx.Err() != nil {
			break
		}
		start := time.Now()
		reader := ctx
		var authErr error
		err := db.Tx(ctx, func(tx pgx.Tx) error {
			reader, authErr = agentForTx(users, l.Reader, "agent:mail_assessment")(ctx, tx)
			if authErr != nil && !mailAccessDenied(authErr) {
				return authErr
			}
			return l.Claim(ctx, tx)
		})
		if errors.Is(err, apperrors.ErrConflict) {
			continue
		}
		if err != nil {
			return err
		}
		stop, err := mailBlocked, authErr
		if err == nil {
			stop, err = assessOwnerMail(reader, db, store, owner, l, start)
		}
		stop, disposition := mailOutcome(stop, err)
		if err := db.Tx(ctx, func(tx pgx.Tx) error { return l.Checkpoint(ctx, tx, disposition) }); err != nil {
			return err
		}
		level, cause := slog.LevelInfo, ""
		if stop == mailFailed {
			// Provider errors can quote private content. Only log a vetted category.
			level, cause = slog.LevelError, jobs.ClassFor(err)
			if cause == "" {
				cause = fmt.Sprintf("%T", err)
			}
		}
		slog.Log(ctx, level, "mail assessment", "cause", cause, "result", stop, "queue_seconds", start.Sub(l.Imported).Seconds(), "latency_ms", time.Since(start).Milliseconds())
	}
	return ctx.Err()
}

func mailAccessDenied(err error) bool {
	return errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied)
}

func mailOutcome(stop string, err error) (string, capture.MailDisposition) {
	switch {
	case mailAccessDenied(err), errors.Is(err, ai.ErrMailNotAttempted):
		return mailBlocked, capture.RetryMail
	case errors.Is(err, apperrors.ErrConflict):
		return "stale", capture.RetryMail
	case err != nil:
		return mailFailed, capture.RetryMail
	}
	switch stop {
	case mailWaiting:
		return stop, capture.WaitForMail
	case mailAccepted, "reuse", mailLocal, mailSpent, mailIneligible:
		return stop, capture.FinishMail
	}
	return stop, capture.RetryMail
}

func assessOwnerMail(ctx context.Context, db *database.DB, store *activities.Store, owner completer, l capture.MailLease, now time.Time) (string, error) {
	s, err := store.MailSnapshot(ctx, l.Activity)
	if err != nil {
		return mailBlocked, err
	}
	decision := localMail(s, now)
	if decision.Stop == mailDisabled && owner != nil {
		return reviewOwnerMail(ctx, db, store, owner, l, s, now)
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
			if release != nil {
				return mailFailed, fmt.Errorf("return unused mail review after %v: %w", err, release)
			}
			return mailBlocked, err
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

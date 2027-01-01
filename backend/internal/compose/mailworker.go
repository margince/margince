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
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	mailStale      = "stale"
	mailWaiting    = "waiting_for_body"
	mailIncomplete = "incomplete"
	mailSpent      = "already_attempted"
	mailIneligible = "ineligible"
)

var errReviewSpent = errors.New("mail revision already attempted")

func drainOwnerMail(ctx context.Context, db *database.DB, owner completer, pressure func(*database.DB) bool) error {
	leases, err := capture.DueOwnerMail(ctx, db, pressure)
	if err != nil || len(leases) == 0 {
		return err
	}
	store := activities.NewStore(db).WithMailInstructions(presentMailInstructions(db))
	users := identityServiceFor(db)
	for _, l := range leases {
		if pressure(db) || ctx.Err() != nil {
			break
		}
		if err := processOwnerMail(ctx, db, users, store, owner, l); err != nil && !errors.Is(err, apperrors.ErrConflict) {
			return err
		}
	}
	return ctx.Err()
}

func processOwnerMail(ctx context.Context, db *database.DB, users *identity.Service, store *activities.Store, owner completer, l capture.MailLease) error {
	// Each attempt needs its own trace because the job context spans a batch.
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	start := time.Now()
	reader := ctx
	var snapshot activities.MailSnapshot
	var policy mailChoice
	var claimed bool
	var stop string
	var itemErr error
	err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		reader, err = agentForTx(users, l.Reader, "agent:mail_assessment")(ctx, tx)
		if err != nil {
			if mailAccessDenied(err) {
				itemErr = err
			}
			return err
		}
		policy, err = loadMailChoice(ctx, tx, l.Reader, false)
		if err != nil {
			return err
		}
		state := policy.resolve(currentLimits(ctx, mailWorkRights(reader)))
		if !state.Assessment.Allowed {
			stop = mailBlocked
			return l.Checkpoint(ctx, tx, capture.RetryMail)
		}
		held := database.WithHeldTx(reader, tx)
		snapshot, itemErr = store.MailSnapshot(held, l.Activity)
		if itemErr != nil {
			return itemErr
		}
		decision := localMail(snapshot, start)
		if decision.Stop == mailDisabled && owner != nil && state.Model.Allowed {
			if snapshot.Evidence.Delivery.Original {
				claimed = true
				return l.Claim(ctx, tx)
			}
			decision.Stop = mailIneligible
		}
		stop, itemErr = saveOwnerResult(held, store, l, snapshot, decision)
		if itemErr != nil {
			return itemErr
		}
		_, disposition := mailOutcome(stop, nil)
		return l.Checkpoint(ctx, tx, disposition)
	})
	if itemErr != nil || (claimed && err == nil) {
		if claimed {
			stop, itemErr = reviewOwnerMail(reader, db, store, owner, l, snapshot, start)
		}
		var disposition capture.MailDisposition
		stop, disposition = mailOutcome(stop, itemErr)
		err = db.Tx(ctx, func(tx pgx.Tx) error { return l.Checkpoint(ctx, tx, disposition) })
	}
	if err != nil && stop != mailFailed {
		stop, _ = mailOutcome("", err)
		itemErr = err
	}
	logMailResult(ctx, l, start, stop, itemErr)
	recordMailAttempt(ctx, db, string(PrivateAssessment), stop, policy.Revision, start)
	return err
}

func logMailResult(ctx context.Context, l capture.MailLease, start time.Time, stop string, err error) {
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

func mailAccessDenied(err error) bool {
	return errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied)
}

func mailOutcome(stop string, err error) (string, capture.MailDisposition) {
	switch {
	case errors.Is(err, errMailPaused), mailAccessDenied(err), errors.Is(err, ai.ErrMailNotAttempted):
		return mailBlocked, capture.RetryMail
	case errors.Is(err, apperrors.ErrConflict):
		return mailStale, capture.RetryMail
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
	guidance, err := ownGuidance(call, db)
	if err != nil {
		return mailFailed, err
	}
	key := mailReviewKey(s.Evidence.Digest, applicableGuidance(s, guidance))
	decision, err := runOwnerAssessmentFor(call, brain, s, l.Activity, now, func() error {
		checks++
		err := withCurrentMailPolicy(call, db, l.Reader, func(held context.Context, tx pgx.Tx) error {
			live, err := store.MailSnapshot(held, l.Activity)
			if err != nil {
				return err
			}
			if !sameMailRevision(live, s) {
				return apperrors.ErrConflict
			}
			if checks == 1 {
				reserved, err = l.ReserveReview(held, tx, key)
			}
			return err
		})
		if err != nil {
			return err
		}
		if checks == 1 {
			if !reserved {
				return errReviewSpent
			}
		}
		if err := call.Err(); err != nil && checks == 1 {
			return errors.Join(ai.ErrMailNotAttempted, err)
		}
		return call.Err()
	}, guidance)
	if errors.Is(err, errReviewSpent) {
		return mailSpent, nil
	}
	stop := mailFailed
	if err == nil {
		err = withCurrentMailPolicy(call, db, l.Reader, func(held context.Context, tx pgx.Tx) error {
			var saveErr error
			stop, saveErr = saveOwnerResult(held, store, l, s, decision)
			return saveErr
		})
	}
	if reserved && (errors.Is(err, errMailPaused) || checks == 1 && errors.Is(err, ai.ErrMailNotAttempted)) {
		cleanup, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelCleanup()
		if release := db.Tx(cleanup, func(tx pgx.Tx) error { return l.ReleaseReview(cleanup, tx, key) }); release != nil {
			return mailFailed, fmt.Errorf("return mail review after %v: %w", err, release)
		}
		return mailBlocked, err
	}
	return stop, err
}

func saveOwnerResult(ctx context.Context, store *activities.Store, l capture.MailLease, s activities.MailSnapshot, decision mailResult) (string, error) {
	if decision.Stop != mailAccepted && decision.Stop != mailLocal {
		return decision.Stop, nil
	}
	key := activities.MailDecisionKey{Digest: s.Evidence.Digest, Version: s.Version}
	return decision.Stop, store.SaveMailPrediction(ctx, l.Activity, key, decision.Assessment)
}

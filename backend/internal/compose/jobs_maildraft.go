// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// mailDraftRetentionActor is the principal the pass's audit rows carry.
const mailDraftRetentionActor = "system:mail_draft_retention"

// mailDraftRetentionBatch bounds one pass, for the reason storedObjectReapBatch
// does: a capped pass that leaves a backlog behind is picked up by the next
// hourly one, and each pass commits what it deleted before the job's timeout
// could cancel it.
const mailDraftRetentionBatch = 500

// MailDraftRetentionArgs schedules one purge of drafts unsaved within activities.MailDraftRetention
// and of chat screenshots unfiled within activities.HeldChatScreenshotRetention.
type MailDraftRetentionArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (MailDraftRetentionArgs) Kind() string { return "mail_draft_retention" }

// InsertOpts carries the attempt cap the declaration publishes, because the
// periodic insert supplies uniqueness and no attempt policy of its own.
func (MailDraftRetentionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByState: activeSweepStates},
	}
}

// retentionPurge deletes at most limit expired rows and answers how many it took.
type retentionPurge func(ctx context.Context, limit int) (int, error)

type mailDraftRetentionWorker struct {
	purgeDrafts      retentionPurge
	purgeScreenshots retentionPurge
	identity         *identity.Service
	log              *slog.Logger
}

// Work runs both purges even when one fails, so a failing draft purge cannot
// keep held screenshots past the deletion the contract promises.
func (w *mailDraftRetentionWorker) Work(ctx context.Context, _ *river.Job[MailDraftRetentionArgs]) error {
	wsCtx := principal.SystemActing(ctx, mailDraftRetentionActor)
	purged, draftErr := w.purgeDrafts(wsCtx, mailDraftRetentionBatch)
	screenshots, shotErr := w.purgeScreenshots(wsCtx, mailDraftRetentionBatch)
	if purged+screenshots > 0 {
		w.log.InfoContext(wsCtx, "mail draft retention: unsaved work purged", "drafts", purged, "screenshots", screenshots)
	}
	return jobs.FaultContext(ctx, errors.Join(draftErr, shotErr))
}

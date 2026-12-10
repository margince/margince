// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/unsend"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// sendEmailDeliveryField is the key of SendEmailArgs.DeliveryID in the queued
// job's arguments, which is how a delivery finds its job.
const sendEmailDeliveryField = "delivery_id"

// queuedDeliveryJobs is the api role's handle on the attempts the delivery
// stager queued.
type queuedDeliveryJobs interface {
	queuedSendJobs() commsStager
}

// queuedSendJobs moves the queued attempt of a delivery through the runner the
// stager enqueued it with, so no second job is ever inserted.
func (s commsStager) queuedSendJobs() commsStager { return s }

func (s commsStager) RunNowTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error) {
	return s.runner.RunQueuedNowTx(ctx, tx, SendEmailArgs{}.Kind(), sendEmailDeliveryField, delivery)
}

func (s commsStager) CancelTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error) {
	return s.runner.CancelQueuedTx(ctx, tx, SendEmailArgs{}.Kind(), sendEmailDeliveryField, delivery)
}

func (s commsStager) RunningTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error) {
	return jobs.IsRunningTx(ctx, tx, SendEmailArgs{DeliveryID: delivery.String()})
}

// EnqueueTx queues a fresh attempt the way StageTx queues the first one.
func (s commsStager) EnqueueTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) error {
	return s.runner.EnqueueTx(ctx, tx, SendEmailArgs{DeliveryID: delivery.String()}, sendInsertOpts())
}

// NewUnsend builds "Try again now" and "Cancel sending" over the same job
// runner the delivery stager queues with. It returns nil for a role whose
// delivery machinery holds no runner, which serves neither verb.
func NewUnsend(pool *pgxpool.Pool, send SendPath) *unsend.Service {
	queued, ok := send.Delivery.(queuedDeliveryJobs)
	if !ok {
		return nil
	}
	db := InstallationDB(pool)
	return &unsend.Service{
		Sends:      sendStore(pool, send),
		Deliveries: comms.NewStore(db, time.Now, activities.NewStore(db)),
		Leases:     consentGateFor(pool),
		Jobs:       queued.queuedSendJobs(),
		DB:         db,
	}
}

// unsendHandlers shadows the generated stubs for the two delivery verbs.
type unsendHandlers struct{ unsend.Handlers }

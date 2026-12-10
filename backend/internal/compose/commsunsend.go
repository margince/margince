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
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// sendEmailDeliveryField is the key of SendEmailArgs.DeliveryID in the queued
// job's arguments, which is how a delivery finds its job.
const sendEmailDeliveryField = "delivery_id"

// queuedDeliveryJobs is the api role's handle on the attempts the delivery
// stager queued.
type queuedDeliveryJobs interface {
	queuedSendJobs() unsend.DeliveryJobs
}

// queuedSendJobs moves the queued attempt of a delivery through the runner the
// stager enqueued it with, so no second job is ever inserted.
func (s commsStager) queuedSendJobs() unsend.DeliveryJobs { return s }

func (s commsStager) RunNowTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error) {
	return s.runner.RunQueuedNowTx(ctx, tx, SendEmailArgs{}.Kind(), sendEmailDeliveryField, delivery)
}

func (s commsStager) CancelTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error) {
	return s.runner.CancelQueuedTx(ctx, tx, SendEmailArgs{}.Kind(), sendEmailDeliveryField, delivery)
}

// newUnsendHandlers builds "Try again now" and "Cancel sending" over the same
// job runner the delivery stager queues with. A role whose delivery machinery
// holds no runner serves neither, and both answer not-implemented.
func newUnsendHandlers(pool *pgxpool.Pool, send SendPath) unsendHandlers {
	queued, ok := send.Delivery.(queuedDeliveryJobs)
	if !ok {
		return unsendHandlers{}
	}
	db := InstallationDB(pool)
	return unsendHandlers{unsend.Handlers{Unsend: &unsend.Service{
		Sends:      sendStore(pool, send),
		Deliveries: comms.NewStore(db, time.Now, activities.NewStore(db)),
		Leases:     consentGateFor(pool),
		Jobs:       queued.queuedSendJobs(),
		DB:         db,
	}}}
}

// unsendHandlers shadows the generated stubs for the two delivery verbs.
type unsendHandlers struct{ unsend.Handlers }

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The WhatsApp webhook edge's job and wiring. The edge itself, and the worker
// that reads a stored item back, live in whatsappedge.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/whatsappedge"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WhatsAppIngestArgs names one webhook item the edge stored. The worker reads
// the item back by RawCaptureID.
type WhatsAppIngestArgs struct {
	ConnectionID ids.UUID `json:"connection_id"`
	RawCaptureID ids.UUID `json:"raw_capture_id"`
}

// Kind is the stable job identifier River persists in river_job.
func (WhatsAppIngestArgs) Kind() string { return "whatsapp_ingest" }

// RawCapture names the stored item.
func (a WhatsAppIngestArgs) RawCapture() ids.UUID { return a.RawCaptureID }

// Connection names the connection the item was stored under.
func (a WhatsAppIngestArgs) Connection() ids.UUID { return a.ConnectionID }

// whatsAppUndelivered marks a reply as the WhatsApp connector, the actor its
// filed messages carry, because Meta's webhook request has no signed-in user.
type whatsAppUndelivered struct{ store *comms.Store }

func (u whatsAppUndelivered) RecordChatUndelivered(ctx context.Context, report comms.ChatUndelivered) (bool, error) {
	return u.store.RecordChatUndelivered(principal.WithActor(ctx, chatChannelPrincipal(whatsapp.CapturedBy)), report)
}

// WithWhatsAppEdge composes Meta's webhook for WhatsApp Business: a delivery stores each item
// and queues its ingest through inserter. The vault is read per call, so it may precede WithKeyvault.
func WithWhatsAppEdge(inserter *jobs.Runner) Option {
	return func(s *Server, pool *pgxpool.Pool) {
		s.channelHandlers = s.WithChatRetry(chatEventRetry(inserter))
		db := InstallationDB(pool)
		s.whatsAppEventHandlers = capture.NewWhatsAppEventHandlers(&whatsappedge.Receiver{
			Endpoints: capture.NewWhatsAppEdge(db, func() keyvault.Vault { return s.vault }, s.log),
			DB:        db,
			Inserter:  inserter,
			Job: func(workspace, connection, rawCapture ids.UUID) river.JobArgs {
				return WhatsAppIngestArgs{ConnectionID: connection, RawCaptureID: rawCapture}
			},
			MaxAttempts: oneOffJobMaxAttempts,
			Undelivered: whatsAppUndelivered{store: comms.NewStore(db, time.Now, activities.NewStore(db))},
			Log:         s.log,
		}).WithSetupChecks(s.setupMarks.Checks(s.log))
	}
}

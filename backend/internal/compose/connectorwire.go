// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The connection row on the wire.
//
// It lives beside its handlers rather than inside them: connectors.go is the
// routes, and one mapping read by every one of them is the file's own concern
// rather than any single route's.

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/capturehealth"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
)

// toContractConnection maps a registry connection row onto the wire shape.
// Storage now uses the contract's own status vocabulary (CAP-DDL-2 reconciled
// capture_connection to it), so status is a straight cast — no translation. The
// credential is never present.
func toContractConnection(v capture.ConnectionView) connectorsapi.CaptureConnection {
	c := connectorsapi.CaptureConnection{
		Id:             openapi_types.UUID(v.ID),
		Provider:       connectorsapi.CaptureConnectionProvider(v.Provider),
		Status:         connectorsapi.CaptureConnectionStatus(v.Status),
		Scopes:         v.ProviderScopes,
		WatchExpiresAt: v.WatchExpiresAt,
		AccountLabel:   v.AccountLabel,
		DefaultSender:  &v.DefaultSender,
		// Carried as the pointer it is: null on the wire is this mailbox
		// following the tenant default, not a field the read forgot.
		SignatureEnrichEnabled: v.SignatureEnrichEnabled,
		MailPosture:            postureOnWire(v.MailPosture),
		ContextTag:             contextTagOnWire(v.ContextTag),
		HistoryBaseline:        historyBaselineOnWire(v.HistoryBaseline),
		HistoryNarrowing:       capturehealth.HistoryNarrowingOf(v.HistoryNarrowing),
		CanBackfill:            v.CanBackfill,
	}
	if v.Concern != "" {
		kind := commonapi.CaptureConcernKind(v.Concern)
		c.Concern = &kind
		c.ConcernSince = v.ConcernSince
	}
	if c.Scopes == nil {
		c.Scopes = []string{}
	}
	if len(v.Cursor) > 0 {
		s := string(v.Cursor)
		c.SyncCursor = &s
	}
	c.LastSyncedAt = v.LastSyncedAt
	c.LastSuccessAt = v.LastSuccessAt
	c.LastSyncErrorClass = v.LastErrorClass
	c.SyncFailingSince = v.FailingSince
	c.NextSyncDueAt = v.NextSyncDueAt
	bf := backfillStatusPayload(v.Backfill)
	c.Backfill = &bf
	c.UnreadPeriod = capturehealth.UnreadPeriodOf(v.UnreadFrom, v.UnreadTo, v.Recovering)
	return c
}

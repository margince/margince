// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The audit half of the write shape for capture's own lifecycle records — the
// connector connection a human grants and withdraws. Every mutation of these
// rows is somebody's deliberate act over their mailbox, which is exactly the
// kind of change the audit spine exists to attribute.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// captureConnectionObject names the connector connection in the audit trail.
const captureConnectionObject = "capture_connection"

// auditLifecycle writes one lifecycle mutation's audit row in its transaction.
// A messaging account also emits channel_connection.changed under that row; a
// mailbox stays audit-only, as the catalog has no type for it (EVT-NOEVT-3).
//
// before is nil on create. Neither image carries credentials: the vault holds
// the secret, and the audit trail must not become a second copy.
func auditLifecycle(ctx context.Context, tx pgx.Tx, verb, object string, id ids.UUID, before, after map[string]any) error {
	auditID, err := storekit.Audit(ctx, tx, verb, object, id, before, after)
	if err != nil {
		return fmt.Errorf("capture: auditing the %s of %s %s: %w", verb, object, id, err)
	}
	if object != channelConnectionObject {
		return nil
	}
	event := crmcontracts.InternalEventChannelConnectionChanged{Change: channelConnectionChange(verb, before, after)}
	if err := storekit.EmitEvent(ctx, tx, auditID, id, event); err != nil {
		return fmt.Errorf("capture: announcing the %s of %s %s: %w", verb, object, id, err)
	}
	return nil
}

// channelConnectionChange names a write's change to a messaging account. A
// status move reads as its own change, as when an owner switches a link off.
func channelConnectionChange(verb string, before, after map[string]any) crmcontracts.InternalEventChannelConnectionChangedChange {
	switch verb {
	case auditVerbCreate:
		return crmcontracts.InternalEventChannelConnectionChangedChangeConnected
	case "archive":
		return crmcontracts.InternalEventChannelConnectionChangedChangeDisconnected
	}
	was, wasOK := before[columnStatus].(string)
	is, isOK := after[columnStatus].(string)
	switch {
	case !wasOK || !isOK || was == is:
		return crmcontracts.InternalEventChannelConnectionChangedChangeUpdated
	case is == channelStatusConnected:
		return crmcontracts.InternalEventChannelConnectionChangedChangeConnected
	case is == channelStatusDisconnected:
		return crmcontracts.InternalEventChannelConnectionChangedChangeDisconnected
	default:
		return crmcontracts.InternalEventChannelConnectionChangedChangeUpdated
	}
}

// connectionAuditImage is one side of a connector connection's audit trail.
// The shape is spelled once so a grant and its withdrawal are diffable field
// for field. accountLabel stays a pointer: a connector that cannot name its
// account records no claim about it, which is not the same as naming an empty
// one. The credential ref is deliberately absent — the vault is the custodian
// of that secret and the audit spine must not become a second one.
func connectionAuditImage(provider, status string, accountLabel *string) map[string]any {
	return map[string]any{
		"provider":      provider,
		"status":        status,
		"account_label": accountLabel,
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// EmitDealMerged stages deal.merged, named for the merged-away deal, with the
// surviving deal's id so a subscriber can repoint its own reference.
func EmitDealMerged(ctx context.Context, tx pgx.Tx, auditID ids.UUID, from, into ids.DealID) error {
	return storekit.EmitEvent(ctx, tx, auditID, from.UUID, eventsapi.PublicEventDealMerged{
		MergedFromId: openapi_types.UUID(from.UUID),
		MergedIntoId: openapi_types.UUID(into.UUID),
	})
}

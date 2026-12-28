// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// offerLineItemsField is what a line edit names among the fields it changed.
const offerLineItemsField = "line_items"

// sourceRevisionField names the deal revision a draft's lines came from.
const sourceRevisionField = "source_commercial_revision"

// announceOfferEdit stages offer.updated for a draft edit, in the transaction of
// the audit row it follows. Every draft edit announces itself this way, header
// and lines alike, so a subscriber hears each change the audit trail records.
func announceOfferEdit(ctx context.Context, tx pgx.Tx, auditID ids.UUID, offer offersapi.Offer, changed []string) error {
	slices.Sort(changed)
	return storekit.EmitEvent(ctx, tx, auditID, ids.UUID(offer.Id), eventsapi.PublicEventOfferUpdated{
		OfferId: offer.Id, DealId: offer.DealId, ChangedFields: changed,
	})
}

// lineEditFields names what a line edit moved: the lines, and each total that
// changed with them.
func lineEditFields(before, after OfferFigures) []string {
	changed := []string{offerLineItemsField}
	for column, moved := range map[string]bool{
		offerKeyNet: before.NetMinor != after.NetMinor, offerKeyTax: before.TaxMinor != after.TaxMinor,
		offerKeyGross: before.GrossMinor != after.GrossMinor,
	} {
		if moved {
			changed = append(changed, column)
		}
	}
	return changed
}

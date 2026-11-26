// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package inquiries

import (
	"context"
	"slices"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// The reasons a plan hands an inquiry to its coordinator rather than an owner.
const (
	reasonCoordinatorReview   = "coordinator_review"
	reasonOwnerNeedsReview    = "owner_needs_review"
	reasonRecipientIneligible = "recipient_no_longer_eligible"
)

// coordinatorReasons are the choices that leave the record without a new
// owner. The coordinator's task is that colleague's notice, so none is raised.
var coordinatorReasons = []string{reasonCoordinatorReview, reasonOwnerNeedsReview, reasonRecipientIneligible}

// OwnerTeller tells the owner a plan assigned that a post reached them. The
// source is the inquiry's note, which names its form.
type OwnerTeller func(ctx context.Context, owner ids.UUID, target datasource.EntityRef, source ids.UUID) error

// WithOwnerTeller has Choose tell the owner it assigns.
func (r Routing) WithOwnerTeller(tell OwnerTeller) Routing {
	r.tell = tell
	return r
}

// tellAssigned runs in the transaction that freezes the plan, so the notice
// commits with the choice and a retry of a frozen plan raises none.
func (r Routing) tellAssigned(ctx context.Context, recipient ids.UUID, reason string, target datasource.EntityRef, source ids.UUID) error {
	if r.tell == nil || slices.Contains(coordinatorReasons, reason) {
		return nil
	}
	return r.tell(ctx, recipient, target, source)
}

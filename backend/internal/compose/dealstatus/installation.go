// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// gatherInstallation reads the installation settings a card is written from:
// the base language of its summary, and the reader's for its fixed sentences. The zone is the one every day
// count on the card is reckoned in, the deal owner's.
func (s *Service) gatherInstallation(ctx context.Context, f *facts) error {
	f.lang = identity.BaseLanguageForPrompt(ctx, s.pool)
	f.say = identity.ReaderLanguageForPrompt(ctx, s.pool)
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		zones, err := LoadDealZones(ctx, tx, dealOwner(f.deal))
		if err == nil {
			f.loc = zones.For(dealOwner(f.deal))
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("deal status: reading the installation's timezone: %w", err)
	}
	return nil
}

// dealOwner is the owner of a deal as a nil-able id.
func dealOwner(deal crmcontracts.Deal) *ids.UUID {
	if deal.OwnerId == nil {
		return nil
	}
	owner := ids.UUID(*deal.OwnerId)
	return &owner
}

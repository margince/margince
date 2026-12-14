// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// readerZone is the zone of the acting seller's own day. A seller with no zone
// of their own reads the installation's. Home reads the same day, so the due
// day of a task and the day "today" ends agree with what the seller sees.
func readerZone(ctx context.Context, tx pgx.Tx) (*time.Location, error) {
	return dayrule.Zone(ctx, tx, occurredday.Personal, dayrule.ActingUser(ctx))
}

// gatherInstallation reads the installation settings a card is written from:
// the base language of its summary, and the reader's for its fixed sentences. The zone is the one every day
// count on the card is reckoned in, the zone the reader sees the dates in: the seller's own.
func (s *Service) gatherInstallation(ctx context.Context, f *facts) error {
	f.lang = identity.BaseLanguageForPrompt(ctx, s.pool)
	f.say = identity.ReaderLanguageForPrompt(ctx, s.pool)
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		loc, err := readerZone(ctx, tx)
		f.loc = loc
		return err
	})
	if err != nil {
		return fmt.Errorf("deal status: reading the installation's timezone: %w", err)
	}
	return nil
}

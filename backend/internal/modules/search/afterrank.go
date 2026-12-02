// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// decorate adds what a hit carries beyond its rank. That is tag reach, the
// reader's words for an activity Margince wrote, an email's summary, the
// partner mark, the company logo and a room's deal. An activity also gets its
// kind, date and record.
func (s *Store) decorate(ctx context.Context, tx pgx.Tx, hits []Hit) error {
	if err := s.countTagReach(ctx, tx, hits); err != nil {
		return err
	}
	if err := renderSystemText(ctx, tx, hits); err != nil {
		return err
	}
	if err := s.attachEmailSummaries(ctx, tx, hits); err != nil {
		return err
	}
	if err := attachActivityContext(ctx, tx, hits); err != nil {
		return err
	}
	if err := s.markPartners(ctx, tx, hits); err != nil {
		return err
	}
	if err := s.attachCompanyLogos(ctx, tx, hits); err != nil {
		return err
	}
	if err := attachRoomDeals(ctx, tx, hits); err != nil {
		return err
	}
	return s.attachStandings(ctx, tx, hits)
}

// noteCaptureWithheld reports, on the page's own snapshot, that capture privacy
// kept a row of a searched type from the caller. The lists report it the same way.
func noteCaptureWithheld(ctx context.Context, tx pgx.Tx, types []string) error {
	for _, branch := range searchBranches {
		if !slices.Contains(types, branch.entity) {
			continue
		}
		if err := auth.NoteCaptureWithheld(ctx, tx, branch.table); err != nil {
			return err
		}
	}
	return nil
}

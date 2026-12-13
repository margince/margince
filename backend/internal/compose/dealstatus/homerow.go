// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"log/slog"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// HomeRowReader builds the row Home shows for one deal. Compose binds the
// reader that builds every Home row, so the card holds no second copy of the
// sentence, the source, the action or the state.
type HomeRowReader func(ctx context.Context, deal ids.UUID) (*crmcontracts.HomeDealRow, error)

// WithHomeRow binds the reader of the deal's Home row. Without it the card
// carries no `home_row`.
func (s *Service) WithHomeRow(read HomeRowReader) *Service {
	s.homeRow = read
	return s
}

// HomeRow is the deal's Home row for the reader, or nil. A failed read costs
// the row only: the card is still whole.
func (s *Service) HomeRow(ctx context.Context, deal ids.DealID) *crmcontracts.HomeDealRow {
	if s.homeRow == nil {
		return nil
	}
	row, err := s.homeRow(ctx, deal.UUID)
	if err != nil {
		slog.WarnContext(ctx, "the deal's Home row could not be read", "deal", deal.UUID, "error", err)
		return nil
	}
	return row
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// BriefingWork uses stored snoozes and scores. Reading it never generates
// another briefing. Keeping the same query also preserves Worklist cursors.
func (s *Service) BriefingWork(ctx context.Context, limit int, cursor string) (briefapi.Worklist, error) {
	return s.Worklist(ctx, scopeMine, "all", ids.Nil, limit, cursor)
}

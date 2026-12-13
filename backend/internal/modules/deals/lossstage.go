// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// LostStageOfTx is the lost stage of the deal's pipeline, for a close a person
// confirmed. A pipeline with no lost stage answers ErrNotFound.
func (s *Store) LostStageOfTx(ctx context.Context, tx pgx.Tx, deal ids.DealID) (ids.StageID, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return ids.StageID{}, err
	}
	var lost ids.StageID
	err := tx.QueryRow(ctx, `
		SELECT st.id FROM deal d JOIN stage st ON st.pipeline_id = d.pipeline_id
		 WHERE d.id = $1 AND st.semantic = $2 AND st.archived_at IS NULL
		 ORDER BY st.position LIMIT 1`, deal, string(SemanticLost)).Scan(&lost)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.StageID{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ids.StageID{}, fmt.Errorf("deals: finding the lost stage: %w", err)
	}
	return lost, nil
}

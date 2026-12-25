// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package collections

import (
	"context"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ApplyTagKeepingRemoval is ApplyTag for an automated filing. It has the same
// authorization checks, but a tag a human removed from the record answers
// ErrConflict and stays removed.
func (s *Store) ApplyTagKeepingRemoval(ctx context.Context, tagID ids.TagID, entityType string, entityID ids.UUID) error {
	_, err := s.applyTagPolicy(ctx, tagID, entityType, entityID, true)
	return err
}

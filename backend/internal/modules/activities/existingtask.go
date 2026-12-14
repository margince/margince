// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ExistingTaskError says the task an accepted suggestion would create already
// exists. The accepting write returns that task and creates none.
type ExistingTaskError struct{ TaskID ids.UUID }

func (e *ExistingTaskError) Error() string {
	return fmt.Sprintf("the suggested task already exists: %s", e.TaskID)
}

// existingTaskOn turns an ExistingTaskError into the task it names, read under
// the caller's own row scope. Any other error passes through.
func (s *Store) existingTaskOn(ctx context.Context, tx pgx.Tx, err error) (crmcontracts.Activity, bool, error) {
	var existing *ExistingTaskError
	if !errors.As(err, &existing) {
		return crmcontracts.Activity{}, false, err
	}
	task, readErr := readActivityAt(ctx, tx, ids.From[ids.ActivityKind](existing.TaskID), storekit.IncludeArchived, s.now())
	if readErr != nil {
		return crmcontracts.Activity{}, false, err
	}
	return task, false, nil
}

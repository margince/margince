// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// admitTaskWork lets an open task count for an edit that leaves the owner alone.
// An edit that names an owner decides who holds the record, which only standing
// authority may do.
func admitTaskWork(ctx context.Context, owner *ids.UserID) context.Context {
	if owner != nil {
		return ctx
	}
	return auth.ContentWrite(ctx)
}

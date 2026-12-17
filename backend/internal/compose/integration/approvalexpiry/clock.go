// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package approvalexpiry checks the approval sweep and its audit trail.
package approvalexpiry

import (
	"context"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ExpiryCtx attributes the audit row and outbox event to the sweep.
func ExpiryCtx() context.Context {
	ctx := context.Background()
	return principal.SystemActing(ctx, approvals.ExpiryActor)
}

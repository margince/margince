// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A deal link from a shared mailbox needs the contact's current employer, which
// is a relationship edge. A run without the read finds no employer and drops
// the proposal without any trace.
func TestSharedMailboxRunReadsRelationshipEdges(t *testing.T) {
	ctx := principal.WithActor(context.Background(), sharedMailboxPrincipal("gmail"))
	if err := auth.EdgeReadAdmitted(ctx); err != nil {
		t.Fatalf("a shared-mailbox run may not read relationship edges: %v", err)
	}
}

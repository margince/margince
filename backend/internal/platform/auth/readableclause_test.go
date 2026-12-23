// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Hiding mail takes it out of every ordinary read, but never out of the
// availability that retention, archive review and erasure use.
func TestHiddenMailStaysAvailableToRetentionAndErasure(t *testing.T) {
	if strings.Contains(ActivityAvailableClause("a"), "hidden_at") {
		t.Error("the availability clause of retention and erasure excludes hidden mail")
	}
	if !strings.Contains(ActivityReadableClause("a"), "a.hidden_at IS NULL") {
		t.Error("the readable clause lets a reader see hidden mail")
	}
	if strings.Contains(retentionDiscoverGateFor(principal.Principal{Type: principal.PrincipalHuman}, "a", func(any) int { return 1 }), "hidden_at") {
		t.Error("the retention discover gate excludes hidden mail")
	}
}

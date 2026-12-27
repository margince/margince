// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// A writer's own task is found again by (source_system, source_id), so no client
// may spell the system half.
func TestEveryAutomaticTaskSourceIsReservedToItsWriter(t *testing.T) {
	for _, source := range TaskSourceFamilies() {
		if !provenance.ReservedSourceSystem(source) {
			t.Errorf("a client can write under %q and claim the key of a task its writer has not filed yet", source)
		}
	}
	if provenance.ReservedSourceSystem("hubspot") {
		t.Error("a client's own system name is refused")
	}
}

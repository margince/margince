// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package integration

import "testing"

// A drain that lands after the leak check leaves no count behind. A later test
// of the same name then still gets a check of its own.
func TestADrainAfterTheLeakCheckLeavesNoCount(t *testing.T) {
	t.Parallel()
	var drained func()
	var name string
	t.Run("starts and drains a runner", func(t *testing.T) {
		name = t.Name()
		drained = runnerStarted(t)
		drained()
	})
	drained()

	liveRunners.Lock()
	count, kept := liveRunners.byTest[name]
	liveRunners.Unlock()
	if kept {
		t.Fatalf("the late drain left a count of %d for %s, want no entry", count, name)
	}
}

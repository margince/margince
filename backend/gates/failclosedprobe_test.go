// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

import "testing"

func TestFailClosedProbe(t *testing.T) {
	t.Fatal("a red gate must skip the integration shards and turn ci red")
}

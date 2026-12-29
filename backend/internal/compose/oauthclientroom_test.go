// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/identity"
)

// Registration is open to anyone. What one peer can register while a new client
// is protected must not fill the room for unused ones.
func TestOnePeerCannotHoldTheSelfMadeClientCeiling(t *testing.T) {
	t.Parallel()
	perMinute := newMCPLimiters().register.Limit()
	// A fixed window admits up to one extra burst across its boundary.
	minutes := int(identity.SelfMadeClientSignInWindow.Minutes()) + 1
	ceiling := identity.SelfMadeClientCeiling * identity.DefaultUnusedDynamicClientCap
	if held := perMinute * minutes; held >= identity.DefaultUnusedDynamicClientCap || held >= ceiling {
		t.Fatalf("one peer can keep %d clients young, at or above the cap of %d",
			held, identity.DefaultUnusedDynamicClientCap)
	}
}

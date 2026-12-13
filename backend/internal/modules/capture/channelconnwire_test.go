// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"testing"
	"time"
)

// Only List reads a bot's failed work, so an answer built from any other read
// leaves failedEvents out rather than saying nothing failed.
func TestAConnectionReadOutsideTheListSaysNothingAboutFailedEvents(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	if got := wireChannelConnection(ChannelConnection{Provider: ProviderTelegram}, now).FailedEvents; got != nil {
		t.Errorf("failedEvents = %v, want it absent", *got)
	}
	failed := true
	if got := wireChannelConnection(ChannelConnection{Provider: ProviderTelegram, FailedEvents: &failed}, now).FailedEvents; got == nil || !*got {
		t.Errorf("failedEvents = %v, want true from the list read", got)
	}
}

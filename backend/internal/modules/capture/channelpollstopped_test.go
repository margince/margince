// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"testing"
	"time"
)

func TestPollingStoppedIsJudgedOnTheServerClock(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	for _, tc := range []struct {
		name     string
		provider string
		status   string
		created  time.Time
		polled   *time.Time
		want     bool
	}{
		{"fresh poll", ProviderTelegram, channelStatusConnected, *ago(time.Hour), ago(30 * time.Second), false},
		{"stale poll", ProviderTelegram, channelStatusConnected, *ago(time.Hour), ago(3 * time.Minute), true},
		{"never polled, just connected", ProviderTelegram, channelStatusConnected, *ago(time.Minute), nil, false},
		{"never polled, connected long ago", ProviderTelegram, channelStatusConnected, *ago(time.Hour), nil, true},
		{"stale but parked", ProviderTelegram, "reauth_required", *ago(time.Hour), ago(time.Hour), false},
		{"not a polled provider", "whatsapp", channelStatusConnected, *ago(time.Hour), nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := ChannelConnection{Provider: tc.provider, Status: tc.status, CreatedAt: tc.created, LastPolledAt: tc.polled}
			if got := c.PollingStopped(now); got != tc.want {
				t.Fatalf("PollingStopped = %v, want %v", got, tc.want)
			}
		})
	}
}

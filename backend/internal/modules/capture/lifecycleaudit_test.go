// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"testing"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
)

// A consumer can act on the change without re-reading the account: a status
// move names where the account went, and anything else is an update.
func TestAMessagingAccountChangeFollowsItsStatus(t *testing.T) {
	status := func(s string) map[string]any { return map[string]any{columnStatus: s} }
	for name, c := range map[string]struct {
		verb          string
		before, after map[string]any
		want          eventsapi.InternalEventChannelConnectionChangedChange
	}{
		"a new account":                      {auditVerbCreate, nil, status(channelStatusPendingApproval), eventsapi.InternalEventChannelConnectionChangedChangeConnected},
		"an archived account":                {"archive", status(channelStatusConnected), status(channelStatusConnected), eventsapi.InternalEventChannelConnectionChangedChangeDisconnected},
		"a link the owner switched off":      {auditVerbUpdate, status(channelStatusConnected), status(channelStatusDisconnected), eventsapi.InternalEventChannelConnectionChangedChangeDisconnected},
		"an approved link":                   {auditVerbUpdate, status(channelStatusPendingApproval), status(channelStatusConnected), eventsapi.InternalEventChannelConnectionChangedChangeConnected},
		"a refused credential":               {auditVerbUpdate, status(channelStatusConnected), status(channelStatusReauthRequired), eventsapi.InternalEventChannelConnectionChangedChangeUpdated},
		"a change that keeps the status":     {auditVerbUpdate, status(channelStatusConnected), status(channelStatusConnected), eventsapi.InternalEventChannelConnectionChangedChangeUpdated},
		"an image that does not name status": {auditVerbUpdate, map[string]any{}, map[string]any{}, eventsapi.InternalEventChannelConnectionChangedChangeUpdated},
	} {
		if got := channelConnectionChange(c.verb, c.before, c.after); got != c.want {
			t.Errorf("%s: change = %q, want %q", name, got, c.want)
		}
	}
}

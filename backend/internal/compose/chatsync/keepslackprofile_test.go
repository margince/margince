// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/platform/teamchat"
)

type recordedProfiles struct {
	selection teamchat.Selection
	written   []string
}

func (p *recordedProfiles) MessengerSelection(context.Context) (teamchat.Selection, error) {
	return p.selection, nil
}

func (p *recordedProfiles) SetWorkspaceHistoryProfile(_ context.Context, selected teamchat.Selection, distribution string, _ time.Time) error {
	if selected != p.selection {
		return nil
	}
	p.written = append(p.written, distribution)
	return nil
}

// The consented distribution becomes the workspace's only while Slack is the
// selected service, so a consent finished after a change of service writes nothing.
func TestAnInstalledSlackBotKeepsItsProfileOnlyWhileSlackIsSelected(t *testing.T) {
	at := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	consented, err := chatwire.SlackHistoryProfile("non_marketplace", at)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		selection teamchat.Selection
		want      int
	}{
		"Slack selected":       {teamchat.Selection{Provider: "slack", Version: 3}, 1},
		"Teams selected since": {teamchat.Selection{Provider: "teams", Version: 4}, 0},
		"no service selected":  {teamchat.Selection{Version: 5}, 0},
		"never selected":       {teamchat.Selection{}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			profiles := &recordedProfiles{selection: tc.selection}
			if err := KeepSlackHistoryProfile(context.Background(), profiles, consented, at); err != nil {
				t.Fatal(err)
			}
			if len(profiles.written) != tc.want || (tc.want == 1 && profiles.written[0] != "non_marketplace") {
				t.Fatalf("wrote %v, want %d write of non_marketplace", profiles.written, tc.want)
			}
		})
	}
}

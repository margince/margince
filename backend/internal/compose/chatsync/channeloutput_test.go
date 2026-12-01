// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

func TestChannelStageUpdatesDescribeTheNetChange(t *testing.T) {
	changes := []chatlinks.Item{
		{EventType: "deal.stage_changed", Detail: map[string]any{"from_stage_name": "Discovery", "to_stage_name": "Qualified"}},
		{EventType: "deal.stage_changed", Detail: map[string]any{"from_stage_name": "Qualified", "to_stage_name": "Proposal"}},
	}
	items := channelTransitions(changes)
	if got := chatItemLine(items[0], sharedText{}); got != "" {
		t.Fatalf("intermediate stage appeared: %s", got)
	}
	if got := chatItemLine(items[1], sharedText{}); got != "Stage moved from Discovery to Proposal" {
		t.Fatalf("net change: %s", got)
	}
	changes[1].Detail["to_stage_name"] = "Discovery"
	if got := chatItemLine(channelTransitions(changes)[1], sharedText{}); got != "" {
		t.Fatalf("unchanged stage appeared: %s", got)
	}
}

func TestPostingPreviewDetectsActualAudienceDifferences(t *testing.T) {
	room := messaging.Conversation{ID: "C_RECORD", Access: "private", Kind: "channel", AudienceKnown: true}
	member := messaging.Member{ID: "U_COLLEAGUE", Active: true}
	room.Members = []messaging.Member{member, {ID: "B_APP", Active: true, Bot: true}}
	expected, err := previewAudienceKey(room, "B_APP")
	if err != nil {
		t.Fatal(err)
	}
	room.Members = []messaging.Member{member}
	same, err := previewAudienceKey(room, "B_APP")
	if err != nil || same != expected {
		t.Fatalf("same audience: %s, %v", same, err)
	}
	for name, change := range map[string]func(*messaging.Conversation){
		"identity":   func(c *messaging.Conversation) { c.ID = "C_OTHER" },
		"visibility": func(c *messaging.Conversation) { c.Access = "workspace" },
		"membership": func(c *messaging.Conversation) { c.Members = []messaging.Member{{ID: "U_OTHER", Active: true}} },
	} {
		t.Run(name, func(t *testing.T) {
			other := room
			change(&other)
			key, err := previewAudienceKey(other, "B_APP")
			if err != nil || key == expected {
				t.Fatalf("a different audience was accepted: %s, %v", key, err)
			}
		})
	}
}

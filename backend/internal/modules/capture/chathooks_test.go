// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func chatRequest() EnsureChannelRequest {
	return EnsureChannelRequest{
		Identity:    connector.ChannelIdentity{Provider: "telegram", ChannelUserID: "7"},
		DisplayName: "Ann",
	}
}

// answering is a hook that returns what it is told, and records the view.
func answering(out ChatCounterparty, changes []HookChange, seen *ChatView) ChatHooks {
	return ChatHooks{
		Active: func() bool { return true },
		Counterparty: func(_ context.Context, v ChatView, _ ChatCounterparty) (ChatCounterparty, []HookChange) {
			*seen = v
			return out, changes
		},
	}
}

func adjust(h ChatHooks) EnsureChannelRequest {
	s := (&Sink{}).WithChatHooks(h)
	rec := connector.NormalizedRecord{ThreadKey: "telegram:scope:room"}
	return s.adjustChatCounterparty(context.Background(), rec, ids.NewV7(), chatRequest())
}

func TestNoActiveChatHookLeavesTheRequestAlone(t *testing.T) {
	var seen ChatView
	for name, h := range map[string]ChatHooks{
		"none":     {},
		"inactive": {Active: func() bool { return false }, Counterparty: answering(ChatCounterparty{}, nil, &seen).Counterparty},
	} {
		if got := adjust(h); got != chatRequest() {
			t.Errorf("%s: request = %+v", name, got)
		}
	}
}

func TestAChangedAnswerNarrowsTheRequestAndSeesNoTextWithoutFields(t *testing.T) {
	var seen ChatView
	changed := []HookChange{{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged}}
	got := adjust(answering(ChatCounterparty{DisplayName: " Ann B ", LinkOnly: true}, changed, &seen))
	if !got.LinkOnly || got.DisplayName != "Ann B" {
		t.Errorf("request = %+v, want link-only and the trimmed name", got)
	}
	if seen.Provider != "telegram" || seen.Channel != "telegram:scope:room" || seen.Sender != "Ann" || seen.Text != "" {
		t.Errorf("view = %+v", seen)
	}
}

func TestAnEmptyNameKeepsCoresName(t *testing.T) {
	var seen ChatView
	changed := []HookChange{{Unit: "u", Result: HookChanged, Declared: true}}
	if got := adjust(answering(ChatCounterparty{LinkOnly: true}, changed, &seen)); got.DisplayName != "Ann" || !got.LinkOnly {
		t.Errorf("request = %+v", got)
	}
}

func TestIgnoredAndFailedAnswersChangeNothing(t *testing.T) {
	var seen ChatView
	for name, changes := range map[string][]HookChange{
		"ignored": {{Unit: "u", Result: HookIgnored}},
		"failed":  {{Unit: "u", Result: HookFailed}},
		"empty":   nil,
	} {
		if got := adjust(answering(ChatCounterparty{LinkOnly: true, DisplayName: "X"}, changes, &seen)); got != chatRequest() {
			t.Errorf("%s: request = %+v", name, got)
		}
	}
}

func TestAnAcceptedChangeSurvivesALaterFailure(t *testing.T) {
	var seen ChatView
	changes := []HookChange{{Unit: "a", Result: HookChanged, Declared: true}, {Unit: "b", Result: HookFailed}}
	if got := adjust(answering(ChatCounterparty{LinkOnly: true}, changes, &seen)); !got.LinkOnly {
		t.Errorf("request = %+v, want the earlier unit's link-only kept", got)
	}
}

func TestAConfidentialMarkerKeepsTheTextFromAHook(t *testing.T) {
	rec := connector.NormalizedRecord{Fields: ActivityFields{Subject: "[Vertraulich] terms", Body: "secret"}}
	if got := (&Sink{}).openChatText(context.Background(), rec, ids.NewV7(), connector.ChannelIdentity{}); got != "" {
		t.Errorf("text = %q, want none", got)
	}
}

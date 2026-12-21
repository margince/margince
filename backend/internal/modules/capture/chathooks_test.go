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
	got, _ := s.adjustChatCounterparty(context.Background(), rec, ids.NewV7(), chatRequest())
	return got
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

func TestAHoldAnswerForcesLinkOnlyAndReportsTheHold(t *testing.T) {
	var seen ChatView
	changed := []HookChange{{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged}}
	s := (&Sink{}).WithChatHooks(answering(ChatCounterparty{Hold: true}, changed, &seen))
	got, hold := s.adjustChatCounterparty(context.Background(), connector.NormalizedRecord{}, ids.NewV7(), chatRequest())
	if !hold || !got.LinkOnly {
		t.Errorf("hold = %v, request = %+v, want a held, link-only request", hold, got)
	}
	ignored := []HookChange{{Unit: "u", Result: HookIgnored}}
	s = (&Sink{}).WithChatHooks(answering(ChatCounterparty{Hold: true}, ignored, &seen))
	if _, hold := s.adjustChatCounterparty(context.Background(), connector.NormalizedRecord{}, ids.NewV7(), chatRequest()); hold {
		t.Error("an ignored answer must not hold the message")
	}
}

func TestChatFilingNamesTheAnswerAndKeepsOnlyADeclaredReason(t *testing.T) {
	changed := []HookChange{{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged}}
	for name, tc := range map[string]struct {
		out     ChatCounterparty
		changes []HookChange
		want    string
		reason  string
	}{
		"rename":    {ChatCounterparty{DisplayName: "Ann B"}, changed, filingRenamed, "vip"},
		"link only": {ChatCounterparty{LinkOnly: true}, changed, filingLinkOnly, "vip"},
		"hold":      {ChatCounterparty{Hold: true, LinkOnly: true}, changed, filingHeld, "vip"},
		"failed":    {ChatCounterparty{}, []HookChange{{Unit: "u", Result: HookFailed}, changed[0]}, string(HookFailed), ""},
		"undeclared": {ChatCounterparty{Hold: true}, []HookChange{{Unit: "u", Reason: "quotes the message", Result: HookIgnored}},
			string(HookIgnored), ""},
	} {
		got := chatFilingOf(chatRequest(), tc.out, tc.changes)
		if got == nil || got.Result != tc.want || got.Reason != tc.reason || got.Hook != "counterparty" || got.Actor != "u" {
			t.Errorf("%s: filing = %+v, want result %q reason %q", name, got, tc.want, tc.reason)
		}
	}
	if chatFilingOf(chatRequest(), ChatCounterparty{}, nil) != nil {
		t.Error("no answer must record no filing")
	}
}

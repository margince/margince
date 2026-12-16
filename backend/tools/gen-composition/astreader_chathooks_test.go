// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func chatHooksUnitSource(hooks string) string {
	return strings.Replace(mailHooksUnitSource("nil"), "MailHooks:   nil", "ChatHooks:   "+hooks, 1)
}

func TestChatHooksDeriveIntoTheManifest(t *testing.T) {
	derived, err := deriveSynthetic(t, "x", chatHooksUnitSource(`extension.ChatHooks{Counterparty: tidy, Reasons: []string{"vip", "ban"}}`))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ChatHooks *declaredChatHooks `json:"chat_hooks"`
	}
	if err := json.Unmarshal(derived, &m); err != nil {
		t.Fatal(err)
	}
	got := m.ChatHooks
	if got == nil || !got.Counterparty || !slices.Equal(got.Reasons, []string{"ban", "vip"}) || got.TextCharacters != 2000 {
		t.Fatalf("manifest = %+v, want the counterparty hook with sorted reasons and 2000 characters", got)
	}
}

func TestAChatHookWithoutReasonsIsRefused(t *testing.T) {
	if _, err := deriveSynthetic(t, "x", chatHooksUnitSource(`extension.ChatHooks{Counterparty: tidy}`)); err == nil {
		t.Fatal("a chat hook that declares no reason must fail the manifest")
	}
}

func TestRecapHooksDeriveIntoTheManifest(t *testing.T) {
	derived, err := deriveSynthetic(t, "x", chatHooksUnitSource(`extension.ChatHooks{RecapInput: tidy, RecapOutput: tidy, Reasons: []string{"vip"}}`))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ChatHooks *declaredChatHooks `json:"chat_hooks"`
	}
	if err := json.Unmarshal(derived, &m); err != nil {
		t.Fatal(err)
	}
	got := m.ChatHooks
	if got == nil || got.Counterparty || !got.RecapInput || !got.RecapOutput || len(got.Reads) != 0 ||
		!slices.Equal(got.RecapReads, []string{"provider", "channel", "record", "title", "summary", "decisions", "open_questions"}) {
		t.Fatalf("manifest = %+v, want the two recap hooks and what they read", got)
	}
}

func TestARecapInputHookReadsNoNote(t *testing.T) {
	derived, err := deriveSynthetic(t, "x", chatHooksUnitSource(`extension.ChatHooks{RecapInput: tidy, Reasons: []string{"vip"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(derived), `"recap_reads": [
      "provider",
      "channel",
      "record"
    ]`) {
		t.Fatalf("manifest = %s", derived)
	}
}

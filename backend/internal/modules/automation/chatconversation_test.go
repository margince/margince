// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import "testing"

func TestAConversationPlanStoresItsAccountInOneSpelling(t *testing.T) {
	t.Parallel()
	const canonical = "abcdef01-2345-6789-abcd-ef0123456789"
	for _, spelling := range []string{canonical, "ABCDEF01-2345-6789-ABCD-EF0123456789", "abcdef0123456789abcdef0123456789", "{ABCDEF01-2345-6789-abcd-ef0123456789}"} {
		params := map[string]any{"chat_account_id": spelling, paramMode: "rotate"}
		got := canonicalChatAccount(ChatConversationRecipe, params)
		if got["chat_account_id"] != canonical || got[paramMode] != "rotate" {
			t.Errorf("%q stored as %v, want %q beside the other params", spelling, got, canonical)
		}
		if params["chat_account_id"] != spelling {
			t.Errorf("the caller's params changed to %v", params)
		}
	}
	other := map[string]any{"chat_account_id": "ABCDEF01-2345-6789-ABCD-EF0123456789"}
	if got := canonicalChatAccount(inquiryRecipeName, other); got["chat_account_id"] != other["chat_account_id"] {
		t.Errorf("another recipe's params changed to %v", got)
	}
}

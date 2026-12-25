// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import "testing"

func TestABusinessChatOnANetworkNoMemberConfirmsIsNoColleagues(t *testing.T) {
	t.Parallel()
	colleague, err := IsColleaguesChatTx(t.Context(), nil, "acme_chat", "acme_chat:biz:880001:990001")
	if err != nil || colleague {
		t.Fatalf("a chat on an extension's network = %v, %v; want no colleague's chat and no error", colleague, err)
	}
}

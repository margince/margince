// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAScopedRecipientNeverUsesAnUnscopedParticipantAsEvidence(t *testing.T) {
	for _, provider := range []string{"zalo_oa", "whatsapp", "telegram"} {
		for _, scope := range []string{"", "account-a"} {
			recipient := connector.Recipient{Channel: &connector.ChannelIdentity{Provider: provider, AccountScope: scope, ChannelUserID: "same-user"}}
			address, gotProvider, account := recipientSubjectAddress(recipient)
			want := "same-user"
			if scope != "" {
				want = ""
			}
			if address != "" || gotProvider != provider || account != want {
				t.Fatalf("recipient %s/%s uses evidence %q/%q/%q", provider, scope, address, gotProvider, account)
			}
		}
	}
}

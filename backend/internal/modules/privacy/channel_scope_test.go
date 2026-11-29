// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/platform/originalstore"
)

func TestScopedCustomersCannotMatchLegacyUnscopedRosterIDs(t *testing.T) {
	identities := []channelIdentity{
		{Provider: "zalo_oa", ChannelUserID: "5001", AccountScope: "oa-a"},
		{Provider: "telegram", ChannelUserID: "7001"},
	}
	providers, accounts := channelIdentityPairs(identities)
	if !reflect.DeepEqual(providers, []string{"telegram"}) || !reflect.DeepEqual(accounts, []string{"7001"}) {
		t.Fatalf("legacy roster identities = %v %v", providers, accounts)
	}
	original := externalOriginal{source: "zalo_oa", ref: originalstore.Reference{Subjects: &originalstore.SubjectHints{
		Version: originalstore.SubjectHintVersion, ChannelIDs: []string{"5001"},
	}}}
	if originalChannelMatch(original, rawSubjectScope{channels: identities}) {
		t.Fatal("an unscoped hint proved a scoped Zalo customer")
	}
}

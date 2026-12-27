// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import (
	"strings"
	"testing"
)

func TestCapParticipantsKeepsOnlyIdentitiesAnIndexCanHold(t *testing.T) {
	long := strings.Repeat("a", MaxIndexedAddressBytes) + "@example.com"
	edge := strings.Repeat("a", MaxIndexedAddressBytes-len("@example.com")) + "@example.com"

	got := CapParticipants([]MessageParticipant{
		{Email: "kim@example.com", Role: ParticipantRoleTo},
		{Email: long, Role: ParticipantRoleTo},
		{Email: edge, Role: ParticipantRoleCC},
		{Email: long, ChannelUserID: "42", Role: ParticipantRoleTo},
		{ChannelUserID: strings.Repeat("7", MaxIndexedKeyBytes+1), Role: ParticipantRoleTo},
	})

	want := []MessageParticipant{
		{Email: "kim@example.com", Role: ParticipantRoleTo},
		{Email: edge, Role: ParticipantRoleCC},
		{ChannelUserID: "42", Role: ParticipantRoleTo},
	}
	if len(got.Participants) != len(want) || got.Named != len(want) {
		t.Fatalf("kept %d parties (named %d), want %d", len(got.Participants), got.Named, len(want))
	}
	for i := range want {
		if got.Participants[i] != want[i] {
			t.Errorf("party %d = %+v, want %+v", i, got.Participants[i], want[i])
		}
	}
}

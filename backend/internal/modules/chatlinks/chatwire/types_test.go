// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatwire

import "testing"

func TestAnAddressIsFoundInTheResultWithoutRegardToCase(t *testing.T) {
	result := MemberResult{
		Added: []string{"a@x"}, AlreadyMember: []string{"b@x"}, NotInChat: []string{"c@x"},
		NotInAudience: []string{"d@x"}, NotAdded: []string{"e@x"},
	}
	for email, want := range map[string]Refusal{
		"A@X": Admitted, "b@x": Admitted, "c@x": RefusedNotInChat,
		"D@x": RefusedNotInAudience, "e@x": RefusedOther, "unnamed@x": RefusedOther,
	} {
		if got := result.Of(email); got != want {
			t.Errorf("Of(%q) = %d, want %d", email, got, want)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package namematch

import "testing"

func TestSoundAlikeJoinsSpeechToTextSpellingsAndKeepsOtherNamesApart(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"Kautron", "KORTRON", true},
		{"Schmidt", "Schmitt", true},
		{"Kortron", "Kortron", true},
		{"Kortron", "Baxter", false},
		{"Acme", "Apex", false},
		{"Bar", "Bor", true},
		{"", "Kortron", false},
	} {
		if got := SoundAlike(tc.a, tc.b); got != tc.want {
			t.Errorf("SoundAlike(%q, %q) = %v, want %v (keys %q, %q)", tc.a, tc.b, got, tc.want, SoundKey(tc.a), SoundKey(tc.b))
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import "testing"

func TestNameCollisionIsNoise(t *testing.T) {
	a, b := []string{"example.com"}, []string{"example.org"}
	for _, tc := range []struct {
		name        string
		left, right []string
		want        bool
	}{
		{"Operations", a, b, true},
		{" SALES ", a, a, true},
		{"Lucy Vo", a, b, true},
		{"Lucy Vo", a, a, false},
		{"Lucy Vo", nil, b, false},
		{"Lucy Vo", nil, nil, false},
	} {
		if got := nameCollisionIsNoise(tc.name, tc.left, tc.right); got != tc.want {
			t.Errorf("nameCollisionIsNoise(%q, %v, %v) = %v, want %v", tc.name, tc.left, tc.right, got, tc.want)
		}
	}
}

func TestNameOnlyEvidence(t *testing.T) {
	name := map[string]any{evidenceFieldKey: fieldFullName, evidenceSignalKey: evidenceSignalCollide}
	oneSided := map[string]any{evidenceFieldKey: fieldChannelIdentity, evidenceSignalKey: evidenceSignalOneSided}
	phone := map[string]any{evidenceFieldKey: fieldPhone, evidenceSignalKey: evidenceSignalCollide}
	for _, tc := range []struct {
		evidence []map[string]any
		want     bool
	}{
		{[]map[string]any{name}, true},
		{[]map[string]any{name, oneSided}, true},
		{[]map[string]any{name, phone}, false},
		{[]map[string]any{oneSided}, false},
		{nil, false},
	} {
		if got := nameOnlyEvidence(tc.evidence); got != tc.want {
			t.Errorf("nameOnlyEvidence(%v) = %v, want %v", tc.evidence, got, tc.want)
		}
	}
}

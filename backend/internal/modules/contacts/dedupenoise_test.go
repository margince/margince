// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestNameCollisionIsNoise(t *testing.T) {
	a, b := []string{"acme.test"}, []string{"globex.test"}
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

func TestRoleNameOnlyEvidence(t *testing.T) {
	name := map[string]any{evidenceFieldKey: fieldFullName, evidenceLeftKey: "Operations", evidenceSignalKey: evidenceSignalCollide}
	person := map[string]any{evidenceFieldKey: fieldFullName, evidenceLeftKey: "Lucy Vo", evidenceSignalKey: evidenceSignalCollide}
	oneSided := map[string]any{evidenceFieldKey: fieldChannelIdentity, evidenceSignalKey: evidenceSignalOneSided}
	phone := map[string]any{evidenceFieldKey: fieldPhone, evidenceSignalKey: evidenceSignalCollide}
	for _, tc := range []struct {
		evidence []map[string]any
		want     bool
	}{
		{[]map[string]any{name}, true},
		{[]map[string]any{name, oneSided}, true},
		{[]map[string]any{name, phone}, false},
		{[]map[string]any{person}, false},
		{[]map[string]any{oneSided}, false},
		{nil, false},
	} {
		if got := roleNameOnlyEvidence(tc.evidence); got != tc.want {
			t.Errorf("roleNameOnlyEvidence(%v) = %v, want %v", tc.evidence, got, tc.want)
		}
	}
}

func TestIsCompanyLine(t *testing.T) {
	a, b, c, d := ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID
	at := func(domain string, who ...ids.UUID) []phoneHolder {
		var out []phoneHolder
		for _, id := range who {
			out = append(out, phoneHolder{id: id, email: "x@" + domain})
		}
		return out
	}
	for _, tc := range []struct {
		name    string
		holders []phoneHolder
		want    bool
	}{
		{"three colleagues", at("acme.test", a, b, c), true},
		{"two colleagues", at("acme.test", a, b), false},
		{"third on another domain", append(at("acme.test", a, b), at("globex.test", c)...), false},
		{"pair not among holders", at("acme.test", b, c, d), false},
		{"consumer mail", at("gmail.com", a, b, c), false},
		{"no address", []phoneHolder{{id: a}, {id: b}, {id: c}}, false},
	} {
		if got := isCompanyLine(tc.holders, a, b, nil); got != tc.want {
			t.Errorf("%s: isCompanyLine = %v, want %v", tc.name, got, tc.want)
		}
	}
}

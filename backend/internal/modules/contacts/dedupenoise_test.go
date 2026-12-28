// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestNameCollisionIsNoise(t *testing.T) {
	acme, globex := []string{"x@acme.test"}, []string{"y@globex.test"}
	for _, tc := range []struct {
		name         string
		a, b         []string
		nameA, nameB string
		want         bool
	}{
		{"role label", acme, acme, "Sales", "Sales", true},
		{"role label on the held side", acme, globex, "Lucy Vo", "Sales", true},
		{"own mailbox, candidate side", []string{"operations@acme.test"}, globex, "Operations", "Operations", true},
		{"own mailbox, held side", globex, []string{"Operations+crm@acme.test"}, "Operations", "Operations", true},
		{"own mailbox on one domain", []string{"operations@acme.test"}, []string{"o2@acme.test"}, "Operations", "Operations", false},
		{"no mailbox name", acme, globex, "Operations", "Operations", false},
		{"contact on two domains", []string{"lucy@acme.test"}, globex, "Lucy Vo", "Lucy Vo", false},
		{"no held address", acme, nil, "Lucy Vo", "Lucy Vo", false},
		{"empty name", acme, globex, "", "", false},
	} {
		if got := nameCollisionIsNoise(tc.nameA, tc.a, tc.nameB, tc.b); got != tc.want {
			t.Errorf("%s: nameCollisionIsNoise = %v, want %v", tc.name, got, tc.want)
		}
		if got := nameCollisionIsNoise(tc.nameB, tc.b, tc.nameA, tc.a); got != tc.want {
			t.Errorf("%s: swapped, nameCollisionIsNoise = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestNamesCollideAsPair(t *testing.T) {
	if !namesCollideAsPair("Lucy Vo", []string{"a@acme.test"}, "LUCY VO", []string{"b@globex.test"}) {
		t.Error("the same contact name on two domains must still collide")
	}
	if namesCollideAsPair("Sales", nil, "Sales", nil) {
		t.Error("a role label must not collide")
	}
	if namesCollideAsPair("Lucy Vo", nil, "Ann Lee", nil) {
		t.Error("different names must not collide")
	}
}

func TestLineNameEvidence(t *testing.T) {
	if evidence, ok := lineNameEvidence("Lucy Vo", "LUCY VO"); !ok || len(evidence) != 1 {
		t.Errorf("same name on a company line: %v %v", evidence, ok)
	}
	for _, pair := range [][2]string{{"Lucy Vo", "Ann Lee"}, {"Sales", "Sales"}} {
		if _, ok := lineNameEvidence(pair[0], pair[1]); ok {
			t.Errorf("%v must give no evidence", pair)
		}
	}
}

func TestRefusesNameOnlyPair(t *testing.T) {
	role := []map[string]any{{evidenceFieldKey: fieldFullName, evidenceLeftKey: "Sales", evidenceSignalKey: evidenceSignalCollide}}
	if !refusesNameOnlyPair(entityContact, 0, role) {
		t.Error("a scoreless role-label pair must be refused")
	}
	if refusesNameOnlyPair(entityContact, 0.5, role) || refusesNameOnlyPair(entityCompany, 0, role) {
		t.Error("a scored pair or a company pair must be kept")
	}
}

func TestFirstKeptNumber(t *testing.T) {
	a, b, c := ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID
	line := []phoneHolder{{id: a, name: "Zoe", email: "a@acme.test"}, {id: b, name: "Zoe Berg", email: "b@acme.test"}, {id: c, email: "c@acme.test"}}
	pair := []phoneHolder{{id: a, name: "Zoe", email: "a@acme.test"}, {id: b, name: "Zoe Berg", email: "b@acme.test"}}
	holders := func(number string) ([]phoneHolder, error) {
		if number == "boom" {
			return nil, errors.New("read failed")
		}
		if number == "+1" {
			return line, nil
		}
		return pair, nil
	}
	if number, ok, err := firstKeptNumber([]string{"+1", "+2"}, holders, a, b, nil); err != nil || !ok || number != "+2" {
		t.Errorf("got %q %v %v, want +2", number, ok, err)
	}
	if _, ok, _ := firstKeptNumber([]string{"+1"}, holders, a, b, nil); ok {
		t.Error("a company line alone must not be kept")
	}
	if _, ok, _ := firstKeptNumber(nil, holders, a, b, nil); ok {
		t.Error("no numbers keep nothing")
	}
	if _, _, err := firstKeptNumber([]string{"boom"}, holders, a, b, nil); err == nil {
		t.Error("a read error must surface")
	}
}

func TestRoleNameOnlyEvidence(t *testing.T) {
	name := map[string]any{evidenceFieldKey: fieldFullName, evidenceLeftKey: "Sales", evidenceSignalKey: evidenceSignalCollide}
	contact := map[string]any{evidenceFieldKey: fieldFullName, evidenceLeftKey: "Lucy Vo", evidenceSignalKey: evidenceSignalCollide}
	oneSided := map[string]any{evidenceFieldKey: fieldChannelIdentity, evidenceSignalKey: evidenceSignalOneSided}
	phone := map[string]any{evidenceFieldKey: fieldPhone, evidenceSignalKey: evidenceSignalCollide}
	for _, tc := range []struct {
		evidence []map[string]any
		want     bool
	}{
		{[]map[string]any{name}, true},
		{[]map[string]any{name, oneSided}, true},
		{[]map[string]any{name, phone}, false},
		{[]map[string]any{contact}, false},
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

func TestPreviewLineStands(t *testing.T) {
	a, b, n := ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID
	pair := []phoneHolder{{id: a, name: "Zoe", email: "a@acme.test"}, {id: b, name: "Zoe Berg", email: "b@acme.test"}}
	if previewLineStands(pair, n, []string{"n@acme.test"}, a, nil) {
		t.Error("a third colleague on one domain makes the number a company line")
	}
	if !previewLineStands(pair, n, []string{"n@globex.test"}, a, nil) {
		t.Error("a new contact on another domain still shares the number")
	}
	if previewLineStands(pair, n, nil, ids.New[ids.ContactKind]().UUID, nil) {
		t.Error("a contact that does not hold the number is no pair")
	}
	if len(withNewHolder(pair, n, []string{"x@acme.test", "y@acme.test"})) != 4 || len(pair) != 2 {
		t.Error("withNewHolder must add one holder per address and leave its input alone")
	}
}

func TestSharedPhoneEvidenceNamesTheNumber(t *testing.T) {
	evidence := sharedPhoneEvidence("+491755550101")
	if len(evidence) != 1 || evidence[0][evidenceLeftKey] != "+491755550101" || evidence[0][evidenceRightKey] != "+491755550101" {
		t.Errorf("evidence = %v", evidence)
	}
}

func TestARoleLabelOnEitherSideIsNoLineName(t *testing.T) {
	if _, ok := lineNameEvidence("Sáles", "Sales"); ok {
		t.Error("an incumbent role label must give no evidence")
	}
	role := []map[string]any{{evidenceFieldKey: fieldFullName, evidenceLeftKey: "Sáles", evidenceRightKey: "Sales", evidenceSignalKey: evidenceSignalCollide}}
	if !roleNameOnlyEvidence(role) {
		t.Error("a role label on the right side must count")
	}
}

func TestLineHolderIDsAreDistinctAndExcludeTheCreated(t *testing.T) {
	a, b, c := ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID, ids.New[ids.ContactKind]().UUID
	holders := []phoneHolder{{id: a}, {id: b, name: "Zoe Berg", email: "b@acme.test"}, {id: b, email: "b2@acme.test"}, {id: c}}
	got := lineHolderIDs(holders, a)
	if len(got) != 2 || got[0] != b || got[1] != c {
		t.Errorf("lineHolderIDs = %v, want [%s %s]", got, b, c)
	}
	if nameFor([]nameOf{{id: b, name: "Bea"}}, b) != "Bea" || nameFor(nil, b) != "" {
		t.Error("nameFor must answer the held name or empty")
	}
	if s := idStrings([]ids.UUID{a}); len(s) != 1 || s[0] != a.String() {
		t.Errorf("idStrings = %v", s)
	}
	holdsOnlyAPhone := []phoneHolder{{id: a}, {id: b}, {id: c, email: "c@acme.test"}}
	if !heldBy(holdsOnlyAPhone, a) {
		t.Error("a holder with no address is still a holder")
	}
}

func TestPhoneOnlyPairsPlausibleNames(t *testing.T) {
	for _, tc := range []struct {
		left, right string
		ok          bool
	}{
		{"Anna Berg", "Tom Keller", false},
		{"Anna Berg", "Tom Berg", false},
		{"Stephanie Berg", "S. Berg", true},
		{"Anna", "Anna Berg", true},
		{"Ola", "Kim Lund", false},
		{"Ola", "Kim", false},
		{"Lund", "Kim Lund", true},
		{"Anna Berg", "Berg, Anna", true},
		{"Info", "Anna Berg", false},
		{"Sales", "Sales", false},
	} {
		if phoneNamesAgree(tc.left, tc.right) != tc.ok || phoneNamesAgree(tc.right, tc.left) != tc.ok {
			t.Errorf("%q and %q want %v", tc.left, tc.right, tc.ok)
		}
	}
}

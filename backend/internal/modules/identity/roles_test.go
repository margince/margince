// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The role editor's DB-free half: the document shape it writes, the decode it
// reads back with, and the two 404s it has to keep apart.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/identity/internal/policy"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The one that matters most, and the reason storedGrant exists at all: what the
// editor WRITES has to be what the authorization path READS. principal.
// ObjectGrant carries the same four booleans with no json tags, so a grant
// marshalled from it lands as {"Create":true,…} and policy.Parse — which decodes
// lower-case — reads four falses. The write would succeed, the audit row would
// look right, and the member would still be denied.
func TestAStoredGrantRoundTripsThroughThePolicyParserThatEnforcesIt(t *testing.T) {
	raw, err := json.Marshal(storedGrant{Create: true, Read: true, Update: false, Delete: true})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	doc, err := policy.Parse([]byte(`{"row_scope":"team","objects":{"deal":`+string(raw)+`}}`), policy.Vocabulary{})
	if err != nil {
		t.Fatalf("policy.Parse: %v", err)
	}
	got := doc.Objects["deal"]
	// Read through the merge, which is the shape the gate actually consults.
	merged := policy.Merge(map[string]policy.Document{"rep": doc}, policy.Vocabulary{}).Objects["deal"]
	if !merged.Create || !merged.Read || merged.Update || !merged.Delete {
		t.Fatalf("the grant the editor wrote resolved to %+v after Parse+Merge; "+
			"want create+read+delete and no update (%+v was parsed)", merged, got)
	}
}

func TestDecodeRoleObjectsAnswersAnEmptyMapRatherThanNilForADocumentWithNoGrants(t *testing.T) {
	for name, raw := range map[string][]byte{
		"absent column": nil,
		"empty object":  []byte(`{}`),
		"no objects":    []byte(`{"row_scope":"own"}`),
		"empty objects": []byte(`{"objects":{}}`),
	} {
		got, err := decodeRoleObjects(raw)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		// Nil would reach the wire as `null`, which reads as "unknown". What is
		// known is that this role grants nothing.
		if got == nil {
			t.Errorf("%s: decoded nil, want an empty non-nil map", name)
		}
	}
}

// A grant on an object this installation cannot name SURVIVES the read. It is
// what an operator has to see in order to clear it — policy.Parse drops it at
// authentication time so it authorizes nothing, and hiding it here would leave
// the operator with a document they cannot reconcile with what the screen shows.
func TestDecodeRoleObjectsKeepsAGrantThisInstallationCannotName(t *testing.T) {
	got, err := decodeRoleObjects([]byte(`{"objects":{"ext_gone_thing":{"read":true},"deal":{"read":true}}}`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, ok := got["ext_gone_thing"]; !ok {
		t.Errorf("the removed unit's grant was dropped; got %v", got)
	}
	if !got["ext_gone_thing"].Read {
		t.Error("the removed unit's grant lost its read verb")
	}
}

// Unreadable bytes are an ERROR, not an empty map. The caller is about to be
// shown, or to edit, what the row says; answering "no grants" for a document
// nobody can read would be a lie in the safe direction on the one screen whose
// job is to report the document honestly.
func TestDecodeRoleObjectsRefusesADocumentItCannotRead(t *testing.T) {
	if _, err := decodeRoleObjects([]byte(`not json`)); err == nil {
		t.Fatal("an unreadable permissions document decoded without error")
	}
}

// The two 404s this surface answers must stay distinguishable: an admin who
// mistyped a ROLE and one who mistyped an OBJECT have to look in different
// places, and a client that has to say which needs the code, not the prose.
func TestTheTwoNotFoundRefusalsCarryDistinctCodes(t *testing.T) {
	cases := map[string]struct {
		err      error
		wantCode string
	}{
		"unknown role":   {errUnknownRole, "unknown_role"},
		"unknown object": {errUnknownObject, "unknown_object"},
	}
	for name, c := range cases {
		// Applied in the same sequence the handler applies them, so the test
		// covers the composition rather than each refusal in isolation.
		rendered := unknownObjectRefusal(unknownRoleRefusal(c.err))
		var detailed *httperr.DetailedError
		if !errors.As(rendered, &detailed) {
			t.Errorf("%s: rendered as %T, want a DetailedError carrying a code", name, rendered)
			continue
		}
		if detailed.Status != http.StatusNotFound || detailed.Code != c.wantCode {
			t.Errorf("%s: %d/%q, want 404/%q", name, detailed.Status, detailed.Code, c.wantCode)
		}
	}
	// Anything else passes through untouched — the pair must not swallow an
	// unrelated failure into a 404 that says the role does not exist.
	other := errors.New("connection reset")
	if got := unknownObjectRefusal(unknownRoleRefusal(other)); !errors.Is(got, other) {
		t.Errorf("an unrelated error was rewritten to %v", got)
	}
	// Both still read as ErrNotFound for anything matching on the taxonomy.
	if !errors.Is(errUnknownObject, apperrors.ErrNotFound) {
		t.Error("errUnknownObject does not wrap ErrNotFound and would not render 404 unrendered")
	}
}

func TestWireRoleCarriesTheStoredGrantsAndNeverANullMap(t *testing.T) {
	wire := wireRole(roleRow{
		Key: "rep", Name: "Rep", IsSystem: true, Version: 7,
		Objects: map[string]storedGrant{"ext_notes_note": {Read: true, Create: true}},
	})
	if wire.Key != "rep" || wire.Name != "Rep" || !wire.IsSystem {
		t.Errorf("identity fields lost: %+v", wire)
	}
	// The version has to ride the row: it is what the client echoes in If-Match,
	// and a response that dropped it would leave every subsequent write
	// unguarded while looking like it had a guard available.
	if wire.Version != 7 {
		t.Errorf("version = %d, want 7", wire.Version)
	}
	got := wire.Objects["ext_notes_note"]
	if !got.Read || !got.Create || got.Update || got.Delete {
		t.Errorf("grant = %+v, want read+create only", got)
	}
	// A role with no grants maps to `{}`, not `null` — see decodeRoleObjects.
	if empty := wireRole(roleRow{Key: "k"}).Objects; empty == nil {
		t.Error("a role with no grants wired a nil objects map")
	}
}

// Each role-editor conflict answers 409 with its own code, so a client can say
// which one happened and what to do next.
func TestRefuseWriteWithoutReadFollowsTheObjectsOfferedVerbs(t *testing.T) {
	if err := refuseWriteWithoutRead("contact", storedGrant{Update: true}); !errors.Is(err, errWriteNeedsRead) {
		t.Errorf("update without read on contact: err = %v", err)
	}
	for object, g := range map[string]storedGrant{
		"contact":      {Read: true, Delete: true},
		"audit_log":    {Read: true},
		"system_reset": {Delete: true},
		"company":      {},
	} {
		if err := refuseWriteWithoutRead(object, g); err != nil {
			t.Errorf("%s %+v refused: %v", object, g, err)
		}
	}
	var detailed *httperr.DetailedError
	if !errors.As(roleEditRefusal(errWriteNeedsRead), &detailed) ||
		detailed.Status != http.StatusUnprocessableEntity || detailed.Code != "write_needs_read" {
		t.Errorf("write without read rendered as %+v, want 422/write_needs_read", detailed)
	}
	if !errors.As(roleEditRefusal(errNotSystemRole), &detailed) || detailed.Code != "custom_role" {
		t.Errorf("custom role restore rendered as %+v, want custom_role", detailed)
	}
}

func TestTheRoleEditorConflictsCarryDistinctCodes(t *testing.T) {
	for cause, want := range map[error]string{
		errRoleNameTaken:  "role_name_taken",
		errSystemRole:     "system_role",
		errRoleInUse:      "role_in_use",
		errAdminRoleFloor: "admin_role_floor",
	} {
		var detailed *httperr.DetailedError
		if !errors.As(roleEditRefusal(cause), &detailed) {
			t.Errorf("%v: not rendered with a code", cause)
			continue
		}
		if detailed.Status != http.StatusConflict || detailed.Code != want {
			t.Errorf("%v: %d/%q, want 409/%q", cause, detailed.Status, detailed.Code, want)
		}
	}
	// Widening is a permission, not a conflict: the same write succeeds for an
	// admin, so the refusal is 403 with its own code.
	var widening *httperr.DetailedError
	if !errors.As(roleEditRefusal(errWideningRequiresAdmin), &widening) ||
		widening.Status != http.StatusForbidden || widening.Code != "widening_requires_admin" {
		t.Errorf("widening by a non-admin rendered as %+v, want 403/widening_requires_admin", widening)
	}
	var archived *httperr.DetailedError
	if !errors.As(archivedRoleRefusal(errArchivedRoleHeld), &archived) ||
		archived.Status != http.StatusConflict || archived.Code != "archived_role_held" {
		t.Errorf("an archived role held rendered as %+v, want 409/archived_role_held", archived)
	}
	other := errors.New("connection reset")
	if got := roleEditRefusal(other); !errors.Is(got, other) {
		t.Errorf("an unrelated error was rewritten to %v", got)
	}
}

// The wire carries the row scope and the archive stamp, or an editor cannot
// show either.
func TestWireRoleCarriesRowScopeAndArchivedAt(t *testing.T) {
	archived := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	wire := wireRole(roleRow{Key: "custom_x", RowScope: principal.RowScopeTeam, ArchivedAt: &archived})
	if wire.RowScope != "team" || wire.ArchivedAt == nil || !wire.ArchivedAt.Equal(archived) {
		t.Errorf("wire = scope %q archived %v, want team and %v", wire.RowScope, wire.ArchivedAt, archived)
	}
}

// Only the verbs a write turns on are what the caller must hold; narrowing
// asks nothing of them.
func TestGrantAddedIsOnlyTheVerbsTurnedOn(t *testing.T) {
	before := storedGrant{Read: true, Delete: true}
	after := storedGrant{Read: true, Create: true}
	if got := grantAdded(before, after); got != (storedGrant{Create: true}) {
		t.Errorf("added = %+v, want create only", got)
	}
	if got := grantAdded(before, storedGrant{}); got != (storedGrant{}) {
		t.Errorf("revoking everything added %+v", got)
	}
}

func TestAKeyIsDerivedFromAnyName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Đội bán hàng":                  "custom_i_b_n_h_ng",
		"日本":                            "custom_role",
		strings.Repeat("Regional ", 10): "custom_regional_regional_regional_regional_regi",
	} {
		if got := roleKeyBase(name); got != want {
			t.Errorf("%q got key %q, want %q", name, got, want)
		}
	}
}

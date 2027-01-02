// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The composed-extension inventory's join, exercised without a request: the
// handler is three lines of transport over composedExtensionInventory, and it
// is the JOIN that can be wrong.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	extensionsapi "github.com/margince/margince/backend/internal/contracts/extensions"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// inventoryFixture is the shape a real composed set has: two units, one owning
// records and running a job, one owning neither — which is the common case and
// the one whose empty lists must not come back nil.
func inventoryFixture() ([]extension.Extension, []extension.Verb, []composedJob) {
	exts := []extension.Extension{
		{Name: "notes", Version: "1.0.0"},
		{Name: "de", Version: "0.1.0"},
	}
	verbs := []extension.Verb{
		{Unit: "notes", Route: "/ext/notes/add", Method: "POST", RbacObject: "ext_notes_note"},
		{Unit: "notes", Route: "/ext/notes/list", Method: "GET", RbacObject: "ext_notes_note"},
		// Same path, second method: two operations, and both must be reported —
		// collapsing them would hide a destructive verb behind a harmless one.
		{Unit: "notes", Route: "/ext/notes/list", Method: "DELETE", RbacObject: "ext_notes_note"},
		{Unit: "notes", Route: "/ext/notes/sign", Method: "POST", RbacObject: "ext_notes_signing_key"},
		// A unit that owns no records declares no object; its entry must still
		// carry an empty list rather than a null one.
		{Unit: "de", Route: "/ext/de/probe", Method: "GET"},
	}
	jobs := []composedJob{{decl: extension.JobDeclaration{
		Unit: "notes", Job: "heartbeat", Cadence: time.Minute,
	}}}
	return exts, verbs, jobs
}

func TestExtensionInventoryGroupsEveryContributionUnderItsDeclaringUnit(t *testing.T) {
	got := composedExtensionInventory(inventoryFixture())

	if len(got) != 2 {
		t.Fatalf("inventory has %d units, want 2", len(got))
	}
	// Sorted by name, not by composition order: "de" was declared second.
	if got[0].Name != "de" || got[1].Name != "notes" {
		t.Fatalf("units = %q, %q; want them sorted by name", got[0].Name, got[1].Name)
	}
	notes := got[1]
	if notes.Version != "1.0.0" {
		t.Errorf("version = %q, want the unit's declared 1.0.0", notes.Version)
	}
	// De-duplicated (one object on three operations) and sorted.
	wantObjects := []string{"ext_notes_note", "ext_notes_signing_key"}
	if !slices.Equal(notes.RbacObjects, wantObjects) {
		t.Errorf("rbac_objects = %v, want %v", notes.RbacObjects, wantObjects)
	}
	// Sorted by path, then by method — so one path's verbs stay adjacent rather
	// than scattering across the unit.
	wantRoutes := []extensionsapi.ComposedExtensionRoute{
		{Method: "POST", Path: "/ext/notes/add"},
		{Method: "DELETE", Path: "/ext/notes/list"},
		{Method: "GET", Path: "/ext/notes/list"},
		{Method: "POST", Path: "/ext/notes/sign"},
	}
	if !slices.Equal(notes.Routes, wantRoutes) {
		t.Errorf("routes = %v, want %v", notes.Routes, wantRoutes)
	}
	if !slices.Equal(notes.Jobs, []string{"heartbeat"}) {
		t.Errorf("jobs = %v, want [heartbeat]", notes.Jobs)
	}
}

// A unit contributing nothing must come back with EMPTY lists, never nil: `[]`
// on the wire says "this unit contributes none", `null` says nothing at all,
// and a client rendering a grouping UI has to tell those apart.
func TestExtensionInventoryAnswersEmptyRatherThanNullForAUnitThatOwnsNothing(t *testing.T) {
	got := composedExtensionInventory(inventoryFixture())
	de := got[0]
	if de.Name != "de" {
		t.Fatalf("expected the record-less unit first, got %q", de.Name)
	}
	if de.RbacObjects == nil {
		t.Error("rbac_objects is nil; a unit owning no records contributes an empty list")
	}
	if de.Routes == nil {
		t.Error("routes is nil; every unit publishes at least one and the field is never absent")
	}
	if de.Jobs == nil {
		t.Error("jobs is nil; a unit running no job contributes an empty list")
	}
	if len(de.RbacObjects) != 0 || len(de.Jobs) != 0 {
		t.Errorf("de contributed %v / %v, want neither", de.RbacObjects, de.Jobs)
	}
}

// The inventory never attributes another unit's contribution. This is the
// failure the grouping UI would show as "granting notes' object turns on de's
// screen", and the reason unitRbacObjects reads the verb's Unit field rather
// than splitting the ext_<unit>_ prefix — that prefix is not injective
// (extrbac.go), so parsing it back would be a guess.
func TestExtensionInventoryNeverAttributesAnotherUnitsContribution(t *testing.T) {
	// Two unit names that derive ONE namespace token: `crm-demo` underscores to
	// `crm_demo`, which is also `crm`'s own prefix for an object named
	// `demo_widget`. A prefix-splitting implementation gets this wrong.
	exts := []extension.Extension{{Name: "crm", Version: "1"}, {Name: "crm-demo", Version: "1", RecordKinds: []extension.RecordKindDeclaration{{Kind: "gadget"}}}}
	verbs := []extension.Verb{
		{Unit: "crm", Route: "/ext/crm/a", Method: "GET", RbacObject: "ext_crm_demo_widget"},
		{Unit: "crm-demo", Route: "/ext/crm-demo/b", Method: "GET", RbacObject: "ext_crm_demo_thing"},
	}
	got := composedExtensionInventory(exts, verbs, nil)

	if !slices.Equal(got[0].RbacObjects, []string{"ext_crm_demo_widget"}) {
		t.Errorf("crm's objects = %v, want only its own", got[0].RbacObjects)
	}
	if !slices.Equal(got[1].RbacObjects, []string{"ext_crm_demo_gadget", "ext_crm_demo_thing"}) {
		t.Errorf("crm-demo's objects = %v, want only its own", got[1].RbacObjects)
	}
	if !slices.Equal(got[0].Routes, []extensionsapi.ComposedExtensionRoute{{Method: "GET", Path: "/ext/crm/a"}}) {
		t.Errorf("crm's routes = %v, want only its own", got[0].Routes)
	}
}

// An installation with no units enabled — every installation but this one —
// answers an empty inventory rather than nil, so the response carries
// `{"extensions": []}` and a client needs no null branch.
func TestExtensionInventoryOfAVanillaInstallationIsEmptyNotNull(t *testing.T) {
	got := composedExtensionInventory(nil, nil, nil)
	if got == nil {
		t.Fatal("inventory is nil; an installation with no extensions has an empty set, not an absent one")
	}
	if len(got) != 0 {
		t.Fatalf("inventory = %v, want empty", got)
	}
}

// The accessor and the boot must agree. RegisterExtensions records the declared
// set in the composition it answers, and the inventory reads it back. Without
// this, the handler could report an installation that is not the one serving.
func TestRegisterExtensionsRecordsTheSetTheInventoryReadsBack(t *testing.T) {
	composed, err := RegisterExtensions(composableAll([]extension.Extension{{Name: "inv-unit", Version: "9.9.9"}}), nil, nil)
	if err != nil {
		t.Fatalf("RegisterExtensions: %v", err)
	}
	got := composed.Units()
	if len(got) != 1 || got[0].Name != "inv-unit" || got[0].Version != "9.9.9" {
		t.Fatalf("ComposedExtensions() = %v, want the set RegisterExtensions was handed", got)
	}
}

// The list is gated by a grant, not by the admin role. The ops role reads it
// through the same grant.
func TestExtensionListAnswersTheHolderOfTheReadGrantAndRefusesTheRest(t *testing.T) {
	t.Parallel()
	as := func(grants map[string]principal.ObjectGrant) int {
		ctx := principal.WithActor(context.Background(), principal.Principal{
			Type: principal.PrincipalHuman, Permissions: principal.Permissions{Objects: grants},
		})
		rec := httptest.NewRecorder()
		extensionsHandlers{}.ListExtensions(rec, httptest.NewRequest(http.MethodGet, "/v1/extensions", nil).WithContext(ctx))
		return rec.Code
	}
	if got := as(map[string]principal.ObjectGrant{"extension_access": {Read: true}}); got != http.StatusOK {
		t.Errorf("a holder of extension_access.read → %d, want 200", got)
	}
	if got := as(map[string]principal.ObjectGrant{"job_health": {Read: true}}); got != http.StatusForbidden {
		t.Errorf("a caller without extension_access → %d, want 403", got)
	}
}

func TestExtensionInventoryListsWhatAUnitBorrowsFromTheCore(t *testing.T) {
	t.Parallel()
	exts := []extension.Extension{
		{Name: "summaries", Needs: []extension.Need{{Capability: extension.CapabilityObjects, Reason: "Keeps."}, {Capability: extension.CapabilityModels, Reason: "Writes."}}},
		{Name: "plain"},
	}
	got := composedExtensionInventory(exts, nil, nil)
	if got[0].Name != "plain" || got[0].Needs != nil {
		t.Errorf("a unit declaring no need = %+v, want Needs absent", got[0])
	}
	want := []extensionsapi.ComposedExtensionNeed{{Capability: "models", Reason: "Writes."}, {Capability: "objects", Reason: "Keeps."}}
	if got[1].Needs == nil || !slices.Equal(*got[1].Needs, want) {
		t.Errorf("needs = %+v, want %+v sorted by capability", got[1].Needs, want)
	}
}

func TestASetupItemIsMissingUntilItsValueIsStored(t *testing.T) {
	t.Parallel()
	unit := extension.Extension{
		Name: "feed",
		Secrets: []extension.SecretsRequest{
			{Key: "api-key", Scope: extension.SecretScopeWorkspace},
			{Key: "personal-token", Scope: extension.SecretScopeUser},
			{Key: "signing", Scope: extension.SecretScopeWorkspace},
		},
		OAuthApps: []extension.OAuthApp{{Provider: "acme", Title: "Acme CRM"}},
	}
	all := setupVisibility{secrets: true, apps: true}
	got := unitSetupMissing(unit, all, map[string]bool{"signing": true}, map[string]bool{})
	want := []extensionsapi.ComposedExtensionSetupItem{
		{Kind: extensionsapi.ComposedExtensionSetupItemKindWorkspaceSecret, Name: "api-key"},
		{Kind: extensionsapi.ComposedExtensionSetupItemKindOauthApp, Name: "Acme CRM"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("missing = %+v, want the unset workspace key and the unstored app, not the user's own token", got)
	}
	if got := unitSetupMissing(unit, all, map[string]bool{"api-key": true, "signing": true}, map[string]bool{"acme": true}); len(got) != 0 {
		t.Errorf("with everything stored, missing = %+v, want none", got)
	}
}

// A unit that declares nothing to set up is ready, and the list says so with an
// empty array rather than leaving the field out.
func TestAUnitWithNothingToSetUpIsListedReady(t *testing.T) {
	t.Parallel()
	composed := &Extensions{units: []extension.Extension{{Name: "plain", Version: "1.0.0"}}}
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"extension_access": {Read: true}}},
	})
	rec := httptest.NewRecorder()
	extensionsHandlers{extensions: composed}.ListExtensions(rec, httptest.NewRequest(http.MethodGet, "/v1/extensions", nil).WithContext(ctx))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"setup_missing":[]`) {
		t.Errorf("list → %d %s, want the unit with an empty setup_missing", rec.Code, rec.Body.String())
	}
}

func TestASetupPartTheCallerMayNotReadIsLeftOut(t *testing.T) {
	t.Parallel()
	unit := extension.Extension{
		Name:      "feed",
		Secrets:   []extension.SecretsRequest{{Key: "api-key", Scope: extension.SecretScopeWorkspace}},
		OAuthApps: []extension.OAuthApp{{Provider: "acme", Title: "Acme CRM"}},
	}
	appsOnly := setupVisibility{apps: true}
	got := unitSetupMissing(unit, appsOnly, nil, nil)
	if len(got) != 1 || got[0].Kind != extensionsapi.ComposedExtensionSetupItemKindOauthApp {
		t.Errorf("a capture_settings reader who is no admin sees %+v, want the app only", got)
	}
	secretsOnly := setupVisibility{secrets: true}
	got = unitSetupMissing(unit, secretsOnly, nil, nil)
	if len(got) != 1 || got[0].Kind != extensionsapi.ComposedExtensionSetupItemKindWorkspaceSecret {
		t.Errorf("an admin without capture_settings.read sees %+v, want the secret only", got)
	}
	if !appsOnly.hides(unit) || !secretsOnly.hides(unit) || (setupVisibility{secrets: true, apps: true}).hides(unit) {
		t.Error("hides must report a declared part the caller may not read, and only then")
	}
	if (setupVisibility{}).hides(extension.Extension{Name: "plain"}) {
		t.Error("a unit with nothing to set up hides nothing")
	}
}

// A reader with the inventory grant alone may read neither part, so the list
// cannot call the unit ready and leaves the field out.
func TestAnInventoryReaderIsNotToldWhetherAUnitIsReady(t *testing.T) {
	t.Parallel()
	composed := &Extensions{units: []extension.Extension{{
		Name: "feed", Version: "1.0.0",
		Secrets:   []extension.SecretsRequest{{Key: "api-key", Scope: extension.SecretScopeWorkspace}},
		OAuthApps: []extension.OAuthApp{{Provider: "acme", Title: "Acme CRM"}},
	}}}
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"extension_access": {Read: true}}},
	})
	rec := httptest.NewRecorder()
	extensionsHandlers{extensions: composed}.ListExtensions(rec, httptest.NewRequest(http.MethodGet, "/v1/extensions", nil).WithContext(ctx))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "setup_missing") {
		t.Errorf("list → %d %s, want no setup_missing for a reader of neither setting", rec.Code, rec.Body.String())
	}
}

// An operator sees that a unit reads captured mail before granting it anything.
func TestExtensionInventoryNamesAUnitsMailHooks(t *testing.T) {
	t.Parallel()
	deal := func(context.Context, extension.MailView, extension.MailDeal) (extension.MailDeal, error) {
		return extension.MailDeal{}, nil
	}
	exts := []extension.Extension{
		{Name: "deal-rules", MailHooks: extension.MailHooks{Deal: deal, Reasons: []string{"po_number", "credit_hold"}}},
		{Name: "plain"},
	}
	got := composedExtensionInventory(exts, nil, nil)
	if got[1].Name != "plain" || got[1].MailHooks != nil {
		t.Errorf("a unit with no hook = %+v, want MailHooks absent", got[1])
	}
	hooks := got[0].MailHooks
	if hooks == nil {
		t.Fatal("the inventory does not name the unit's mail hooks")
	}
	if hooks.Parties || !hooks.Deal || hooks.BodyCharacters != extension.MailBodyCharacters ||
		!slices.Equal(hooks.Reasons, []string{"credit_hold", "po_number"}) || len(hooks.Reads) != 3 {
		t.Errorf("mail hooks = %+v, want the deal hook, both reasons sorted and three reads", *hooks)
	}
}

// An operator sees that a unit reads captured chat before granting it anything.
func TestExtensionInventoryNamesAUnitsChatHooks(t *testing.T) {
	t.Parallel()
	recap := func(_ context.Context, _ extension.RecapView, facts extension.RecapFacts) (extension.RecapFacts, error) {
		return facts, nil
	}
	exts := []extension.Extension{
		{Name: "chat-rules", ChatHooks: extension.ChatHooks{RecapInput: recap, Reasons: []string{"vendor", "known_vendor"}}},
		{Name: "plain"},
	}
	got := composedExtensionInventory(exts, nil, nil)
	if got[1].Name != "plain" || got[1].ChatHooks != nil {
		t.Errorf("a unit with no hook = %+v, want ChatHooks absent", got[1])
	}
	hooks := got[0].ChatHooks
	if hooks == nil {
		t.Fatal("the inventory does not name the unit's chat hooks")
	}
	if hooks.Counterparty || !hooks.Recap || hooks.TextCharacters != extension.ChatTextCharacters ||
		!slices.Equal(hooks.Reasons, []string{"known_vendor", "vendor"}) {
		t.Errorf("chat hooks = %+v, want the recap hook and both reasons sorted", *hooks)
	}
	// A recap-only unit never reads a chat message, so none is listed.
	if len(hooks.Reads) != 1 || hooks.Reads[0] != "recap_record" {
		t.Errorf("reads = %v, want only the recap record", hooks.Reads)
	}
}

// A unit with only a birth hold still says it can hold, and lists the chat reads.
func TestExtensionInventoryNamesABirthHoldOnlyUnit(t *testing.T) {
	t.Parallel()
	hold := func(_ context.Context, _ extension.ChatView, who extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		return who, nil
	}
	got := composedExtensionInventory([]extension.Extension{{Name: "holder", ChatHooks: extension.ChatHooks{BirthHold: hold, Reasons: []string{"known_vendor"}}}}, nil, nil)
	hooks := got[0].ChatHooks
	wantReads := []string{"provider", "channel", "sender", "text"}
	var gotReads []string
	if hooks != nil {
		for _, read := range hooks.Reads {
			gotReads = append(gotReads, string(read))
		}
	}
	if hooks == nil || !hooks.BirthHold || hooks.Counterparty || hooks.Recap || !slices.Equal(gotReads, wantReads) {
		t.Errorf("chat hooks = %+v, want birth hold only with the chat reads", hooks)
	}
}

// An operator sees which AI sites a unit rewrites, and why, before granting it
// the models.
func TestUnitSiteOverridesListsOnlyTheUnitsOwn(t *testing.T) {
	t.Parallel()
	all := []extension.AITaskOverride{
		{Unit: "de", Task: "capture", Site: "a", Mode: extension.OverrideModeAppend, System: "x", Reason: "Fits German mail."},
		{Unit: "other", Task: "capture", Site: "b", Mode: extension.OverrideModeReplace, System: "y", Reason: "Not this unit."},
		{Unit: "de", Task: "summary", Site: "c", Mode: extension.OverrideModePrepend, AnswerSchema: "{}", Reason: "Fits German notes."},
	}
	if got := unitSiteOverrides("plain", all); got != nil {
		t.Errorf("a unit with none = %+v, want nil", *got)
	}
	got := unitSiteOverrides("de", all)
	if got == nil || len(*got) != 2 {
		t.Fatalf("overrides = %v, want the unit's two", got)
	}
	first := (*got)[0]
	if first.Task != "capture" || first.Site != "a" || first.Mode != extensionsapi.ComposedExtensionAiTaskOverrideModeAppend ||
		first.Reason != "Fits German mail." || first.Hash != all[0].ContentHash() {
		t.Errorf("first override = %+v, want the task, site, mode, reason and hash of the declaration", first)
	}
	if !first.ChangesText || (*got)[1].ChangesText {
		t.Errorf("changes_text = %v and %v, want true for system text and false for a schema-only override", first.ChangesText, (*got)[1].ChangesText)
	}
}

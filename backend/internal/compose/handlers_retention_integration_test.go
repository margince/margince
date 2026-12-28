// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The retention-authoring HTTP surface over a real pool (GCS-WIRE-1..5).
//
// The store's own integration test proves the gate, the audit row and the
// database's uniqueness. This one proves the WIRE: the status codes the SPA
// branches on, and the JSON shape it decodes. Those are the contract the
// frontend was built against, and a handler that returned the right data under
// the wrong status would pass every store test while breaking every client.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func retentionHumanCtx(e *integration.Env, grant principal.ObjectGrant) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + ids.NewV7().String(), UserID: ids.NewV7(),
		Permissions: principal.Permissions{
			Objects:  map[string]principal.ObjectGrant{"retention_policy": grant},
			RowScope: principal.RowScopeAll,
		},
	})
}

// TestRetentionPolicyHandlersSpeakTheContract walks the five statuses the SPA
// branches on: 200 list, 201 create, 409 duplicate scope, 422 unauthorable
// scope, 200 patch, 204 delete, 404 after.
func TestRetentionPolicyHandlersSpeakTheContract(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.SeedRetentionPolicies(t, e)
	h := privacy.NewHandlers(e.DB(), StoredConfig(e.Pool))

	admin := retentionHumanCtx(e, principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true})

	// GET the seeded ladder.
	rec := httptest.NewRecorder()
	h.ListRetentionPolicies(rec,
		httptest.NewRequest(http.MethodGet, "/v1/retention-policies", nil).WithContext(admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200 (body %s)", rec.Code, rec.Body)
	}
	var page struct {
		Data []complianceapi.RetentionPolicy `json:"data"`
		Page commonapi.PageInfo              `json:"page"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(page.Data) == 0 {
		t.Fatal("the seeded ladder came back empty")
	}
	if page.Page.HasMore {
		t.Error("has_more is true on a collection bounded by the scope count")
	}
	// The wire carries scope AND its split halves, so a client can group rows
	// without parsing the enum.
	for _, p := range page.Data {
		if p.ObjectType == "" || string(p.Scope) == "" {
			t.Errorf("policy %s carries no scope/object_type: %+v", p.Id, p)
		}
	}

	// POST the seven-year won-deal policy: the regulated-client requirement.
	created := createRetentionPolicy(admin, t, h,
		`{"scope":"deal/won","retain_days":2555,"action":"archive","lawful_basis":"contract"}`,
		http.StatusCreated)
	if created.RetainDays != 2555 || created.Action != "archive" {
		t.Fatalf("created policy is not what was posted: %+v", created)
	}
	if created.SuppressedByPosture {
		t.Error("an archive policy reads as suppressed with no posture held")
	}

	// The same scope again is a CONFLICT, not an upsert: the SPA branches on 409
	// to say "edit the existing row".
	createRetentionPolicy(admin, t, h,
		`{"scope":"deal/won","retain_days":30,"action":"archive"}`, http.StatusConflict)

	// A scope the evaluator cannot act on is 422, not 400 or 500 — the frontend
	// relays the server's own sentence, so the classification has to be right.
	createRetentionPolicy(admin, t, h,
		`{"scope":"deal/abandoned","retain_days":30,"action":"archive"}`, http.StatusUnprocessableEntity)

	// PATCH is sparse: an omitted field is unchanged.
	patchRec := httptest.NewRecorder()
	h.UpdateRetentionPolicy(patchRec,
		httptest.NewRequest(http.MethodPatch, "/v1/retention-policies/"+created.Id.String(),
			strings.NewReader(`{"enabled":false}`)).WithContext(admin),
		commonapi.Id(created.Id))
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch status = %d, want 200 (body %s)", patchRec.Code, patchRec.Body)
	}
	var patched complianceapi.RetentionPolicy
	if err := json.Unmarshal(patchRec.Body.Bytes(), &patched); err != nil {
		t.Fatalf("decode patch: %v", err)
	}
	if patched.Enabled {
		t.Error("enabled:false did not disable the policy")
	}
	if patched.RetainDays != 2555 {
		t.Errorf("a sparse patch changed retain_days to %d — an omitted field must be unchanged",
			patched.RetainDays)
	}

	// DELETE is 204, and the row is gone rather than merely disabled.
	delRec := httptest.NewRecorder()
	h.DeleteRetentionPolicy(delRec,
		httptest.NewRequest(http.MethodDelete, "/v1/retention-policies/"+created.Id.String(), nil).
			WithContext(admin),
		commonapi.Id(created.Id))
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204 (body %s)", delRec.Code, delRec.Body)
	}
	againRec := httptest.NewRecorder()
	h.UpdateRetentionPolicy(againRec,
		httptest.NewRequest(http.MethodPatch, "/v1/retention-policies/"+created.Id.String(),
			strings.NewReader(`{"enabled":true}`)).WithContext(admin),
		commonapi.Id(created.Id))
	if againRec.Code != http.StatusNotFound {
		t.Errorf("patching a deleted policy = %d, want 404", againRec.Code)
	}
}

// createRetentionPolicy posts one policy, asserts the status, and decodes the
// body on success.
func createRetentionPolicy(ctx context.Context, t *testing.T, h privacy.Handlers,
	body string, wantStatus int,
) complianceapi.RetentionPolicy {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/retention-policies", strings.NewReader(body)).
		WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	h.CreateRetentionPolicy(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("create %s: status = %d, want %d (body %s)", body, rec.Code, wantStatus, rec.Body)
	}
	if wantStatus != http.StatusCreated {
		return complianceapi.RetentionPolicy{}
	}
	var out complianceapi.RetentionPolicy
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	return out
}

// TestRetentionPolicyHandlersRefuseARoleWithoutTheGrant is the negative half:
// the object is admin/ops-only on every verb, READ included, so a manager or rep
// gets 403 rather than a readable ladder.
func TestRetentionPolicyHandlersRefuseARoleWithoutTheGrant(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.SeedRetentionPolicies(t, e)
	h := privacy.NewHandlers(e.DB(), StoredConfig(e.Pool))
	rep := retentionHumanCtx(e, principal.ObjectGrant{})

	listRec := httptest.NewRecorder()
	h.ListRetentionPolicies(listRec,
		httptest.NewRequest(http.MethodGet, "/v1/retention-policies", nil).WithContext(rep))
	if listRec.Code != http.StatusForbidden {
		t.Errorf("list without a grant = %d, want 403", listRec.Code)
	}

	createRetentionPolicy(rep, t, h,
		`{"scope":"deal/won","retain_days":2555,"action":"archive"}`, http.StatusForbidden)

	settingsRec := httptest.NewRecorder()
	h.GetRetentionSettings(settingsRec,
		httptest.NewRequest(http.MethodGet, "/v1/retention/settings", nil).WithContext(rep))
	if settingsRec.Code != http.StatusForbidden {
		t.Errorf("posture read without a grant = %d, want 403", settingsRec.Code)
	}
}

// TestRetentionSettingsHandlersToggleThePostureAndReportIt covers GCS-WIRE-5,
// including the sparse-patch case a client retry produces.
func TestRetentionSettingsHandlersToggleThePostureAndReportIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.SeedRetentionPolicies(t, e)
	h := privacy.NewHandlers(e.DB(), StoredConfig(e.Pool))
	admin := retentionHumanCtx(e, principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true})

	// An installation nobody has configured reads as the registered default —
	// storage limitation on, which is what "compliant out of the box" means.
	if got := readRetentionPosture(admin, t, h); got {
		t.Error("a fresh installation defaults to retain-only; it must default to enforcing")
	}

	patchRec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/v1/retention/settings",
		strings.NewReader(`{"retain_only":true}`)).WithContext(admin)
	req.Header.Set("Content-Type", "application/json")
	h.UpdateRetentionSettings(patchRec, req)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("posture patch = %d, want 200 (body %s)", patchRec.Code, patchRec.Body)
	}
	if !readRetentionPosture(admin, t, h) {
		t.Fatal("the posture did not survive its own write")
	}

	// A patch naming no field is a no-op that answers with the current posture:
	// an idempotent client retry must not be an error, and must not clear it.
	emptyRec := httptest.NewRecorder()
	emptyReq := httptest.NewRequest(http.MethodPatch, "/v1/retention/settings",
		strings.NewReader(`{}`)).WithContext(admin)
	emptyReq.Header.Set("Content-Type", "application/json")
	h.UpdateRetentionSettings(emptyRec, emptyReq)
	if emptyRec.Code != http.StatusOK {
		t.Fatalf("empty posture patch = %d, want 200 (body %s)", emptyRec.Code, emptyRec.Body)
	}
	if !readRetentionPosture(admin, t, h) {
		t.Error("an empty patch cleared the posture")
	}

	// Every destructive seeded policy now reports itself suppressed on the wire,
	// which is the reading the screen renders.
	listRec := httptest.NewRecorder()
	h.ListRetentionPolicies(listRec,
		httptest.NewRequest(http.MethodGet, "/v1/retention-policies", nil).WithContext(admin))
	var page struct {
		Data []complianceapi.RetentionPolicy `json:"data"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	var destructive, suppressed int
	for _, p := range page.Data {
		if p.Action == "anonymize" || p.Action == "erase" {
			destructive++
			if p.SuppressedByPosture {
				suppressed++
			}
		} else if p.SuppressedByPosture {
			t.Errorf("%s reads as suppressed, but archiving retains", p.Scope)
		}
	}
	if destructive == 0 || suppressed != destructive {
		t.Errorf("%d of %d destructive policies report suppressed_by_posture", suppressed, destructive)
	}
}

// readRetentionPosture GETs the posture and decodes it.
func readRetentionPosture(ctx context.Context, t *testing.T, h privacy.Handlers) bool {
	t.Helper()
	rec := httptest.NewRecorder()
	h.GetRetentionSettings(rec,
		httptest.NewRequest(http.MethodGet, "/v1/retention/settings", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("posture read = %d, want 200 (body %s)", rec.Code, rec.Body)
	}
	var out complianceapi.RetentionSettings
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode posture: %v", err)
	}
	return out.RetainOnly
}

// A null clears a nullable field, and cannot clear one the schema never allows
// to be null.
//
// A decoded pointer reads a JSON null and an omitted key the same way, so the
// handler read the raw body for explicit nulls. Without that, an admin clearing
// a lawful basis was told the save worked while the old basis stood.
func TestARetentionPolicyPatchTellsANullFromAnOmission(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	h := privacy.NewHandlers(e.DB(), StoredConfig(e.Pool))
	admin := retentionHumanCtx(e, principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true})

	created := createRetentionPolicy(admin, t, h,
		`{"scope":"deal/lost","retain_days":30,"action":"archive","lawful_basis":"contract"}`,
		http.StatusCreated)
	if created.LawfulBasis == nil || *created.LawfulBasis != "contract" {
		t.Fatalf("the policy was created without the basis it named: %+v", created.LawfulBasis)
	}

	// Omitted leaves it standing, which is what sparse means.
	kept := patchRetentionPolicy(admin, t, h, created.Id, `{"enabled":false}`, http.StatusOK)
	if kept.LawfulBasis == nil || *kept.LawfulBasis != "contract" {
		t.Errorf("an omitted lawful_basis was cleared: %+v", kept.LawfulBasis)
	}

	// An explicit null clears it, because the contract declares the field
	// nullable and a 200 that keeps the old basis is a success nobody can trust.
	cleared := patchRetentionPolicy(admin, t, h, created.Id, `{"lawful_basis":null}`, http.StatusOK)
	if cleared.LawfulBasis != nil {
		t.Errorf("lawful_basis = %q after a null, want it cleared", *cleared.LawfulBasis)
	}

	// retain_days is NOT NULL and the contract declares a plain integer, so a
	// null names no window. Refused, rather than a 200 that changes nothing.
	refused := httptest.NewRecorder()
	h.UpdateRetentionPolicy(refused,
		httptest.NewRequest(http.MethodPatch, "/v1/retention-policies/"+created.Id.String(),
			strings.NewReader(`{"retain_days":null}`)).WithContext(admin),
		commonapi.Id(created.Id))
	if refused.Code != http.StatusUnprocessableEntity {
		t.Errorf("a null retain_days answered %d, want 422 (body %s)", refused.Code, refused.Body)
	}
	after := retentionPolicyByID(admin, t, h, created.Id)
	if after.RetainDays != 30 {
		t.Errorf("the refused null changed retain_days to %d", after.RetainDays)
	}
}

// patchRetentionPolicy sends one PATCH and decodes the policy it answers with.
func patchRetentionPolicy(ctx context.Context, t *testing.T, h privacy.Handlers,
	id openapi_types.UUID, body string, wantStatus int,
) complianceapi.RetentionPolicy {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/v1/retention-policies/"+id.String(),
		strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	h.UpdateRetentionPolicy(rec, req, commonapi.Id(id))
	if rec.Code != wantStatus {
		t.Fatalf("patch %s: status = %d, want %d (body %s)", body, rec.Code, wantStatus, rec.Body)
	}
	var out complianceapi.RetentionPolicy
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode patch %s: %v", body, err)
	}
	return out
}

// retentionPolicyByID reads the stored row back through the list endpoint.
// An assertion about what a refusal left alone has to read the database, not
// the response it just refused.
func retentionPolicyByID(ctx context.Context, t *testing.T, h privacy.Handlers,
	id openapi_types.UUID,
) complianceapi.RetentionPolicy {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ListRetentionPolicies(rec,
		httptest.NewRequest(http.MethodGet, "/v1/retention-policies", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("list: status = %d, want 200 (body %s)", rec.Code, rec.Body)
	}
	var page struct {
		Data []complianceapi.RetentionPolicy `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	for _, p := range page.Data {
		if p.Id == id {
			return p
		}
	}
	t.Fatalf("the policy %s is not in the list", id)
	return complianceapi.RetentionPolicy{}
}

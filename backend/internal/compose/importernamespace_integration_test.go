// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The importer's door, driven over HTTP the way a request reaches it.
//
// The unit tests hold the two mappers and auth.DeclaredImporter separately.
// What NONE of them can show is the wiring: that the handler asks the question
// at all, that it asks about the principal on the request rather than anything
// in the body, and that the value reaches the column. A handler that never
// called DeclaredImporter would pass every unit test in this change.
//
// Four cases, each a different caller against the same body:
//
//   - a declared importer lands an activity and a lead inside the namespace,
//     and names who wrote the activity in the same create;
//   - that human's AGENT, carrying the identical grants, is refused 422 — the
//     HTTP-level proof that the type check is load-bearing;
//   - a human WITHOUT import_run:create is refused 422;
//   - the door does not open `email`, which is no writer's to claim.

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// importerPerms is AdminPerms plus the full import_run grant of a workspace
// importer. The harness admin holds no import_run grant. The refusal cases
// rely on that.
func importerPerms() principal.Permissions {
	perms := integration.AdminPerms
	objects := make(map[string]principal.ObjectGrant, len(perms.Objects)+1)
	maps.Copy(objects, perms.Objects)
	objects["import_run"] = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
	perms.Objects = objects
	return perms
}

// postActivity drives POST /activities as `as` and answers the status plus the
// decoded body.
func postActivity(as context.Context, t *testing.T, e *integration.Env, req activitiesapi.CreateActivityRequest) (int, commonapi.Activity) {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("encoding the activity: %v", err)
	}
	rec := httptest.NewRecorder()
	activities.NewHandlers(InstallationDB(e.Pool)).LogActivity(
		rec,
		httptest.NewRequest(http.MethodPost, "/v1/activities", bytes.NewReader(raw)).WithContext(as),
		activitiesapi.LogActivityParams{},
	)
	var out commonapi.Activity
	if rec.Code == http.StatusCreated || rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decoding the activity: %v", err)
		}
	}
	return rec.Code, out
}

// postLead is postActivity's twin on POST /leads.
func postLead(as context.Context, t *testing.T, e *integration.Env, req leadsapi.CreateLeadRequest) (int, commonapi.Lead) {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("encoding the lead: %v", err)
	}
	rec := httptest.NewRecorder()
	contacts.NewHandlers(InstallationDB(e.Pool)).CreateLead(
		rec,
		httptest.NewRequest(http.MethodPost, "/v1/leads", bytes.NewReader(raw)).WithContext(as),
		leadsapi.CreateLeadParams{},
	)
	var out commonapi.Lead
	if rec.Code == http.StatusCreated || rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decoding the lead: %v", err)
		}
	}
	return rec.Code, out
}

func namespacedActivity() activitiesapi.CreateActivityRequest {
	system := "mirror:hubspot"
	return activitiesapi.CreateActivityRequest{
		Source: "manual",
		Kind:   "email", Subject: new("Betreff"), SourceSystem: &system,
		SourceId: new("emails:900"),
	}
}

func namespacedLead() leadsapi.CreateLeadRequest {
	system := "mirror:hubspot"
	return leadsapi.CreateLeadRequest{
		FullName: new("Imported Lead"), SourceSystem: &system,
		SourceId: new("leads:501"), Source: new("import"),
	}
}

func TestADeclaredImporterLandsRowsInsideItsNamespace(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	importer := e.As(e.AdminUser, nil, importerPerms())

	status, activity := postActivity(importer, t, e, namespacedActivity())
	if status != http.StatusCreated {
		t.Fatalf("the activity answered %d, want 201 — the importer may stamp its own namespace", status)
	}
	if got := e.WsScalar(t, `SELECT source_system FROM activity WHERE id = $1`, ids.UUID(activity.Id)); got != "mirror:hubspot" {
		t.Errorf("activity.source_system = %q, want mirror:hubspot — half the replay key", got)
	}

	status, lead := postLead(importer, t, e, namespacedLead())
	if status != http.StatusCreated {
		t.Fatalf("the lead answered %d, want 201", status)
	}
	if got := e.WsScalar(t, `SELECT source_system FROM lead WHERE id = $1`, ids.UUID(lead.Id)); got != "mirror:hubspot" {
		t.Errorf("lead.source_system = %q, want mirror:hubspot", got)
	}

	// What the namespace is FOR: the importer states who wrote the row in the
	// create that lands it, not in a later rewrite.
	authored := namespacedActivity()
	authored.SourceId = new("emails:901")
	authored.SourceAuthorName = new("Mutaz Suleiman")
	status, written := postActivity(importer, t, e, authored)
	if status != http.StatusCreated {
		t.Fatalf("the authored activity answered %d, want 201", status)
	}
	if got := e.WsScalar(t, `SELECT source_author_name FROM activity WHERE id = $1`, ids.UUID(written.Id)); got != "Mutaz Suleiman" {
		t.Errorf("activity.source_author_name = %q, want the name the importer sent", got)
	}
}

// The case the unit tests cannot reach, and the reason DeclaredImporter checks
// the principal TYPE before the grant: an agent carries its granting human's
// whole Permissions, so this caller holds import_run:create and must still be
// refused.
func TestAnAgentCarryingTheImportGrantIsStillRefused(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	agent := e.AgentFor(t, e.AdminUser, nil, importerPerms())

	if status, _ := postActivity(agent, t, e, namespacedActivity()); status != http.StatusUnprocessableEntity {
		t.Errorf("the activity answered %d, want 422 — an agent may not become the importer", status)
	}
	if status, _ := postLead(agent, t, e, namespacedLead()); status != http.StatusUnprocessableEntity {
		t.Errorf("the lead answered %d, want 422 — an agent may not become the importer", status)
	}
}

// The grant is what opens the door, so a human without it is an ordinary
// client. Without this case the door could be admitting every human.
func TestAHumanWithoutTheImportGrantIsRefused(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ordinary := e.As(e.AdminUser, nil, integration.AdminPerms)

	if status, _ := postActivity(ordinary, t, e, namespacedActivity()); status != http.StatusUnprocessableEntity {
		t.Errorf("the activity answered %d, want 422 — import_run:create is what opens this door", status)
	}
	if status, _ := postLead(ordinary, t, e, namespacedLead()); status != http.StatusUnprocessableEntity {
		t.Errorf("the lead answered %d, want 422", status)
	}
}

// `email` is the one identity every mail transport shares, and it sits outside
// the admission deliberately: an import that could claim it would collide with
// captured mail on the identity capture dedupes by.
func TestTheImporterDoorDoesNotOpenTheMailIdentity(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	importer := e.As(e.AdminUser, nil, importerPerms())

	req := namespacedActivity()
	mail := connector.EmailSourceSystem
	req.SourceSystem = &mail

	if status, _ := postActivity(importer, t, e, req); status != http.StatusUnprocessableEntity {
		t.Errorf("the activity answered %d, want 422 — the mail identity is no writer's to claim", status)
	}
}

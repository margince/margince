// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

// The project create wire refused NOTHING until the four record wires gained
// source_system: contact, company, deal and lead have guarded the importer's
// namespace since it existed, and this one was the gap. A caller who could
// spell the prefix here would have the retrieval trust ladder read a row they
// typed as captured external history.

import (
	"errors"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestProjectCreateInputRefusesTheImporterNamespace(t *testing.T) {
	company := openapi_types.UUID(ids.NewV7())
	reserved := "mirror:legacy_crm"

	var onSystem *provenance.ReservedError
	if _, err := ProjectCreationInput(projectsapi.CreateProjectRequest{
		Name: "Planted", CompanyId: company, Source: "manual", SourceSystem: &reserved,
	}); !errors.As(err, &onSystem) {
		t.Fatalf("source_system: err = %v, want the namespace refused", err)
	} else if onSystem.Field != "source_system" {
		t.Errorf("refusal names %q, want source_system", onSystem.Field)
	}

	var onSource *provenance.ReservedError
	if _, err := ProjectCreationInput(projectsapi.CreateProjectRequest{
		Name: "Planted", CompanyId: company, Source: reserved,
	}); !errors.As(err, &onSource) {
		t.Fatalf("source: err = %v, want the namespace refused", err)
	} else if onSource.Field != "source" {
		t.Errorf("refusal names %q, want source", onSource.Field)
	}
}

// The positive control. A guard that refused every source_system would refuse
// every real import, and this test is the only thing that tells the two apart.
func TestProjectCreateInputCarriesAnOrdinarySourceSystem(t *testing.T) {
	ordinary := "legacy_crm"
	in, err := ProjectCreationInput(projectsapi.CreateProjectRequest{
		Name:         "Real",
		CompanyId:    openapi_types.UUID(ids.NewV7()),
		Source:       "manual",
		SourceSystem: &ordinary,
	})
	if err != nil {
		t.Fatalf("an ordinary source system must stay writable: %v", err)
	}
	if in.SourceSystem == nil || *in.SourceSystem != ordinary {
		t.Errorf("SourceSystem = %v, want it carried to the store", in.SourceSystem)
	}
}

// The importer door: a declared importer (the handler decides) may stamp the
// mirror: namespace; an engine identity stays refused, and the client door is
// unchanged.
func TestProjectImporterDoorAdmitsItsNamespaceAndNothingElse(t *testing.T) {
	body := func(system string) projectsapi.CreateProjectRequest {
		return projectsapi.CreateProjectRequest{
			Name: "Imported", CompanyId: openapi_types.UUID(ids.NewV7()), Source: "manual", SourceSystem: &system,
		}
	}
	in, err := projectCreateInputFromImporter(body("mirror:hubspot"))
	if err != nil || in.SourceSystem == nil || *in.SourceSystem != "mirror:hubspot" {
		t.Errorf("importer door = %v / %v, want the namespace carried", in.SourceSystem, err)
	}
	if _, err := projectCreateInputFromImporter(body(provenance.NoActivityReminderSource)); err == nil {
		t.Error("the importer door admitted an engine identity")
	}
	if _, err := ProjectCreationInput(body("mirror:hubspot")); err == nil {
		t.Error("the client door admitted the importer namespace")
	}
}

// A source off the fixed list is refused, and each channel on it passes.
func TestProjectCreateInputRefusesASourceOffTheList(t *testing.T) {
	company := openapi_types.UUID(ids.NewV7())
	for _, source := range []string{"seed", "acme-helpdesk:ticket-4471", "Manual"} {
		var refused *provenance.RecordSourceError
		if _, err := ProjectCreationInput(projectsapi.CreateProjectRequest{
			Name: "Typed", CompanyId: company, Source: source,
		}); !errors.As(err, &refused) {
			t.Errorf("source %q: err = %v, want a RecordSourceError", source, err)
		}
	}
	for _, source := range provenance.RecordSources() {
		in, err := ProjectCreationInput(projectsapi.CreateProjectRequest{Name: "Typed", CompanyId: company, Source: source})
		if err != nil || in.Source != source {
			t.Errorf("source %q: got %q, %v, want it kept", source, in.Source, err)
		}
	}
	if err := projectCheckError("project_source_check", ""); !errors.As(err, new(*provenance.RecordSourceError)) {
		t.Errorf("project_source_check answers %v, want a RecordSourceError", err)
	}
}

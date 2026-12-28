// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

func readRecordWith(t *testing.T, page []datasource.Record, read RegistryOption, recordType string, id ids.UUID) (readRecordAnswer, error) {
	t.Helper()
	r := NewRegistry(nil, nil, read)
	RegisterCoreTools(r, &pageProbeProvider{page: page}, nil, nil, nil, nil, nil)
	raw, err := r.tools["read_record"].Handle(humanCtx(ids.NewV7()),
		json.RawMessage(`{"record_type":"`+recordType+`","id":"`+id.String()+`"}`))
	if err != nil {
		return readRecordAnswer{}, err
	}
	var out readRecordAnswer
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out, nil
}

type readRecordAnswer struct {
	ProfileFields []recordProfileField `json:"profile_fields"`
	Facts         []recordFact         `json:"facts"`
	Health        *Project360Health    `json:"health"`
}

func TestReadRecordAnswersTheProfileFieldsAndFactsACompanyPageShows(t *testing.T) {
	company := ids.NewV7()
	confirmedAt := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	page := []datasource.Record{{
		Ref:    datasource.EntityRef{Type: datasource.EntityCompany, ID: company},
		Fields: json.RawMessage(`{"display_name":"Acme"}`),
	}}
	sidecars := func(_ context.Context, recordType datasource.EntityType, id ids.UUID) (RecordSidecars, error) {
		if recordType != datasource.EntityCompany || id != company {
			t.Fatalf("read the sidecars of %s %s, want the company read", recordType, id)
		}
		return RecordSidecars{
			CompanyProfileFields: []companiesapi.CompanyProfileField{
				{Field: companiesapi.CompanyProfileFieldFieldRegisterVat, Value: "DE123456789", Source: companiesapi.CompanyProfileFieldSourceHuman},
				{Field: companiesapi.CompanyProfileFieldFieldLegalForm, Value: "GmbH", Source: companiesapi.CompanyProfileFieldSourceSiteRead},
			},
			CompanyFacts: []companiesapi.CompanyFact{{
				Category: companiesapi.CompanyFactCategoryCompany, Field: companiesapi.CompanyFactFieldPhone,
				Value: "+49 30 1234", ValueKey: "+49301234", Source: companiesapi.CompanyFactSourceSiteRead, VerifiedAt: &confirmedAt,
			}},
		}, nil
	}
	got, err := readRecordWith(t, page, WithRecordSidecars(sidecars), "company", company)
	if err != nil {
		t.Fatal(err)
	}
	wantFields := []recordProfileField{
		{Field: "register_vat", Value: "DE123456789", Source: "human", Confirmed: true},
		{Field: "legal_form", Value: "GmbH", Source: "site_read", Confirmed: false},
	}
	if len(got.ProfileFields) != len(wantFields) || got.ProfileFields[0] != wantFields[0] || got.ProfileFields[1] != wantFields[1] {
		t.Errorf("profile_fields = %+v, want %+v", got.ProfileFields, wantFields)
	}
	wantFact := recordFact{FactKey: "phone:+49301234", Category: "company", Field: "phone", Value: "+49 30 1234", Source: "site_read", Confirmed: true}
	if len(got.Facts) != 1 || got.Facts[0] != wantFact {
		t.Errorf("facts = %+v, want [%+v]", got.Facts, wantFact)
	}
}

func TestReadRecordAddsOnlyTheContactProfileFieldsNoContactFieldCarries(t *testing.T) {
	contact := ids.NewV7()
	suppressed := contactsapi.ContactProfileFieldVerdictSuppressed
	page := []datasource.Record{{
		Ref:    datasource.EntityRef{Type: datasource.EntityContact, ID: contact},
		Fields: json.RawMessage(`{"full_name":"Ada Lovelace","title":"CTO"}`),
	}}
	sidecars := func(context.Context, datasource.EntityType, ids.UUID) (RecordSidecars, error) {
		return RecordSidecars{ContactProfileFields: []contactsapi.ContactProfileField{
			{Field: contactsapi.ContactProfileFieldFieldTitle, Value: "Chief Technology Officer", Source: "capture_enrich", CapturedBy: "agent:enrich"},
			{Field: contactsapi.ContactProfileFieldFieldRole, Value: "Decision maker", Source: "capture_enrich", CapturedBy: "human:019ff000-0000-7000-8000-000000000001"},
			{Field: contactsapi.ContactProfileFieldFieldWebsite, Value: "ada.example", Source: "site_read", CapturedBy: "agent:enrich", Verdict: &suppressed},
		}}, nil
	}
	got, err := readRecordWith(t, page, WithRecordSidecars(sidecars), "contact", contact)
	if err != nil {
		t.Fatal(err)
	}
	want := recordProfileField{Field: "role", Value: "Decision maker", Source: "capture_enrich", Confirmed: true}
	if len(got.ProfileFields) != 1 || got.ProfileFields[0] != want {
		t.Errorf("profile_fields = %+v, want only [%+v]: title is a contact field and website was suppressed", got.ProfileFields, want)
	}
}

func TestReadRecordAnswersTheSidecarReadsRefusal(t *testing.T) {
	company := ids.NewV7()
	page := []datasource.Record{{
		Ref: datasource.EntityRef{Type: datasource.EntityCompany, ID: company}, Fields: json.RawMessage(`{}`),
	}}
	refuse := func(context.Context, datasource.EntityType, ids.UUID) (RecordSidecars, error) {
		return RecordSidecars{}, apperrors.ErrNotFound
	}
	if _, err := readRecordWith(t, page, WithRecordSidecars(refuse), "company", company); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("read_record answered %v, want the sidecar read's not-found", err)
	}
}

func TestReadRecordAnswersAProjectsCurrentHealthAsTheProjectPageDoes(t *testing.T) {
	project := ids.NewV7()
	assessedAt := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	note := "The crane supplier slipped six weeks."
	source := "human"
	reading := &projectsapi.ProjectHealthAssessment{
		Id: openapi_types.UUID(ids.NewV7()), State: projectsapi.ProjectHealthStateAtRisk, Note: &note, Source: &source, AssessedAt: assessedAt,
	}
	page := []datasource.Record{{
		Ref: datasource.EntityRef{Type: datasource.EntityProject, ID: project}, Fields: json.RawMessage(`{"name":"Hafenkran Retrofit"}`),
	}}
	health := func(_ context.Context, id ids.ProjectID) (*projectsapi.ProjectHealthAssessment, error) {
		if id.UUID != project {
			t.Fatalf("read the health of project %s, want %s", id, project)
		}
		return reading, nil
	}
	got, err := readRecordWith(t, page, WithProjectHealth(health), "project", project)
	if err != nil {
		t.Fatal(err)
	}
	want := project360Health(reading)
	if got.Health == nil || got.Health.State != "at_risk" || got.Health.Note != note || !got.Health.Judged ||
		*got.Health.AssessmentID != *want.AssessmentID || !got.Health.AssessedAt.Equal(assessedAt) {
		t.Errorf("health = %+v, want %+v", got.Health, want)
	}
}

func TestReadRecordSaysNobodyJudgedAProjectWithNoHealthReading(t *testing.T) {
	project := ids.NewV7()
	page := []datasource.Record{{
		Ref: datasource.EntityRef{Type: datasource.EntityProject, ID: project}, Fields: json.RawMessage(`{}`),
	}}
	unjudged := func(context.Context, ids.ProjectID) (*projectsapi.ProjectHealthAssessment, error) {
		return nil, nil //nolint:nilnil // CurrentHealth's answer for a project nobody judged
	}
	got, err := readRecordWith(t, page, WithProjectHealth(unjudged), "project", project)
	if err != nil {
		t.Fatal(err)
	}
	if got.Health == nil || got.Health.Judged || got.Health.State != "" {
		t.Errorf("health = %+v, want judged false: a project nobody judged is not one found on track", got.Health)
	}
}

func TestReadRecordReadsNoHealthForARecordThatIsNoProject(t *testing.T) {
	company := ids.NewV7()
	page := []datasource.Record{{
		Ref: datasource.EntityRef{Type: datasource.EntityCompany, ID: company}, Fields: json.RawMessage(`{}`),
	}}
	health := func(context.Context, ids.ProjectID) (*projectsapi.ProjectHealthAssessment, error) {
		t.Fatal("read a project's health for a company")
		return nil, apperrors.ErrNotFound
	}
	got, err := readRecordWith(t, page, WithProjectHealth(health), "company", company)
	if err != nil {
		t.Fatal(err)
	}
	if got.Health != nil {
		t.Errorf("health = %+v on a company, want none", got.Health)
	}
}

func TestReadRecordAnswersTheHealthReadsRefusal(t *testing.T) {
	project := ids.NewV7()
	page := []datasource.Record{{
		Ref: datasource.EntityRef{Type: datasource.EntityProject, ID: project}, Fields: json.RawMessage(`{}`),
	}}
	refuse := func(context.Context, ids.ProjectID) (*projectsapi.ProjectHealthAssessment, error) {
		return nil, apperrors.ErrPermissionDenied
	}
	if _, err := readRecordWith(t, page, WithProjectHealth(refuse), "project", project); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("read_record answered %v, want the health read's refusal", err)
	}
}

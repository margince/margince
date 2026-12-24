// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// read_record answers what a company, contact or project page shows beside the
// record's own row. It reads through the page's own readers, so it shows what the reader may see.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// sidecarRead is the part of a read_record answer these tests judge.
type sidecarRead struct {
	ProfileFields []struct {
		Field, Value, Source string
		Confirmed            bool
	} `json:"profile_fields"`
	Facts []struct {
		Field string `json:"field"`
		Value string `json:"value"`
	} `json:"facts"`
	Health *agents.Project360Health `json:"health"`
}

func readRecordAs(ctx context.Context, t *testing.T, registry *agents.Registry, recordType string, id ids.UUID) (sidecarRead, error) {
	t.Helper()
	out, err := registry.Invoke(ctx, "read_record", json.RawMessage(`{"record_type":"`+recordType+`","id":"`+id.String()+`"}`))
	if err != nil {
		return sidecarRead{}, err
	}
	var read struct {
		Data sidecarRead `json:"data"`
	}
	if err := json.Unmarshal(out, &read); err != nil {
		t.Fatal(err)
	}
	return read.Data, nil
}

func TestReadRecordAnswersTheVATIDAndTheFactsOfACompanyPage(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	company := e.SeedCompany(t, "Imprint Check GmbH", &e.Rep3)
	companyID := ids.From[ids.CompanyKind](company)
	vat := "DE123456789"
	if _, err := e.Contacts.UpdateCompanyProfileField(e.Admin(), companyID, "register_vat",
		contacts.ProfileFieldWriteInput{Value: &vat}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Contacts.CreateCompanyFact(e.Admin(), companyID,
		contacts.FactCreateInput{Category: "company", Field: "founded_year", Value: "1998"}); err != nil {
		t.Fatal(err)
	}
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, ContractRepPerms)

	read, err := readRecordAs(reader, t, registry, "company", company)
	if err != nil {
		t.Fatal(err)
	}
	vatFound := false
	for _, pf := range read.ProfileFields {
		vatFound = vatFound || (pf.Field == "register_vat" && pf.Value == vat && pf.Source == "human" && pf.Confirmed)
	}
	if !vatFound {
		t.Errorf("read_record answered profile_fields %+v, want register_vat %s stated by a human", read.ProfileFields, vat)
	}
	if len(read.Facts) != 1 || read.Facts[0].Field != "founded_year" || read.Facts[0].Value != "1998" {
		t.Errorf("read_record answered facts %+v, want the founding year 1998", read.Facts)
	}

	e.WsExec(t, `UPDATE company SET visibility = 'owner' WHERE id = $1`, company)
	if _, err := readRecordAs(reader, t, registry, "company", company); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a rep who cannot see the company got %v from read_record, want not found", err)
	}
}

func TestReadRecordAnswersAContactsProfileFieldsAsItsPageShowsThem(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	contact := e.SeedContact(t, "Ada Lovelace", &e.Rep1)
	owner := e.As(e.Rep1, []ids.UUID{e.Team1}, RepPerms)
	if _, err := e.Contacts.SaveResearchClaims(owner, ids.From[ids.ContactKind](contact), []contacts.ResearchClaimInput{
		{Field: "role", Value: "Decision maker", Quote: "Ada decides on tooling", SourceURL: "https://example.test/team"},
		{Field: "website", Value: "https://ada.example.test", Quote: "ada.example.test", SourceURL: "https://example.test/team"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ai.NewFeedbackStore(e.DB()).Record(owner, ai.RecordInput{
		SubjectType: "contact", SubjectID: contact, ClaimKind: ai.ClaimProfileField,
		ClaimPath: ai.ProfileFieldClaimPath("website"), Verdict: ai.VerdictSuppressed,
	}); err != nil {
		t.Fatal(err)
	}
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	colleague := e.As(e.Rep2, []ids.UUID{e.Team1}, RepPerms)

	read, err := readRecordAs(colleague, t, registry, "contact", contact)
	if err != nil {
		t.Fatal(err)
	}
	if len(read.ProfileFields) != 1 || read.ProfileFields[0].Field != "role" || read.ProfileFields[0].Value != "Decision maker" {
		t.Errorf("read_record answered profile_fields %+v, want the role alone: the website claim was suppressed", read.ProfileFields)
	}

	e.WsExec(t, `UPDATE contact SET visibility = 'owner' WHERE id = $1`, contact)
	if _, err := readRecordAs(colleague, t, registry, "contact", contact); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague who cannot see the contact got %v from read_record, want not found", err)
	}
}

func TestReadRecordAnswersAProjectsHealthAsReadProjectDoes(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	company := e.SeedCompany(t, "Hafen Logistik GmbH", &e.Rep1)
	crane := seedProject(e.Admin(), t, e, "Hafenkran Retrofit", company, &e.Rep1)
	quiet := seedProject(e.Admin(), t, e, "Lager Umbau", company, &e.Rep1)
	note := "The crane supplier slipped six weeks."
	if _, err := e.Projects.RecordHealth(e.Admin(), projects.RecordHealthInput{
		ProjectID: crane.ID, State: projectsapi.ProjectHealthStateAtRisk, Note: &note,
	}); err != nil {
		t.Fatal(err)
	}
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	reader := e.As(e.Rep2, []ids.UUID{e.Team1}, project360RepPerms)

	read, err := readRecordAs(reader, t, registry, "project", crane.ID.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if read.Health == nil || !read.Health.Judged || read.Health.State != "at_risk" || read.Health.Note != note {
		t.Fatalf("read_record answered health %+v, want at_risk with the supplier's delay as its note", read.Health)
	}
	page, err := registry.Invoke(reader, "read_project", json.RawMessage(`{"view":"overview","project_id":"`+crane.ID.String()+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		Data struct {
			Health *agents.Project360Health `json:"health"`
		} `json:"data"`
	}
	if err := json.Unmarshal(page, &project); err != nil {
		t.Fatal(err)
	}
	if project.Data.Health == nil || *project.Data.Health.AssessmentID != *read.Health.AssessmentID {
		t.Errorf("read_project answered health %+v, read_record %+v: two reads of one project disagree", project.Data.Health, read.Health)
	}

	unjudged, err := readRecordAs(reader, t, registry, "project", quiet.ID.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if unjudged.Health == nil || unjudged.Health.Judged {
		t.Errorf("read_record answered health %+v for a project nobody judged, want judged false", unjudged.Health)
	}
}

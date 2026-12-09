// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The meeting brief over HTTP.
//
// Every other test of this surface calls the service directly, which proves the
// assembly and proves nothing about the route: the generated stub answers 501,
// and a handler set that stopped being embedded would still compile. A 200
// carrying the contract envelope is what says a client is actually served.
//
// It also pins the plan's own shape on the wire, which the service tests cannot
// see — they read Go structs, and a field that never marshalled would look
// present to every one of them.

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
)

func TestTheMeetingBriefServesItsPlanOverHTTP(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	apptest.BootstrapWorkspaceSession(t, e, "Brief E2E", "brief@fable.test", "Admin")

	var contact struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/contacts",
		AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "Ana Roth"}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create contact → %d", status)
	}
	// Logged through the product's own writer rather than inserted: a fixture
	// the real writer never produces proves nothing about what the real writer
	// hands the brief.
	var meeting struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/activities", AnyMap{
		"kind": "meeting", "subject": "Retrofit review",
		"links": []AnyMap{{"entity_type": "contact", "entity_id": contact.ID}},
	}, nil, &meeting); status != http.StatusCreated {
		t.Fatalf("log meeting → %d", status)
	}

	// Pointers throughout, so an absent key, a null and an empty array are
	// three distinguishable answers. The contract requires each of these, and a
	// renderer that read a missing array as "none" would say the record holds
	// nothing when the field simply never marshalled.
	var body struct {
		ActivityID  *string            `json:"activity_id"`
		GeneratedBy *string            `json:"generated_by"`
		StartsAt    *string            `json:"starts_at"`
		Sections    *[]json.RawMessage `json:"sections"`
		Plan        *struct {
			GeneratedBy *string `json:"generated_by"`
			Readiness   *string `json:"readiness"`
			MeetingType *struct {
				Value      *string `json:"value"`
				Confidence *string `json:"confidence"`
			} `json:"meeting_type"`
			CompanyArc *[]json.RawMessage `json:"company_arc"`
			Questions  *[]json.RawMessage `json:"questions"`
		} `json:"plan"`
	}
	status := e.Call(t, "GET", "/v1/activities/"+meeting.ID+"/meeting-brief", nil, nil, &body)
	if status != http.StatusOK {
		t.Fatalf("GET meeting-brief → %d, want 200 "+
			"(501 means the generated stub answered and the handler set is no longer embedded)", status)
	}
	if body.Plan == nil {
		t.Fatal("the brief arrived with no plan")
	}
	if body.Plan.Readiness == nil || *body.Plan.Readiness == "" {
		t.Error("the plan does not say how ready it is, so a client cannot decide whether to lead with it")
	}
	if body.Plan.MeetingType == nil || body.Plan.MeetingType.Value == nil {
		t.Fatal("the plan does not say what kind of meeting this is")
	}
	if body.Plan.Questions == nil {
		t.Error("`questions` is absent rather than an empty array; a client cannot tell 'nothing to ask' from 'not answered'")
	}
	if body.Plan.CompanyArc == nil {
		t.Error("`company_arc` is absent rather than an empty array")
	}
	if body.StartsAt == nil || *body.StartsAt == "" {
		t.Error("the brief does not carry the meeting's start")
	}
	// A record with nothing in it still gets a plan, and the plan says so
	// rather than inventing preparation.
	if body.Plan.GeneratedBy == nil || *body.Plan.GeneratedBy == "" {
		t.Error("the plan does not name its writer")
	}
}

// A meeting booked with a lead is briefed from the lead. The room names them,
// cites their record and says when we last spoke. The header names their
// company.
func TestTheMeetingBriefNamesALeadInTheRoom(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	apptest.BootstrapWorkspaceSession(t, e, "Lead brief", "leadbrief@fable.test", "Admin")

	lead := createdRecord(t, e, "/v1/leads", AnyMap{
		"source": "manual", "full_name": "Lena Lead", "email": "lena@lumen.test",
		"title": "Head of Operations", "company_name": "Lumen Labs",
	})
	leadLink := []AnyMap{{"entity_type": "lead", "entity_id": lead}}
	now := clocktest.Now(t)
	createdRecord(t, e, "/v1/activities", AnyMap{
		"kind": "call", "subject": "Intro call", "links": leadLink,
		"occurred_at": now.Add(-72 * time.Hour).Format(time.RFC3339),
	})
	meeting := createdRecord(t, e, "/v1/activities", AnyMap{
		"kind": "meeting", "subject": "First meeting", "links": leadLink,
		"occurred_at": now.Add(48 * time.Hour).Format(time.RFC3339),
	})

	var body struct {
		Sections []struct {
			Kind      string `json:"kind"`
			Sentences []struct {
				Text     string `json:"text"`
				Evidence []struct {
					EntityType string `json:"entity_type"`
					EntityID   string `json:"entity_id"`
				} `json:"evidence"`
			} `json:"sentences"`
		} `json:"sections"`
	}
	if status := e.Call(t, "GET", "/v1/activities/"+meeting+"/meeting-brief?without_model=true", nil, nil, &body); status != http.StatusOK {
		t.Fatalf("GET meeting-brief → %d, want 200", status)
	}
	texts := map[string][]string{}
	var named string
	for _, section := range body.Sections {
		for _, sentence := range section.Sentences {
			texts[section.Kind] = append(texts[section.Kind], sentence.Text)
			for _, cited := range sentence.Evidence {
				if section.Kind == "attendees" && cited.EntityType == "lead" && cited.EntityID == lead {
					named = sentence.Text
				}
			}
		}
	}
	if !strings.Contains(named, "Lena Lead") || !strings.Contains(named, "Head of Operations") {
		t.Fatalf("no attendee line cites the lead by name and title; sections: %v", texts)
	}
	if !strings.Contains(named, "3 days") {
		t.Errorf("the lead's line %q does not count the call three days ago as the last touch", named)
	}
	if !strings.Contains(strings.Join(texts["header"], " "), "Lumen Labs") {
		t.Errorf("the header %v does not name the lead's company", texts["header"])
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

// A form that tells its owner raises one notice per post for whoever owns the
// record the post landed on, through the real edge, lead writer and plan.

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

type webLeadNotice struct {
	recipient, targetType, targetID string
}

func webLeadNotices(t *testing.T, e *apptest.AppEnv) []webLeadNotice {
	t.Helper()
	rows, err := e.Owner.Query(context.Background(),
		`SELECT recipient_user_id::text, target_type, target_id::text FROM notice WHERE kind = 'web_form_lead' ORDER BY created_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []webLeadNotice
	for rows.Next() {
		var n webLeadNotice
		if err := rows.Scan(&n.recipient, &n.targetType, &n.targetID); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func leadIDOf(t *testing.T, e *apptest.AppEnv, email string) string {
	t.Helper()
	var id string
	if err := e.Owner.QueryRow(context.Background(), `SELECT id::text FROM lead WHERE email = $1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func landPost(t *testing.T, e *apptest.AppEnv, form createdForm, email string) {
	t.Helper()
	if answer := browserPost(t, e, form.FormKey, url.Values{"email": {email}, "message": {"Please call"}}, siteOrigin); answer.Status != http.StatusAccepted {
		t.Fatalf("browser post → %d %s", answer.Status, answer.Body)
	}
}

func TestAFormThatTellsItsOwnerRaisesTheirNoticeForEachPost(t *testing.T) {
	e := setupFormsApp(t)
	owner := adminID(t, e)
	form := createForm(t, e, integration.AnyMap{
		"name": "Contact", "sender": "browser", "allowed_origins": []string{siteOrigin}, "owner_id": owner, "notify_owner": true,
	})
	landPost(t, e, form, "told@visitor.example")
	landPost(t, e, form, "told@visitor.example")

	lead := leadIDOf(t, e, "told@visitor.example")
	want := webLeadNotice{recipient: owner, targetType: "lead", targetID: lead}
	got := webLeadNotices(t, e)
	if len(got) != 2 || got[0] != want || got[1] != want {
		t.Fatalf("notices = %+v, want two for the owner on lead %s: the second post lands on the lead the first wrote", got, lead)
	}
}

func TestAFormThatDoesNotTellItsOwnerRaisesNoNotice(t *testing.T) {
	e := setupFormsApp(t)
	form := createForm(t, e, integration.AnyMap{
		"name": "Newsletter", "sender": "browser", "allowed_origins": []string{siteOrigin}, "owner_id": adminID(t, e),
	})
	landPost(t, e, form, "quiet@visitor.example")
	if got := webLeadNotices(t, e); len(got) != 0 {
		t.Fatalf("notices = %+v, want none from a form that does not tell its owner", got)
	}
}

func TestAPostWhoseOwnerLeftTellsNobody(t *testing.T) {
	e := setupFormsApp(t)
	owner := adminID(t, e)
	form := createForm(t, e, integration.AnyMap{
		"name": "Contact", "sender": "browser", "allowed_origins": []string{siteOrigin}, "owner_id": owner, "notify_owner": true,
	})
	if _, err := e.Owner.Exec(context.Background(), `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, owner); err != nil {
		t.Fatal(err)
	}
	landPost(t, e, form, "unowned@visitor.example")
	if got := webLeadNotices(t, e); len(got) != 0 {
		t.Fatalf("notices = %+v, want none for a lead the unassigned queue took", got)
	}
}

// handleExisting runs the form's plan over its one landed post, as an admin
// handling the inquiries already in.
func handleExisting(t *testing.T, e *apptest.AppEnv, form createdForm, mode, email string) {
	t.Helper()
	note := inquiryEvent(t, e, email, "activity.captured")
	var source crmcontracts.Activity
	if status := e.Call(t, "GET", "/v1/activities/"+note.Entity.ID.String(), nil, nil, &source); status != http.StatusOK || source.Version == nil {
		t.Fatalf("accepted source: %d %+v", status, source)
	}
	settings := inquirySettingsBody(t, e, form)
	settings["enabled"] = false
	config, ok := settings["policy"].(integration.AnyMap)
	if !ok {
		t.Fatal("policy fixture is missing")
	}
	coordinator, ok := config["coordinator_id"].(string)
	if !ok {
		t.Fatal("coordinator fixture is missing")
	}
	if mode == "one_colleague" {
		config["mode"], config["routing"] = mode, integration.AnyMap{"owners": []string{coordinator}}
	}
	var saved crmcontracts.WebsiteInquiryHandling
	if status := e.Call(t, "PUT", "/v1/web-forms/"+form.ID+"/handling", settings, map[string]string{"If-Match": strconv.FormatInt(form.Version, 10)}, &saved); status != http.StatusOK {
		t.Fatalf("save handling: %d", status)
	}
	body := integration.AnyMap{"automation_id": saved.Automation.Id, "automation_version": saved.Automation.Version,
		"selected": []integration.AnyMap{{"id": source.Id, "version": source.Version}}}
	var result crmcontracts.WebsiteInquiryHandlingResults
	if status := e.Call(t, "POST", "/v1/web-forms/"+form.ID+"/handling/existing", body, nil, &result); status != http.StatusOK {
		t.Fatalf("handle selection: %d", status)
	}
	if len(result.Items) != 1 || result.Items[0].Status != crmcontracts.WebsiteInquiryHandlingItemStatusTaskCreated {
		t.Fatalf("handling result: %+v", result.Items)
	}
}

func TestAHandlingPlanTellsTheColleagueItAssigns(t *testing.T) {
	e := setupFormsApp(t)
	form := createForm(t, e, integration.AnyMap{
		"name": "Inquiries", "sender": "browser", "allowed_origins": []string{siteOrigin}, "notify_owner": true,
	})
	landPost(t, e, form, "routed@visitor.example")
	if got := webLeadNotices(t, e); len(got) != 0 {
		t.Fatalf("notices = %+v before the plan chose anybody, want none", got)
	}
	handleExisting(t, e, form, "one_colleague", "routed@visitor.example")

	want := webLeadNotice{recipient: adminID(t, e), targetType: "lead", targetID: leadIDOf(t, e, "routed@visitor.example")}
	if got := webLeadNotices(t, e); len(got) != 1 || got[0] != want {
		t.Fatalf("notices = %+v, want one for the colleague the plan assigned: %+v", got, want)
	}
}

func TestAHandlingPlanThatLeavesTheLeadToItsCoordinatorRaisesNoNotice(t *testing.T) {
	e := setupFormsApp(t)
	form := createForm(t, e, integration.AnyMap{
		"name": "Inquiries", "sender": "browser", "allowed_origins": []string{siteOrigin}, "notify_owner": true,
	})
	landPost(t, e, form, "reviewed@visitor.example")
	handleExisting(t, e, form, "coordinator", "reviewed@visitor.example")
	if got := webLeadNotices(t, e); len(got) != 0 {
		t.Fatalf("notices = %+v, want none: the coordinator's task is their notice", got)
	}
}

func TestAPostFromAKnownContactTellsTheContactsOwner(t *testing.T) {
	e := setupFormsApp(t)
	owner := adminID(t, e)
	var contact struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/contacts", integration.AnyMap{
		"full_name": "Known Contact", "owner_id": owner, "source": "manual",
		"emails": []integration.AnyMap{{"email": "known@visitor.example", "email_type": "work", "is_primary": true}},
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create contact: %d", status)
	}
	form := createForm(t, e, integration.AnyMap{
		"name": "Contact", "sender": "browser", "allowed_origins": []string{siteOrigin}, "notify_owner": true,
	})
	landPost(t, e, form, "known@visitor.example")

	want := webLeadNotice{recipient: owner, targetType: "contact", targetID: contact.ID}
	if got := webLeadNotices(t, e); len(got) != 1 || got[0] != want {
		t.Fatalf("notices = %+v, want one for the contact's owner: %+v", got, want)
	}
}

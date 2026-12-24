// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Who may record a call outcome on a lead row, and what a meeting that opens a
// deal carries over from the lead.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// fileLeadTask files an open task on the lead, assigned to the user when one is named.
func (a *outcomeApp) fileLeadTask(lead, assignee string) {
	a.t.Helper()
	body := AnyMap{
		"subject": "Call the lead", "source": "manual", "due_at": clocktest.Now(a.t).Add(-30 * time.Minute).Format(time.RFC3339), "due_has_time": true,
		"links": []AnyMap{{"entity_type": "lead", "entity_id": lead}},
	}
	if assignee != "" {
		body["assignee_id"] = assignee
	}
	createdRecord(a.t, a.e, "/v1/tasks", body)
}

func (a *outcomeApp) noAnswerOnLead(lead string) AnyMap {
	return AnyMap{"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "no_answer"}
}

func TestWhoMayRecordACallOutcomeOnALeadRow(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	a.fileLeadTask(lead, "")
	colleague, _ := a.colleague()

	if status := a.outcomeAs(colleague, a.noAnswerOnLead(lead)); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Errorf("an unrelated member answered %d, want 403 or 404", status)
	}
	if status, _ := a.outcome(a.noAnswerOnLead(lead)); status != http.StatusOK {
		t.Errorf("the lead's owner answered %d, want 200", status)
	}
}

func TestACurrentTaskAssigneeMayRecordOnALeadTheyDoNotOwn(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	colleague, colleagueID := a.colleague()
	a.fileLeadTask(lead, colleagueID)
	if status := a.outcomeAs(colleague, a.noAnswerOnLead(lead)); status != http.StatusOK {
		t.Errorf("the assignee of the lead's current task answered %d, want 200", status)
	}
}

func TestAnUnassignedPoolLeadIsRefusedBeforeTheClaimAndAllowedAfter(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	a.fileLeadTask(lead, "")
	if _, err := a.e.Owner.Exec(context.Background(), `UPDATE lead SET owner_id = NULL WHERE id = $1`, lead); err != nil {
		t.Fatalf("releasing the lead to the pool: %v", err)
	}
	colleague, _ := a.colleague()
	if status := a.outcomeAs(colleague, a.noAnswerOnLead(lead)); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Fatalf("an outcome on an unowned lead answered %d, want 403 or 404", status)
	}
	if status := colleague.Call(t, "POST", "/v1/records/lead/"+lead+"/claim", nil, nil, nil); status != http.StatusOK {
		t.Fatalf("claiming the lead answered %d, want 200", status)
	}
	if status := a.outcomeAs(colleague, a.noAnswerOnLead(lead)); status != http.StatusOK {
		t.Errorf("the claimer's outcome answered %d, want 200", status)
	}
}

func TestABearerAgentCannotRecordACallOutcomeOnALead(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	a.fileLeadTask(lead, "")
	bearer := apptest.PassportBearer(t, a.e, "caller", "read", "write")
	bearer["Idempotency-Key"] = "agent-press"
	status := a.e.Call(t, "POST", "/v1/home/call-outcomes", a.noAnswerOnLead(lead), bearer, nil)
	if status != http.StatusForbidden && status != http.StatusUnauthorized {
		t.Errorf("a bearer agent answered %d, want 401 or 403", status)
	}
	if calls := a.leadCalls(lead); calls != 0 {
		t.Errorf("%d calls were logged for a refused agent", calls)
	}
}

func (a *outcomeApp) leadCalls(lead string) int {
	a.t.Helper()
	var page struct {
		Data []commonapi.Activity `json:"data"`
	}
	path := "/v1/activities?kind=call&entity_type=lead&entity_id=" + lead
	if status := a.e.Call(a.t, "GET", path, nil, nil, &page); status != http.StatusOK {
		a.t.Fatalf("GET %s = %d, want 200", path, status)
	}
	return len(page.Data)
}

func TestTheDealOpenedFromALeadKeepsTheOwnerCompanyConsentAndMeetingTask(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	var me identityapi.MeResponse
	if status := a.e.Call(t, "GET", "/v1/me", nil, nil, &me); status != http.StatusOK {
		t.Fatalf("GET /v1/me = %d, want 200", status)
	}
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual", "company_name": "Kessler Optics"})
	purpose := a.seedLeadConsent(lead)

	out := a.mustOutcome(a.leadMeeting(lead, AnyMap{"open_deal": true}))
	if out.Opened == nil {
		t.Fatal("no contact and deal were opened")
	}
	var deal commonapi.Deal
	a.e.Call(t, "GET", "/v1/deals/"+out.Opened.DealId.String(), nil, nil, &deal)
	var contact commonapi.Contact
	a.e.Call(t, "GET", "/v1/contacts/"+out.Opened.ContactId.String(), nil, nil, &contact)
	if deal.OwnerId == nil || deal.OwnerId.String() != me.User.Id.String() {
		t.Errorf("the deal's owner is %v, want the seller %s", deal.OwnerId, me.User.Id)
	}
	if contact.OwnerId == nil || contact.OwnerId.String() != me.User.Id.String() {
		t.Errorf("the contact's owner is %v, want the seller %s", contact.OwnerId, me.User.Id)
	}
	if deal.CompanyId == nil {
		t.Error("the deal has no company, want the lead's company")
	}
	var carried int
	row := a.e.Owner.QueryRow(context.Background(),
		`SELECT count(*) FROM contact_consent WHERE contact_id = $1 AND purpose_id = $2 AND state = 'granted'`,
		out.Opened.ContactId, purpose)
	if err := row.Scan(&carried); err != nil || carried != 1 {
		t.Errorf("the contact carries %d granted consent rows (err %v), want 1", carried, err)
	}
	var tasks struct {
		Data []commonapi.Activity `json:"data"`
	}
	path := "/v1/activities?kind=task&entity_type=deal&entity_id=" + out.Opened.DealId.String()
	if status := a.e.Call(t, "GET", path, nil, nil, &tasks); status != http.StatusOK || len(tasks.Data) != 1 {
		t.Errorf("GET %s = %d with %d tasks, want 200 with the meeting task filed under the deal", path, status, len(tasks.Data))
	}
}

// seedLeadConsent grants the lead one purpose and answers the purpose id.
func (a *outcomeApp) seedLeadConsent(lead string) string {
	a.t.Helper()
	ctx := context.Background()
	var purpose string
	if err := a.e.Owner.QueryRow(ctx,
		`INSERT INTO consent_purpose (id, key, label) VALUES (gen_random_uuid(), 'newsletter-outcome', 'Newsletter')
		 ON CONFLICT (key) DO UPDATE SET label = EXCLUDED.label RETURNING id::text`).Scan(&purpose); err != nil {
		a.t.Fatalf("seeding the consent purpose: %v", err)
	}
	if _, err := a.e.Owner.Exec(ctx,
		`INSERT INTO contact_consent (lead_id, purpose_id, state, captured_at, source) VALUES ($1, $2, 'granted', now(), 'form')`,
		lead, purpose); err != nil {
		a.t.Fatalf("seeding the lead's consent: %v", err)
	}
	return purpose
}

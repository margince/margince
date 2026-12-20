// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func leadIDWithEmail(t *testing.T, e *apptest.AppEnv, email string) ids.UUID {
	t.Helper()
	var id ids.UUID
	if err := e.Owner.QueryRow(context.Background(), `SELECT id FROM lead WHERE email = $1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func homeLeadIDs(t *testing.T, e *apptest.AppEnv, reader ids.UUID) map[ids.UUID]bool {
	t.Helper()
	seat := inquirySeatContext(t, e, reader)
	shown := map[ids.UUID]bool{}
	err := e.DB().Tx(seat, func(tx pgx.Tx) error {
		leads, err := contacts.HomeLeadsTx(seat, tx, reader, clocktest.Now(t), "FALSE")
		for _, lead := range leads {
			shown[lead.ID] = true
		}
		return err
	})
	if err != nil {
		t.Fatalf("reading Home's leads: %v", err)
	}
	return shown
}

func TestAFormPostFromAColleaguesAddressBecomesAMarkedTestLead(t *testing.T) {
	t.Parallel()
	e := setupFormsApp(t)
	owner := adminID(t, e)
	form := createForm(t, e, integration.AnyMap{
		"name": "Contact", "sender": "browser", "allowed_origins": []string{siteOrigin}, "owner_id": owner, "notify_owner": true,
	})
	for _, email := range []string{"ada@example.com", "outsider@visitor.example"} {
		if answer := browserPost(t, e, form.FormKey, url.Values{"email": {email}, "full_name": {"Visitor"}}, siteOrigin); answer.Status != http.StatusAccepted {
			t.Fatalf("post from %s: %d %s", email, answer.Status, answer.Body)
		}
	}
	test, outside := leadIDWithEmail(t, e, "ada@example.com"), leadIDWithEmail(t, e, "outsider@visitor.example")

	var lead crmcontracts.Lead
	if status := e.Call(t, "GET", "/v1/leads/"+test.String(), nil, nil, &lead); status != http.StatusOK || lead.ColleagueTestAt == nil {
		t.Fatalf("the lead page answered %d with colleague_test_at %v; the list must show the mark", status, lead.ColleagueTestAt)
	}
	if lead.Score != 0 {
		t.Errorf("the test lead has score %d, want none", lead.Score)
	}
	var marked int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM lead WHERE id = $1 AND colleague_test_at IS NOT NULL`, outside).Scan(&marked); err != nil || marked != 0 {
		t.Fatalf("a post from an outside address was marked: %d, %v", marked, err)
	}

	shown := homeLeadIDs(t, e, ids.MustParse(owner))
	if shown[test] {
		t.Error("Home offers the colleague's test lead")
	}
	if !shown[outside] {
		t.Error("Home no longer offers the outside lead; the exclusion is too wide")
	}
	for id, want := range map[ids.UUID]int{test: 0, outside: 1} {
		var told int
		if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM notice WHERE kind = 'website_lead' AND target_id = $1`, id).Scan(&told); err != nil {
			t.Fatal(err)
		}
		if told != want {
			t.Errorf("lead %s: %d new-lead notices, want %d", id, told, want)
		}
	}
	var owed int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM lead ld WHERE ld.id = $1 AND `+auth.LiveLeadInquiryClause("ld"), test).Scan(&owed); err != nil || owed != 0 {
		t.Errorf("the test lead owes a first reply (%d, %v)", owed, err)
	}
}

func markedCount(t *testing.T, e *apptest.AppEnv, id ids.UUID) int {
	t.Helper()
	var marked int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM lead WHERE id = $1 AND colleague_test_at IS NOT NULL`, id).Scan(&marked); err != nil {
		t.Fatal(err)
	}
	return marked
}

func newLeadNotices(t *testing.T, e *apptest.AppEnv, id ids.UUID) int {
	t.Helper()
	var told int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM notice WHERE kind = 'website_lead' AND target_id = $1`, id).Scan(&told); err != nil {
		t.Fatal(err)
	}
	return told
}

// A post whose address already has a lead lands on that lead. The colleague
// rule decides the notice from the posted address, and the mark follows only
// for a lead the website form itself made.
func TestAColleaguesPostOnAnExistingLeadNeverNotifiesAndMarksOnlyAFormLead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		address    string
		leadSource string
		marked     int
		notices    int
		gmailClaim bool
	}{
		{"a lead made by hand stays unmarked", "ada@example.com", "api", 0, 0, false},
		{"a lead the form made is marked", "ada@example.com", "webform", 1, 0, false},
		{"a webmail customer is no colleague even with a legacy claim", "buyer@gmail.com", "webform", 0, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := setupFormsApp(t)
			owner := adminID(t, e)
			if tc.gmailClaim {
				if _, err := e.Owner.Exec(context.Background(), `INSERT INTO workspace_email_domain (domain, source, verified) VALUES ('gmail.com', 'admin', true)`); err != nil {
					t.Fatal(err)
				}
			}
			var created crmcontracts.Lead
			if status := e.Call(t, "POST", "/v1/leads", integration.AnyMap{"email": tc.address, "full_name": "Existing"}, nil, &created); status != http.StatusCreated {
				t.Fatalf("creating the existing lead: %d", status)
			}
			if _, err := e.Owner.Exec(context.Background(), `UPDATE lead SET source = $2, owner_id = $3 WHERE id = $1`, created.Id, tc.leadSource, owner); err != nil {
				t.Fatal(err)
			}
			form := createForm(t, e, integration.AnyMap{
				"name": "Contact", "sender": "browser", "allowed_origins": []string{siteOrigin}, "owner_id": owner, "notify_owner": true,
			})
			if answer := browserPost(t, e, form.FormKey, url.Values{"email": {tc.address}, "full_name": {"Visitor"}}, siteOrigin); answer.Status != http.StatusAccepted {
				t.Fatalf("post: %d %s", answer.Status, answer.Body)
			}
			id := ids.UUID(created.Id)
			if got := markedCount(t, e, id); got != tc.marked {
				t.Errorf("marked = %d, want %d", got, tc.marked)
			}
			if got := newLeadNotices(t, e, id); got != tc.notices {
				t.Errorf("new-lead notices = %d, want %d", got, tc.notices)
			}
		})
	}
}

// With an inquiry policy on the form, a post from an outside address onto an
// existing lead routes and opens a task. The same post from a colleague's
// address does neither, whether or not the lead could be marked.
func TestAColleaguesPostOnAnExistingLeadStartsNoInquiryAutomation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		address string
		handled bool
	}{{"a colleague's post", "ada@example.com", false}, {"an outside post", "outsider@visitor.example", true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := setupFormsApp(t)
			form := createForm(t, e, integration.AnyMap{"name": "Inquiries", "sender": "browser", "allowed_origins": []string{siteOrigin}})
			setupInquiryPolicy(t, e, form, "one_colleague")
			var existing crmcontracts.Lead
			if status := e.Call(t, "POST", "/v1/leads", integration.AnyMap{"email": tc.address, "full_name": "Existing"}, nil, &existing); status != http.StatusCreated {
				t.Fatalf("creating the existing lead: %d", status)
			}
			if answer := browserPost(t, e, form.FormKey, url.Values{"email": {tc.address}, "message": {"Please call"}}, siteOrigin); answer.Status != http.StatusAccepted {
				t.Fatalf("post: %d %s", answer.Status, answer.Body)
			}
			if err := compose.NewWorkflowEngine(e.DB()).HandleEvent(t.Context(), inquiryEvent(t, e, tc.address, "activity.captured")); err != nil {
				t.Fatal(err)
			}
			var handled *string
			var tasks int
			if err := e.Owner.QueryRow(t.Context(), `SELECT raw->>'handling_automation_id' FROM activity WHERE kind = 'note' AND source_system = 'web_form' AND raw->>'email' = $1`, tc.address).Scan(&handled); err != nil {
				t.Fatal(err)
			}
			if err := e.Owner.QueryRow(t.Context(), `SELECT count(*) FROM activity WHERE kind = 'task' AND source_system = $1`, provenance.WebsiteInquirySource).Scan(&tasks); err != nil {
				t.Fatal(err)
			}
			if (handled != nil) != tc.handled || (tasks == 1) != tc.handled || tasks > 1 {
				t.Errorf("automation recorded on the note: %v, inquiry tasks: %d, want handled=%v", handled != nil, tasks, tc.handled)
			}
		})
	}
}

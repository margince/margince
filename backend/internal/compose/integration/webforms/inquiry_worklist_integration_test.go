// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestWebsiteInquiryWorklistShowsAcceptedWorkBeforeItsDeadline(t *testing.T) {
	t.Parallel()
	for _, days := range []int{1, 30} {
		t.Run(strconv.Itoa(days), func(t *testing.T) {
			e := setupFormsApp(t)
			form := createForm(t, e, integration.AnyMap{"name": "Inquiries", "sender": "browser", "allowed_origins": []string{siteOrigin}})
			policy := setupInquiryPolicy(t, e, form, "one_colleague")
			params := policy.Params
			params["due_in_days"] = days
			if status := e.Call(t, "PATCH", "/v1/automations/"+policy.Id.String(), integration.AnyMap{"params": params}, inquiryVersion(t, policy), &policy); status != http.StatusOK {
				t.Fatalf("set deadline: %d", status)
			}
			if answer := browserPost(t, e, form.FormKey, url.Values{"email": {"worklist@visitor.example"}, "message": {"Please call"}}, siteOrigin); answer.Status != http.StatusAccepted {
				t.Fatalf("submission: %d", answer.Status)
			}
			event := inquiryEvent(t, e, "worklist@visitor.example", "activity.captured")
			if err := compose.NewWorkflowEngine(e.DB()).HandleEvent(t.Context(), event); err != nil {
				t.Fatal(err)
			}
			var task commonapi.Activity
			var taskID ids.UUID
			if err := e.Owner.QueryRow(t.Context(), `SELECT id FROM activity WHERE kind='task' AND source_system=@system`, pgx.NamedArgs{"system": provenance.WebsiteInquirySource}).Scan(&taskID); err != nil {
				t.Fatal(err)
			}
			if status := e.Call(t, "GET", "/v1/activities/"+taskID.String(), nil, nil, &task); status != http.StatusOK {
				t.Fatalf("task: %d", status)
			}
			if task.DueAt == nil || task.Version == nil {
				t.Fatal("inquiry task has no deadline or version")
			}
			var future commonapi.Activity
			if status := e.Call(t, "POST", "/v1/activities", integration.AnyMap{"kind": "task", "subject": "Unrelated future work", "occurred_at": task.CreatedAt, "due_at": task.DueAt, "assignee_id": task.AssigneeId, "source": "manual"}, nil, &future); status != http.StatusCreated {
				t.Fatalf("unrelated task: %d", status)
			}
			path := "/v1/worklist?scope=all&view=today"
			var selected briefapi.Worklist
			if status := e.Call(t, "GET", path+"&filter=website_inquiries", nil, nil, &selected); status != http.StatusOK {
				t.Fatalf("website inquiry filter: %d", status)
			}
			if len(selected.Queue) != 1 || selected.Queue[0].Id != taskID.String() || selected.Queue[0].Kind == nil || *selected.Queue[0].Kind != provenance.WebsiteInquirySource {
				t.Fatalf("website filter returned other work: %+v", selected.Queue)
			}
			if !task.DueAt.After(selected.AsOf) {
				t.Fatalf("fixture does not exercise work before its deadline: due=%s as_of=%s", task.DueAt, selected.AsOf)
			}
			var today briefapi.Worklist
			if status := e.Call(t, "GET", path, nil, nil, &today); status != http.StatusOK {
				t.Fatalf("today: %d", status)
			}
			visible := false
			for _, item := range today.Queue {
				visible = visible || item.Id == taskID.String()
			}
			if !visible {
				t.Fatalf("accepted inquiry is hidden until its deadline: %+v", today.Queue)
			}
			var upcoming briefapi.Worklist
			if status := e.Call(t, "GET", path+"&filter=upcoming", nil, nil, &upcoming); status != http.StatusOK {
				t.Fatalf("upcoming: %d", status)
			}
			if days == 1 {
				visible := false
				for _, item := range upcoming.Queue {
					visible = visible || item.Id == future.Id.String()
				}
				if !visible {
					t.Fatalf("upcoming hid an ordinary task without inquiry provenance: %+v", upcoming.Queue)
				}
			}
			for _, item := range upcoming.Queue {
				if item.Id == taskID.String() {
					t.Fatal("accepted inquiry was listed a second time as future work")
				}
			}
			if status := e.Call(t, "PATCH", "/v1/activities/"+taskID.String(), integration.AnyMap{"is_done": true}, map[string]string{"If-Match": strconv.FormatInt(int64(*task.Version), 10)}, nil); status != http.StatusOK {
				t.Fatalf("mark handled: %d", status)
			}
			selected = briefapi.Worklist{}
			if status := e.Call(t, "GET", path+"&filter=website_inquiries", nil, nil, &selected); status != http.StatusOK || len(selected.Queue) != 0 {
				t.Fatalf("handled inquiry remains open: %d %+v", status, selected.Queue)
			}
		})
	}
}

func TestWebsiteInquiryWithoutPlanOpensTheLead(t *testing.T) {
	t.Parallel()
	e := setupFormsApp(t)
	form := createForm(t, e, integration.AnyMap{"name": "Direct inquiries", "owner_id": adminID(t, e), "sender": "browser", "allowed_origins": []string{siteOrigin}})
	if answer := browserPost(t, e, form.FormKey, url.Values{"email": {"hello@visitor.example"}, "message": {"Please call"}}, siteOrigin); answer.Status != http.StatusAccepted {
		t.Fatalf("submission: %d", answer.Status)
	}
	var page struct {
		Data []commonapi.Lead `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/leads?lead_flow=inbound", nil, nil, &page); status != http.StatusOK || len(page.Data) != 1 {
		t.Fatalf("inbound: %d %+v", status, page)
	}
	lead := page.Data[0]
	if lead.ReplyDue == nil || !*lead.ReplyDue || lead.LeadFlow == nil || *lead.LeadFlow != "inbound" {
		t.Fatal("inquiry missing reply or direction")
	}
	for scope, want := range map[string]int{"mine": 1, "all": 1, "unassigned": 0} {
		var work briefapi.Worklist
		if status := e.Call(t, "GET", "/v1/worklist?scope="+scope+"&view=today&filter=website_inquiries", nil, nil, &work); status != http.StatusOK || len(work.Queue) != want || want == 1 && (work.Queue[0].Source != "lead_response" || work.Queue[0].Subject == nil || work.Queue[0].Subject.Id.String() != lead.Id.String()) {
			t.Fatalf("%s worklist: %d %+v", scope, status, work)
		}
	}
}

func TestRepeatInquiryReturnsToFrontOfInbound(t *testing.T) {
	t.Parallel()
	e := setupFormsApp(t)
	form := createForm(t, e, integration.AnyMap{"name": "Repeat inquiries", "owner_id": adminID(t, e), "sender": "browser", "allowed_origins": []string{siteOrigin}})
	post := func(email, message string) {
		t.Helper()
		if res := browserPost(t, e, form.FormKey, url.Values{"email": {email}, "message": {message}}, siteOrigin); res.Status != http.StatusAccepted {
			t.Fatalf("submission: %d", res.Status)
		}
	}
	page := func(query string) commonapi.LeadListResponse {
		t.Helper()
		var rows commonapi.LeadListResponse
		if status := e.Call(t, "GET", "/v1/leads?lead_flow=inbound&limit=1"+query, nil, nil, &rows); status != http.StatusOK || len(rows.Data) != 1 {
			t.Fatalf("inbound: %d %+v", status, rows)
		}
		return rows
	}
	const returning = "returning@visitor.example"
	post(returning, "What do you offer?")
	original := page("").Data[0]
	post("another@visitor.example", "Please call")
	other := page("").Data[0]
	if other.Id == original.Id {
		t.Fatal("new inquiry did not come first")
	}
	post(returning, "Can we meet?")
	first := page("")
	latest := first.Data[0]
	if latest.Id != original.Id || !latest.CreatedAt.Equal(original.CreatedAt) || latest.LastInboundAt == nil || other.LastInboundAt == nil || !latest.LastInboundAt.After(*other.LastInboundAt) || latest.LastInboundId == nil || original.LastInboundId == nil || *latest.LastInboundId == *original.LastInboundId {
		t.Fatalf("missing repeat inquiry: %+v", latest)
	}
	note := integration.AnyMap{
		"kind": "note", "body": "Internal review", "source": "manual", "occurred_at": latest.LastInboundAt,
		"links": []integration.AnyMap{{"entity_type": "lead", "entity_id": other.Id}},
	}
	if status := e.Call(t, "POST", "/v1/activities", note, nil, nil); status != http.StatusCreated {
		t.Fatalf("internal note: %d", status)
	}
	if first.Page.NextCursor == nil {
		t.Fatal("no cursor")
	}
	second := page("&cursor=" + url.QueryEscape(*first.Page.NextCursor))
	if second.Data[0].Id != other.Id || second.Page.HasMore || second.Data[0].LastInboundAt == nil || !second.Data[0].LastInboundAt.Equal(*other.LastInboundAt) {
		t.Fatal("cursor repeated or skipped an inquiry")
	}
	var mine commonapi.LeadListResponse
	path := "/v1/leads?limit=1&owner_id=" + adminID(t, e)
	if status := e.Call(t, "GET", path, nil, nil, &mine); status != http.StatusOK || len(mine.Data) != 1 || mine.Data[0].Id != latest.Id || mine.Page.NextCursor == nil {
		t.Fatalf("personal queue: %d %+v", status, mine)
	}
	var next commonapi.LeadListResponse
	if status := e.Call(t, "GET", path+"&cursor="+url.QueryEscape(*mine.Page.NextCursor), nil, nil, &next); status != http.StatusOK || len(next.Data) != 1 || next.Data[0].Id != other.Id {
		t.Fatalf("personal continuation: %d %+v", status, next)
	}
	var work briefapi.Worklist
	if status := e.Call(t, "GET", "/v1/worklist?scope=mine&view=today&filter=website_inquiries", nil, nil, &work); status != http.StatusOK || len(work.Queue) != 2 || work.Queue[0].Id != latest.Id.String() {
		t.Fatalf("worklist: %d %+v", status, work)
	}
	if page("&sort=-created_at").Data[0].Id != other.Id {
		t.Fatal("inbound overrode explicit creation order")
	}
}

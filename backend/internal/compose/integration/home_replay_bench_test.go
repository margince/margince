// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
)

//testdb:serial the statement recorder accounts for all work on the app pool
func TestHomeDayReplay(t *testing.T) {
	m := newReviewMorning(t)
	meter := new(reviewMeter)
	app := coldBootWith(t, m.doors.E, meter.attach(t))
	defer app.Close()
	t.Logf("Home fixture clock=%s role=admin", m.now)
	replayHomeReads(t, app, meter, homeExpectations{})
	want := seedReplayDay(t, m)
	mustCall(t, m.doors.E, http.MethodPost, "/v1/brief", nil, http.StatusCreated, nil)
	replayHomeReads(t, app, meter, want)

	var team struct {
		ID string `json:"id"`
	}
	mustCall(t, m.doors.E, http.MethodPost, "/v1/teams", AnyMap{"name": "West Fen"}, http.StatusCreated, &team)
	for _, role := range []string{"rep", "manager"} {
		peer := signInSeat(t, m.doors.E, "west-"+role, role, team.ID)
		for name, path := range map[string]string{"deals": "/v1/home/deals", "today": worklistDay + "mine&view=today"} {
			status, body, _ := peer.Get(t, app, path)
			if status != http.StatusOK {
				t.Fatalf("%s %s returned %d", role, name, status)
			}
			homeExpectations{}.check(t, name, body)
		}
	}
	anonymous := *app.Client
	anonymous.Jar = nil
	status, _, _ := (Seat{Client: &anonymous}).Get(t, app, "/v1/home/deals")
	if status != http.StatusUnauthorized {
		t.Fatalf("unsigned Home read returned %d", status)
	}
}

func seedReplayDay(t *testing.T, m reviewMorning) homeExpectations {
	t.Helper()
	want := homeExpectations{tasks: make(map[string]time.Time)}
	account := m.create(t, "companies", AnyMap{"display_name": "East Fen"})
	m.now = m.now.Truncate(time.Second)
	for i, subject := range []string{"Confirm the delivery address", "Prepare the presentation", "Send the quote"} {
		deal := m.deal(t, subject, account, m.owner)
		want.deals = append(want.deals, deal)
		hours := -24 * (i + 1)
		task := m.activity(t, "deal", deal, subject, hours, AnyMap{"kind": "task"})
		want.tasks[task] = m.now.Add(time.Duration(hours) * time.Hour)
	}
	lead := m.create(t, "leads", AnyMap{
		"full_name": "Robin Hill", "company_name": "Willow Works", "email": "robin@willow.test", "owner_id": m.owner,
	})
	m.activity(t, "lead", lead, "Purchase request", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "Please quote for three seats."})
	want.leads = []string{lead}
	return want
}

func replayHomeReads(t *testing.T, app *apptest.AppEnv, meter *reviewMeter, want homeExpectations) {
	t.Helper()
	day := "empty"
	if len(want.deals) > 0 {
		day = "busy"
	}
	reader := Seat{Client: app.Client}
	// Home carries only meetings in its compact queue. Task identities need the full Today view.
	calls := append(homeCalls(dailyInput{}), dailyCall{Name: "today", Path: worklistDay + "mine&view=today"})
	for _, call := range calls {
		result := costResult{Name: day + "-" + call.Name}
		expected := http.StatusOK
		if call.Name == "brief" && day == "empty" {
			expected = http.StatusNotFound
		}
		read := func() []byte {
			t.Helper()
			status, answer, _ := reader.Get(t, app, call.Path)
			if status != expected {
				t.Fatalf("%s returned %d, want %d", result.Name, status, expected)
			}
			return answer
		}
		want.check(t, call.Name, read())
		for i := range homeColdRounds {
			var body []byte
			elapsed := meter.sample(t, result.Name, func() { body = read() })
			want.check(t, call.Name, body)
			result.Times = append(result.Times, elapsed)
			t.Logf("home sample=%d case=%s bytes=%d", i+1, result.Name, len(body))
		}
		result.fill()
		t.Logf("home case=%s n=%d p50=%v p95=%v", result.Name, len(result.Times), result.P50, result.P95)
	}
}

func (want homeExpectations) check(t *testing.T, name string, body []byte) {
	t.Helper()
	if !json.Valid(body) {
		t.Fatalf("%s did not return JSON", name)
	}
	switch name {
	case "worklist", "today":
		var list briefapi.Worklist
		if err := json.Unmarshal(body, &list); err != nil {
			t.Fatal(err)
		}
		if list.Queue == nil || len(list.SourcesUnavailable) > 0 || (len(want.tasks) == 0 && len(list.Queue) > 0) {
			t.Fatalf("%s: rows=%d unavailable=%v", name, len(list.Queue), list.SourcesUnavailable)
		}
		if name == "today" && !want.matchesTasks(list.Queue) {
			for _, row := range list.Queue {
				t.Logf("row %s %s due %v late %v", row.Source, row.Id, row.DueAt, row.Overdue != nil && *row.Overdue)
			}
			t.Fatalf("expected overdue tasks %v", want.tasks)
		}
	case "deals":
		var home briefapi.HomeDeals
		if err := json.Unmarshal(body, &home); err != nil {
			t.Fatal(err)
		}
		if !want.matchesHome(home) {
			t.Fatalf("unexpected Home: deals=%d leads=%d meetings=%d other=%d sections=%+v counts=%+v", len(home.Deals), len(home.Leads.Rows), len(home.Meetings), len(home.OtherWork), home.Sections, home.Counts)
		}
	}
}

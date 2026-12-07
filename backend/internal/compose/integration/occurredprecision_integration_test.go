// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

// dayRead is the part of an activity a day entry is judged by.
type dayRead struct {
	ID                string    `json:"id"`
	OccurredAt        time.Time `json:"occurred_at"`
	OccurredPrecision string    `json:"occurred_precision"`
}

func readDay(t *testing.T, raw json.RawMessage) dayRead {
	t.Helper()
	var read dayRead
	if err := json.Unmarshal(raw, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

// setInstallationZone moves the zone that says which date is today.
func setInstallationZone(t *testing.T, e *apptest.AppEnv, zone string) *time.Location {
	t.Helper()
	if _, err := e.Owner.Exec(context.Background(),
		`UPDATE setting SET value = to_jsonb($1::text) WHERE key = 'installation.timezone'`, zone); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// isDayOn says a read is a day entry stored at noon UTC of date.
func isDayOn(read dayRead, date string) bool {
	at := read.OccurredAt.UTC()
	return read.OccurredPrecision == "day" && at.Format(time.DateOnly) == date && at.Hour() == 12 && at.Minute() == 0
}

// A date-only entry is a day on the web form's door and on the agent's. A later
// read says so, rather than offering the anchor as a time.
func TestADayEntryIsADayOverBothDoors(t *testing.T) {
	t.Parallel()
	d := newTwoDoors(t, "day-entry-doors", "read", "write")
	for _, door := range []string{"http", "tool"} {
		t.Run(door, func(t *testing.T) {
			fields := map[string]any{
				"kind": "note", "subject": "Met at the fair",
				"occurred_at": "2026-03-09T12:00:00+07:00", "occurred_precision": "day",
			}
			var made json.RawMessage
			if door == "http" {
				fields["source"] = "manual"
				made = d.restStatus(t, "POST", "/v1/activities", fields, http.StatusCreated)
			} else {
				made = d.tool(t, "log_activity", fields)
			}
			read := readDay(t, d.restStatus(t, "GET", "/v1/activities/"+anIDIn(t, made), nil, http.StatusOK))
			if !isDayOn(read, "2026-03-09") {
				t.Fatalf("read back %v as %q, want 9 March at noon UTC as a day", read.OccurredAt, read.OccurredPrecision)
			}
		})
	}
}

// The web client sends a picked date at noon UTC. The server stores that date
// at noon UTC whatever the installation zone, east and west of UTC.
func TestAWebDayIsStoredAtNoonUTCInAnyZone(t *testing.T) {
	t.Parallel()
	d := newTwoDoors(t, "day-entry-zones", "read", "write")
	for _, zone := range []string{"Pacific/Auckland", "Pacific/Pago_Pago"} {
		t.Run(zone, func(t *testing.T) {
			setInstallationZone(t, d.e, zone)
			made := d.restStatus(t, "POST", "/v1/activities", map[string]any{
				"kind": "note", "subject": "Met at the fair", "source": "manual",
				"occurred_at": "2025-03-09T12:00:00Z", "occurred_precision": "day",
			}, http.StatusCreated)
			read := readDay(t, d.restStatus(t, "GET", "/v1/activities/"+anIDIn(t, made), nil, http.StatusOK))
			if !isDayOn(read, "2025-03-09") {
				t.Fatalf("read back %v as %q in %s, want 2025-03-09 at noon UTC as a day", read.OccurredAt, read.OccurredPrecision, zone)
			}
		})
	}
}

// A day with no date to anchor it is refused on the wire, naming the field.
func TestADayWithoutADateIsRefusedOnTheWire(t *testing.T) {
	t.Parallel()
	d := newTwoDoors(t, "day-entry-refused", "read", "write")
	body := d.restStatus(t, "POST", "/v1/activities", map[string]any{
		"kind": "note", "subject": "Met at the fair", "source": "manual", "occurred_precision": "day",
	}, http.StatusUnprocessableEntity)
	var refusal struct {
		Details struct {
			Errors []struct {
				Field string `json:"field"`
			} `json:"errors"`
		} `json:"details"`
	}
	if err := json.Unmarshal(body, &refusal); err != nil || len(refusal.Details.Errors) == 0 || refusal.Details.Errors[0].Field != "occurred_at" {
		t.Fatalf("the refusal = %s, want it to name occurred_at", body)
	}
}

// A day cell is a day's activity, and a cell with a time keeps its time.
func TestAnImportedDayCellIsADay(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	setInstallationZone(t, e, "America/New_York")
	_, report := importActivities(t, e, map[string]string{
		"contacts.csv": "ref,email,name\nP-1,jo@day-cell.example,Jo Tran\n",
		"activities.csv": activityHeader + "\n" +
			"A-1,meeting,Day-only visit,,2025-03-09,contact:P-1,90,held,\n" +
			"A-2,call,Timed call,,2025-03-04T09:30:00+07:00,contact:P-1,25,,outbound\n",
	}, contactAndActivityParts())
	if report.Disposition.Created != 3 {
		t.Fatalf("disposition = %+v, issues %+v, want the contact and two activities", report.Disposition, report.Issues)
	}
	if read := storedDay(t, e, "Day-only visit"); !isDayOn(read, "2025-03-09") {
		t.Errorf("the day cell landed at %v as %q, want 9 March at noon UTC as a day", read.OccurredAt, read.OccurredPrecision)
	}
	if read := storedDay(t, e, "Timed call"); read.OccurredPrecision != "instant" {
		t.Errorf("the timed cell landed as %q, want instant", read.OccurredPrecision)
	}
}

// storedDay reads one activity's time as the store holds it.
func storedDay(t *testing.T, e *apptest.AppEnv, subject string) dayRead {
	t.Helper()
	var read dayRead
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT id::text, occurred_at, occurred_precision FROM activity WHERE subject = $1 AND archived_at IS NULL`,
		subject).Scan(&read.ID, &read.OccurredAt, &read.OccurredPrecision); err != nil {
		t.Fatalf("reading %q: %v", subject, err)
	}
	return read
}

// A corrected file rewrites a day row by its date. The same date changes nothing,
// a new date moves it, and a timed cell makes it an instant. The same date
// again leaves a day the web made alone.
func TestAReImportedDayCellComparesByDate(t *testing.T) {
	t.Parallel()
	e := setupImportApp(t)
	setInstallationZone(t, e, "America/New_York")
	parts := contactAndActivityParts()
	file := func(occurredAt string) map[string]string {
		return map[string]string{
			"contacts.csv":   "ref,email,name\nP-1,jo@day-reimport.example,Jo Tran\n",
			"activities.csv": activityHeader + "\nA-1,meeting,Fair visit,," + occurredAt + ",contact:P-1,90,held,\n",
		}
	}
	importActivities(t, e, file("2025-03-09"), parts)
	if _, same := importActivities(t, e, file("2025-03-09"), parts); same.Disposition.Updated != 0 || same.Disposition.Unchanged != 2 {
		t.Fatalf("the same date again = %+v, want everything unchanged", same.Disposition)
	}
	if _, moved := importActivities(t, e, file("2025-03-07"), parts); moved.Disposition.Updated != 1 {
		t.Fatalf("a new date = %+v, want the meeting rewritten", moved.Disposition)
	}
	if read := storedDay(t, e, "Fair visit"); !isDayOn(read, "2025-03-07") {
		t.Errorf("the rewritten row reads %v as %q, want 7 March as a day", read.OccurredAt, read.OccurredPrecision)
	}
	importActivities(t, e, file("2025-03-07T09:30:00-05:00"), parts)
	read := storedDay(t, e, "Fair visit")
	if read.OccurredPrecision != "instant" || !read.OccurredAt.Equal(time.Date(2025, 3, 7, 14, 30, 0, 0, time.UTC)) {
		t.Errorf("a timed cell left %v as %q, want 14:30 UTC as an instant", read.OccurredAt, read.OccurredPrecision)
	}

	var patched json.RawMessage
	if status := e.Call(t, http.MethodPatch, "/v1/activities/"+read.ID, map[string]any{"occurred_precision": "day"}, nil, &patched); status != http.StatusOK {
		t.Fatalf("making it a day on the web = %d: %s", status, patched)
	}
	if _, again := importActivities(t, e, file("2025-03-07"), parts); again.Disposition.Updated != 0 {
		t.Fatalf("the web's day re-imported on its own date = %+v, want it untouched", again.Disposition)
	}
	if read := storedDay(t, e, "Fair visit"); !isDayOn(read, "2025-03-07") {
		t.Errorf("the web's day reads %v as %q, want 7 March as a day", read.OccurredAt, read.OccurredPrecision)
	}
}

// A day becomes an instant only with the time it happened. A PATCH naming the
// precision alone is refused, naming occurred_at, and the day stays as it was.
func TestADayMadeAnInstantWithoutATimeIsRefusedOnTheWire(t *testing.T) {
	t.Parallel()
	d := newTwoDoors(t, "day-entry-instant", "read", "write")
	made := d.restStatus(t, "POST", "/v1/activities", map[string]any{
		"kind": "note", "subject": "Met at the fair", "source": "manual",
		"occurred_at": "2026-03-09T12:00:00Z", "occurred_precision": "day",
	}, http.StatusCreated)
	id := anIDIn(t, made)
	body := d.restStatus(t, "PATCH", "/v1/activities/"+id, map[string]any{"occurred_precision": "instant"}, http.StatusUnprocessableEntity)
	var refusal struct {
		Details struct {
			Errors []struct {
				Field string `json:"field"`
			} `json:"errors"`
		} `json:"details"`
	}
	if err := json.Unmarshal(body, &refusal); err != nil || len(refusal.Details.Errors) == 0 || refusal.Details.Errors[0].Field != "occurred_at" {
		t.Fatalf("the refusal = %s, want it to name occurred_at", body)
	}
	if read := readDay(t, d.restStatus(t, "GET", "/v1/activities/"+id, nil, http.StatusOK)); !isDayOn(read, "2026-03-09") {
		t.Errorf("after the refusal the note reads %v as %q, want the day untouched", read.OccurredAt, read.OccurredPrecision)
	}
}

// A day entry renders as its date's noon in UTC on every door. A day value's
// date is read in its own offset, so any other offset could name another date.
// The pool scans in UTC whatever the process zone (database's utctimes_test.go).
func TestADayEntryRendersAtNoonUTCOnEveryDoor(t *testing.T) {
	t.Parallel()
	d := newTwoDoors(t, "day-entry-utc", "read", "write")
	const noon = "2026-10-22T12:00:00Z"
	occurredAt := func(door string, raw json.RawMessage) {
		t.Helper()
		var read struct {
			OccurredAt string `json:"occurred_at"`
			// Fields is a tool result's record.
			Fields struct {
				OccurredAt string `json:"occurred_at"`
			} `json:"fields"`
		}
		if err := json.Unmarshal(raw, &read); err != nil {
			t.Fatal(err)
		}
		if read.OccurredAt+read.Fields.OccurredAt != noon {
			t.Errorf("%s renders the day as %q, want %q", door, read.OccurredAt+read.Fields.OccurredAt, noon)
		}
	}
	day := map[string]any{"kind": "note", "subject": "Fair", "occurred_at": noon, "occurred_precision": "day", "source": "manual"}
	made := d.restStatus(t, "POST", "/v1/activities", day, http.StatusCreated)
	occurredAt("POST", made)
	id := anIDIn(t, made)
	occurredAt("GET", d.restStatus(t, "GET", "/v1/activities/"+id, nil, http.StatusOK))
	occurredAt("PATCH", d.restStatus(t, "PATCH", "/v1/activities/"+id, map[string]any{"subject": "Trade fair"}, http.StatusOK))
	occurredAt("tool", d.tool(t, "log_activity", map[string]any{
		"kind": "note", "subject": "Fair", "occurred_at": noon, "occurred_precision": "day",
	}))
}

// A deal says how to read its last activity, from the activity the clock
// names, on its own read and in the list.
func TestADealSaysWhetherItsLastActivityIsADay(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	stages := apptest.DiscoverSeededPipeline(t, e)
	company := createdID(t, e, "/v1/companies", AnyMap{"display_name": "Day Deals GmbH", "source": "manual"})
	newDeal := func(name string) string {
		return createdID(t, e, "/v1/deals", AnyMap{
			"name": name, "pipeline_id": stages.PipelineID,
			"stage_id": stages.Open, "company_id": company, "source": "manual",
		})
	}
	cases := map[string]AnyMap{
		"day":     {"occurred_at": "2025-03-09T12:00:00Z", "occurred_precision": "day"},
		"instant": {"occurred_at": "2025-03-09T12:00:00Z"},
	}
	for want, when := range cases {
		dealID := newDeal("Deal read as " + want)
		note := AnyMap{
			"kind": "note", "subject": "Met at the fair", "source": "manual",
			"links": []AnyMap{{"entity_type": "deal", "entity_id": dealID}},
		}
		maps.Copy(note, when)
		mustCall(t, e, "POST", "/v1/activities", note, http.StatusCreated, nil)
		var deal struct {
			Precision string `json:"last_activity_precision"`
		}
		mustCall(t, e, "GET", "/v1/deals/"+dealID, nil, http.StatusOK, &deal)
		if deal.Precision != want {
			t.Errorf("a deal whose last activity is a %s reads last_activity_precision %q", want, deal.Precision)
		}
		var list struct {
			Data []struct {
				ID        string `json:"id"`
				Precision string `json:"last_activity_precision"`
			} `json:"data"`
		}
		mustCall(t, e, "GET", "/v1/deals?limit=200", nil, http.StatusOK, &list)
		for _, row := range list.Data {
			if row.ID == dealID && row.Precision != want {
				t.Errorf("the deal list reads a %s last activity as %q", want, row.Precision)
			}
		}
	}
	var untouched struct {
		Precision *string `json:"last_activity_precision"`
	}
	mustCall(t, e, "GET", "/v1/deals/"+newDeal("Untouched deal"), nil, http.StatusOK, &untouched)
	if untouched.Precision != nil {
		t.Errorf("a deal with no activity reads last_activity_precision %q, want none", *untouched.Precision)
	}
}

// A project says how to read its last activity on its own read and in the
// rollup its page draws.
func TestAProjectSaysWhetherItsLastActivityIsADay(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	company := createdID(t, e, "/v1/companies", AnyMap{"display_name": "Day Projects GmbH", "source": "manual"})
	for _, want := range []string{"day", "instant"} {
		project := createdID(t, e, "/v1/projects", AnyMap{"name": "Rollout " + want, "company_id": company, "source": "manual"})
		note := AnyMap{
			"kind": "note", "subject": "Met at the fair", "source": "manual",
			"occurred_at": "2025-03-09T12:00:00Z", "links": []AnyMap{{"entity_type": "project", "entity_id": project}},
		}
		if want == "day" {
			note["occurred_precision"] = "day"
		}
		mustCall(t, e, "POST", "/v1/activities", note, http.StatusCreated, nil)
		var read struct {
			Precision string `json:"last_activity_precision"`
		}
		mustCall(t, e, "GET", "/v1/projects/"+project, nil, http.StatusOK, &read)
		var page struct {
			Rollups struct {
				Precision string `json:"last_activity_precision"`
			} `json:"rollups"`
		}
		mustCall(t, e, "GET", "/v1/projects/"+project+"/360", nil, http.StatusOK, &page)
		if read.Precision != want || page.Rollups.Precision != want {
			t.Errorf("a project whose last activity is a %s reads %q on the record and %q in the rollup",
				want, read.Precision, page.Rollups.Precision)
		}
	}
}

// A company, its dormancy reading and its project cards say how to read their
// last activity, from the activity each stored clock names.
func TestACompanySaysWhetherItsLastActivityIsADay(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	for _, want := range []string{"day", "instant"} {
		company := createdID(t, e, "/v1/companies", AnyMap{"display_name": "Clock " + want + " GmbH", "source": "manual"})
		project := createdID(t, e, "/v1/projects", AnyMap{"name": "Rollout " + want, "company_id": company, "source": "manual"})
		note := AnyMap{
			"kind": "note", "subject": "Met at the fair", "source": "manual", "occurred_at": "2025-03-09T12:00:00Z",
			"links": []AnyMap{{"entity_type": "company", "entity_id": company}, {"entity_type": "project", "entity_id": project}},
		}
		if want == "day" {
			note["occurred_precision"] = "day"
		}
		mustCall(t, e, "POST", "/v1/activities", note, http.StatusCreated, nil)
		var record struct {
			Precision string `json:"last_activity_precision"`
		}
		mustCall(t, e, "GET", "/v1/companies/"+company, nil, http.StatusOK, &record)
		var page struct {
			StateStrip struct {
				Dormancy struct {
					Precision string `json:"last_activity_precision"`
				} `json:"dormancy"`
			} `json:"state_strip"`
			Projects []struct {
				Precision string `json:"last_activity_precision"`
			} `json:"projects"`
		}
		mustCall(t, e, "GET", "/v1/companies/"+company+"/360", nil, http.StatusOK, &page)
		if record.Precision != want || page.StateStrip.Dormancy.Precision != want {
			t.Errorf("a company whose last activity is a %s reads %q on the record and %q in its dormancy",
				want, record.Precision, page.StateStrip.Dormancy.Precision)
		}
		if len(page.Projects) != 1 || page.Projects[0].Precision != want {
			t.Errorf("its project card reads %+v, want one card read as %s", page.Projects, want)
		}
	}
}

// An activity the clock does not count says nothing about its precision, even at
// the clock's own instant. A called-off meeting tied with a date-only note
// leaves the company and the project reading the note's date.
func TestAnUncountedActivityAtTheClocksInstantDecidesNoPrecision(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	company := createdID(t, e, "/v1/companies", AnyMap{"display_name": "Tied Clock GmbH", "source": "manual"})
	project := createdID(t, e, "/v1/projects", AnyMap{"name": "Tied rollout", "company_id": company, "source": "manual"})
	callShowingBody(t, e, "POST", "/v1/activities", AnyMap{
		"kind": "note", "subject": "Met at the fair", "source": "manual",
		"occurred_at": "2025-03-09T12:00:00Z", "occurred_precision": "day",
		"links": []AnyMap{{"entity_type": "company", "entity_id": company}, {"entity_type": "project", "entity_id": project}},
	}, nil, http.StatusCreated)
	// A meeting is with a contact, never filed against a company, so it reaches
	// the company through an employee whose job had begun by then.
	buyer := createdID(t, e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "full_name": "Tied Buyer", "source": "manual"})
	callShowingBody(t, e, "POST", "/v1/relationships", AnyMap{
		"kind": "employment", "contact_id": buyer, "company_id": company, "source": "manual",
		"started_at": "2020-01-01", "is_current_primary": true,
	}, nil, http.StatusCreated)
	// It is logged first and called off afterwards, the way a rep does it.
	var meeting versionedWire
	logged := callShowingBody(t, e, "POST", "/v1/activities", AnyMap{
		"kind": "meeting", "subject": "Called off", "source": "manual", "occurred_at": "2025-03-09T12:00:00Z",
		"links": []AnyMap{{"entity_type": "contact", "entity_id": buyer}, {"entity_type": "project", "entity_id": project}},
	}, nil, http.StatusCreated)
	if err := json.Unmarshal(logged, &meeting); err != nil {
		t.Fatalf("decoding the logged meeting %s: %v", logged, err)
	}
	callShowingBody(t, e, "PATCH", "/v1/activities/"+meeting.ID, AnyMap{"meeting_status": "canceled"},
		withIfMatch(nil, meeting.Version), http.StatusOK)
	var record, card struct {
		Precision string `json:"last_activity_precision"`
	}
	mustCall(t, e, "GET", "/v1/companies/"+company, nil, http.StatusOK, &record)
	var page struct {
		Projects []struct {
			Precision string `json:"last_activity_precision"`
		} `json:"projects"`
	}
	mustCall(t, e, "GET", "/v1/companies/"+company+"/360", nil, http.StatusOK, &page)
	if len(page.Projects) == 1 {
		card.Precision = page.Projects[0].Precision
	}
	if record.Precision != "day" || card.Precision != "day" {
		t.Errorf("with a called-off meeting tied to the note, the company reads %q and its project %q, want day for both",
			record.Precision, card.Precision)
	}
}

// callShowingBody is a call that must answer want, and names the server's
// answer when it does not, so a refused arrange step says why.
func callShowingBody(t *testing.T, e *apptest.AppEnv, method, path string, body AnyMap, headers map[string]string, want int) json.RawMessage {
	t.Helper()
	var answer json.RawMessage
	if status := e.Call(t, method, path, body, headers, &answer); status != want {
		t.Fatalf("%s %s → %d, want %d: %s", method, path, status, want, answer)
	}
	return answer
}

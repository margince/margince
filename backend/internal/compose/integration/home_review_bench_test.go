// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type reviewMorning struct {
	doors    *apptest.TwoDoors
	now      time.Time
	owner    string
	pipeline apptest.SeededStages
}

func (m reviewMorning) create(t *testing.T, kind string, body AnyMap) string {
	t.Helper()
	var record struct{ ID string }
	if kind != "teams" {
		body["source"] = "manual"
	}
	mustCall(t, m.doors.E, "POST", "/v1/"+kind, body, http.StatusCreated, &record)
	if record.ID == "" {
		t.Fatalf("no ID for %s", kind)
	}
	return record.ID
}

func (m reviewMorning) deal(t *testing.T, name, company, owner string) string {
	return m.create(t, "deals", AnyMap{"name": name, "company_id": company, "owner_id": owner, "stage_id": m.pipeline.Open, "pipeline_id": m.pipeline.PipelineID, "expected_close_date": m.now.AddDate(0, 0, 12).Format(time.DateOnly)})
}

func (m reviewMorning) activity(t *testing.T, entity, id, subject string, hours int, body AnyMap) string {
	body["subject"] = subject
	body["links"] = []AnyMap{{"entity_type": entity, "entity_id": id}}
	stamp := m.now.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
	if body["kind"] == "task" {
		body["due_at"] = stamp
		body["assignee_id"] = m.owner
	} else {
		body["occurred_at"] = stamp
	}
	return m.create(t, "activities", body)
}

func (m reviewMorning) seed(t *testing.T, size int) string {
	account := m.create(t, "companies", AnyMap{"display_name": "East Fen"})
	first := m.deal(t, "East Fen mapping", account, m.owner)
	n := 1
	if size > 2 {
		m.seedRelatedWork(t, account)
		n = 3
	}
	for ; n < size; n++ {
		m.deal(t, fmt.Sprintf("Survey %02d", n), account, m.owner)
	}
	if size == 2 {
		return first
	}
	m.activity(t, "deal", first, "Mapping quotation", -120, AnyMap{"kind": "email", "direction": "outbound", "body": "To Jo. Here is the quote for the mapping work. Would May or June suit?"})
	m.activity(t, "deal", first, "Check start month for the mapping quotation", -24, AnyMap{"kind": "task"})
	lead := m.create(t, "leads", AnyMap{"full_name": "Cam Reed", "company_name": "Aster Rooms", "email": "cam@aster.test", "owner_id": m.owner})
	m.activity(t, "lead", lead, "Request for a room booking system", -80, AnyMap{"kind": "note", "body": "Can you quote for a booking system for eight rooms?"})
	m.activity(t, "lead", lead, "Booking requirements", -79, AnyMap{"kind": "email", "direction": "outbound", "body": "To Cam. Can you send the list of integrations? Regards, Alex"})
	if size > 6 {
		m.activity(t, "deal", first, "Jo needs a new scope before the board meeting", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "Please send the revised mapping scope today. Start dates can wait."})
	}
	return first
}

func (m reviewMorning) seedRelatedWork(t *testing.T, account string) {
	team := m.create(t, "teams", AnyMap{"name": "North"})
	peer := signInSeat(t, m.doors.E, "alex", "rep", team)
	peerDeal := m.deal(t, "East Fen training", account, peer.UserID)
	m.activity(t, "deal", peerDeal, "Call Rae about training dates", 240, AnyMap{"kind": "task"})
	m.activity(t, "deal", peerDeal, "To Alex from Rae: send the attendee list", -4, AnyMap{"kind": "email", "direction": "inbound", "body": "Alex, please send the list today."})
	partner := m.create(t, "contacts", AnyMap{"full_name": "Pax Wood", "linkedin_url": apptest.ContactProfile()})
	bid := m.deal(t, "East Fen drainage", account, m.owner)
	m.create(t, "relationships", AnyMap{"deal_id": bid, "kind": "deal_stakeholder", "contact_id": partner, "role": "champion"})
	m.activity(t, "deal", bid, "Prepare drainage presentation", -104, AnyMap{"kind": "task"})
	m.activity(t, "deal", bid, "Drainage presentation with external bid partner Pax Wood and client", -96, AnyMap{"kind": "meeting", "meeting_status": "held", "body": "Pax leads the bid and will send the workshop proposal."})
	m.activity(t, "contact", partner, "East Fen drainage workshop", -95, AnyMap{"kind": "email", "direction": "inbound", "body": "From Pax to the East Fen team, copied to seller. Thanks for the meeting. Would a workshop help?"})
}

func newReviewMorning(t *testing.T) reviewMorning {
	d := apptest.SetupTwoDoors(t, "morning", nil, "read")
	d.E.DescribeCompany(t)
	return reviewMorning{d, clocktest.Now(t).UTC(), apptest.SessionUserID(t, d.E), apptest.DiscoverSeededPipeline(t, d.E)}
}

func (m reviewMorning) snapshot(t *testing.T, first string, size int) {
	t.Helper()
	for _, p := range []string{"/v1/home/deals", worklistDay + "mine&view=today", "/v1/deals/" + first + "/status", "/v1/brief"} {
		var out json.RawMessage
		method, status := "GET", http.StatusOK
		if p == "/v1/brief" {
			method, status = "POST", http.StatusCreated
		}
		mustCall(t, m.doors.E, method, p, nil, status, &out)
		t.Logf("screen %d %s %s", status, p, out)
	}
	for _, kind := range []string{"deal", "lead", "activity"} {
		r := m.doors.MCP.CallOK(t, "list_records", AnyMap{"record_type": kind})
		var page agents.ListRecordsResult
		r.JSON(t, &page)
		if page.NextCursor != "" || (kind == "deal" && len(page.Records) != size) {
			t.Fatalf("incomplete %s snapshot (%d records)", kind, len(page.Records))
		}
		t.Logf("list %s %s", kind, r.Text)
	}
}

//testdb:serial concurrent fixtures distort cold and warm database timings
func TestHomeReviewBaseline(t *testing.T) {
	var active int
	for _, size := range []int{2, 6, 30} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			m := newReviewMorning(t)
			first := m.seed(t, size)
			meter := new(reviewMeter)
			worker := m.doors.E.RebootWith(t, meter.attach(t))
			meter.sample(t, "standing-sweep", func() { storeCostStandings(t, worker) })
			m.snapshot(t, first, size)
			var partial, rest agents.ListRecordsResult
			m.doors.MCP.CallOK(t, "list_records", AnyMap{"record_type": "deal", "limit": 1}).JSON(t, &partial)
			if len(partial.Records) != 1 || partial.NextCursor == "" {
				t.Fatal("a partial portfolio must signal more records")
			}
			m.doors.MCP.CallOK(t, "list_records", AnyMap{"record_type": "deal", "cursor": partial.NextCursor}).JSON(t, &rest)
			dealIDs := map[string]bool{partial.Records[0].ID.String(): true}
			for _, row := range rest.Records {
				dealIDs[row.ID.String()] = true
			}
			if len(dealIDs) != size || !dealIDs[first] || rest.NextCursor != "" || len(rest.Records) != size-1 {
				t.Fatal("continuation lost or duplicated a deal at the same account")
			}
			calls := measureReviewHome(t, m.doors.E)
			if size == 6 {
				active = calls
			}
			if size == 30 && active > 0 && calls > active+1 {
				t.Errorf("adding quiet deals grew warm read statements from %d to %d", active, calls)
			}
			ctx, passes := costStandingPasses(t, worker)
			meter.sample(t, "daily-sweep", func() {
				if err := passes.Sweep(ctx, false); err != nil {
					t.Fatal(err)
				}
			})
			m.activity(t, "deal", first, "Revised dates", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "I can start next month."})
			meter.sample(t, "one-change", func() {
				if err := passes.RecomputeOne(ctx, ids.MustParse(first)); err != nil {
					t.Fatal(err)
				}
			})
			worker.Close()
		})
	}
}

func TestHomeReviewExamples(t *testing.T) {
	t.Parallel()
	t.Run("delivery", func(t *testing.T) {
		m := newReviewMorning(t)
		company := m.create(t, "companies", AnyMap{"display_name": "Acre"})
		first := m.deal(t, "Sample shipment", company, m.owner)
		m.activity(t, "deal", first, "Shipment", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "Please send me delivery dates by noon today. Sam"})
		big := m.create(t, "deals", AnyMap{
			"name": "Regional contract", "company_id": company, "owner_id": m.owner,
			"stage_id": m.pipeline.Open, "pipeline_id": m.pipeline.PipelineID, "amount_minor": 90000000, "currency": "EUR",
			"expected_close_date": m.now.AddDate(0, 0, 1).Format(time.DateOnly),
		})
		m.activity(t, "deal", big, "Regional contract", -2, AnyMap{"kind": "email", "direction": "inbound", "body": "Please wait until Monday before contacting me again. Lee"})
		m.snapshot(t, first, 2)
	})
	t.Run("diagram", func(t *testing.T) {
		m := newReviewMorning(t)
		company := m.create(t, "companies", AnyMap{"display_name": "Acre"})
		team := m.create(t, "teams", AnyMap{"name": "North"})
		peer := signInSeat(t, m.doors.E, "alex", "rep", team)
		first := m.deal(t, "Technical fit", company, peer.UserID)
		m.activity(t, "deal", first, "Price", -4, AnyMap{"kind": "email", "direction": "inbound", "body": "Alex, how much is the annual licence? Sam"})
		m.activity(t, "deal", first, "System design", -2, AnyMap{"kind": "email", "direction": "outbound", "body": "Sam, I will send you the technical diagram today. Admin"})
		vendor := m.create(t, "leads", AnyMap{"full_name": "Robin Smith", "company_name": "Vendor West", "email": "robin@vendor.test", "owner_id": m.owner})
		m.activity(t, "lead", vendor, "Office chairs", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "Would you like to buy our chairs? Robin at Vendor West"})
		m.snapshot(t, first, 1)
	})
}

// Read each prefix before adding the next event so later evidence cannot
// leak into an earlier decision. A handoff note is not a buyer reply.
func TestHomeReviewLeadHistory(t *testing.T) {
	t.Parallel()
	m := newReviewMorning(t)
	team := m.create(t, "teams", AnyMap{"name": "North"})
	peer := signInSeat(t, m.doors.E, "alex", "rep", team)
	lead := m.create(t, "leads", AnyMap{"full_name": "Casey Lane", "email": "casey@acre.test", "owner_id": peer.UserID})
	colleague := m
	doors := *m.doors
	doors.E = peer.env(m.doors.E)
	colleague.doors = &doors
	want := map[string]bool{}
	check := func() {
		t.Helper()
		var result agents.ListRecordsResult
		m.doors.MCP.CallOK(t, "list_records", AnyMap{"record_type": "activity"}).JSON(t, &result)
		if result.NextCursor != "" || len(result.Records) != len(want) {
			t.Fatalf("got %d activities, want %d", len(result.Records), len(want))
		}
		for _, row := range result.Records {
			if !want[row.ID.String()] {
				t.Fatalf("unexpected event %s", row.ID)
			}
		}
	}
	check()
	want[colleague.activity(t, "lead", lead, "Requirements", -72, AnyMap{"kind": "email", "direction": "outbound", "body": "What capacity do you need?"})] = true
	check()
	want[m.activity(t, "lead", lead, "Handoff", -48, AnyMap{"kind": "note", "body": "Alex handed this inquiry to me."})] = true
	check()
	want[m.activity(t, "lead", lead, "Re: Requirements", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "We need ten seats. Casey"})] = true
	check()
}

func TestHomeReviewHoldout(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"review", "order", "installation"} {
		t.Run(name, func(t *testing.T) {
			m := newReviewMorning(t)
			company := m.create(t, "companies", AnyMap{"display_name": "Bay Mill"})
			first := m.deal(t, "Mill extension", company, m.owner)
			size := 1
			switch name {
			case "review":
				m.activity(t, "deal", first, "Review", -2, AnyMap{"kind": "email", "direction": "inbound", "body": "Confirmed for next month. Nothing else needed before then."})
			case "order":
				m.activity(t, "deal", first, "Send signed draft", -72, AnyMap{"kind": "task"})
				m.activity(t, "deal", first, "Order", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "The draft is signed. Could you send me the signed order today?"})
			case "installation":
				m.activity(t, "deal", first, "Call installer", -24, AnyMap{"kind": "task"})
				team := m.create(t, "teams", AnyMap{"name": "North"})
				peer := signInSeat(t, m.doors.E, "alex", "rep", team)
				other := m.deal(t, "Supplier agreement", company, peer.UserID)
				m.activity(t, "deal", other, "Contract changes", -1, AnyMap{"kind": "email", "direction": "inbound", "body": "Alex, could you take care of the contract changes?"})
				for i := range 30 {
					m.deal(t, fmt.Sprintf("Warehouse %02d", i), company, m.owner)
				}
				size = 32
			}
			m.snapshot(t, first, size)
		})
	}
}

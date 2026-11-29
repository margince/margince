// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// X04, "which open deals depend on a single contact", is the single_contact
// filter on the deal reports. A deal matches when it is open, one live
// contact sits on its committee, and the asker may see that contact. The deals
// of one case are worth distinct powers of two, so a sum names the deals an
// answer counted.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var askSingleContact = filterOn("single_contact", analyticsquery.OpEq, true)

// seat puts a contact on the deal's committee.
func (q *quietEnv) seat(t *testing.T, deal, contact ids.UUID) {
	t.Helper()
	q.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'manual', 'human:x')`, contact, deal)
}

// singleContactCase is the committees of one workspace: each deal is named by
// the amount it carries.
type singleContactCase struct {
	*quietEnv
	// byName maps a case to its deal's amount.
	byName map[string]int64
}

func (c *singleContactCase) dealWith(t *testing.T, name string, contacts ...ids.UUID) ids.UUID {
	t.Helper()
	deal, amount := c.deal(t, name, c.Rep1, nil)
	c.byName[name] = amount
	for _, contact := range contacts {
		c.seat(t, deal, contact)
	}
	return deal
}

// worth is the amount of the named deals.
func (c *singleContactCase) worth(names ...string) int64 {
	var total int64
	for _, name := range names {
		total += c.byName[name]
	}
	return total
}

func setupSingleContact(t *testing.T) *singleContactCase {
	t.Helper()
	c := &singleContactCase{quietEnv: setupQuiet(t), byName: map[string]int64{}}
	mine := func(name string) ids.UUID { return c.SeedContact(t, name, &c.Rep1) }
	theirs := c.SeedContact(t, "Colleague contact", &c.Rep3)
	c.MakeCapturePrivate(t, "contact", theirs, c.Rep3)

	c.dealWith(t, "one contact", mine("Solo"))
	c.dealWith(t, "two contacts", mine("First"), mine("Second"))
	c.dealWith(t, "no contact")

	archived := mine("Archived")
	c.WsExec(t, `UPDATE contact SET archived_at = now() WHERE id = $1`, archived)
	c.dealWith(t, "only an archived contact", archived)

	alongArchived := mine("Alongside archive")
	gone := mine("Gone")
	c.WsExec(t, `UPDATE contact SET archived_at = now() WHERE id = $1`, gone)
	c.dealWith(t, "one live and one archived", alongArchived, gone)

	survivor := mine("Survivor")
	mergedAway := mine("Merged away")
	c.WsExec(t, `UPDATE contact SET archived_at = now(), merged_into_id = $2 WHERE id = $1`, mergedAway, survivor)
	c.dealWith(t, "one live and one merged away", survivor, mergedAway)

	current, left := mine("Current"), mine("Left the deal")
	deal := c.dealWith(t, "one live and one seat ended", current, left)
	c.WsExec(t, `UPDATE relationship SET ended_at = current_date - 1 WHERE deal_id = $1 AND contact_id = $2`, deal, left)

	c.dealWith(t, "only a private contact of a colleague", theirs)
	c.dealWith(t, "only a colleague's open contact", c.SeedContact(t, "Open colleague contact", &c.Rep3))
	c.dealWith(t, "mine and a private contact of a colleague", mine("Mine"), theirs)

	won := c.dealWith(t, "closed with one contact", mine("Closed solo"))
	c.WsExec(t, `UPDATE deal SET status = 'won', closed_at = now(), fx_rate_to_base = 1 WHERE id = $1`, won)
	return c
}

// X04: Which open deals depend on a single contact? A deal with none, several,
// or only archived or merged-away contacts does not. A contact the asker may not
// see keeps its deal out of their answer, and the filter never names it.
func proveX04OpenDealsThatDependOnASingleContact(t *testing.T) {
	c := setupSingleContact(t)
	named := []string{
		"one contact", "one live and one archived", "one live and one merged away", "one live and one seat ended",
		"only a colleague's open contact",
	}

	rep := c.mustOpenAmount(quietSeat(c.Env), t, askSingleContact)
	anyStatus, err := c.sum(quietSeat(c.Env), t, analyticsquery.Query{
		Entity:   "deals-by-stage",
		GroupBy:  []string{"currency"},
		Measures: []analyticsquery.Measure{{Fn: analyticsquery.Sum, Field: "amount_minor", As: "amount"}},
		Filters:  []analyticsquery.Filter{askSingleContact},
	})
	if err != nil || anyStatus != rep {
		t.Errorf("asked of every deal whatever its status, the filter counts %d (%v), want the open deals' %d: "+
			"a closed deal depends on no contact", anyStatus, err, rep)
	}
	if want := c.worth(named...); rep != want {
		t.Errorf("a rep counts deals worth %d, want %d: a deal whose one contact the rep may not see, and a deal "+
			"with a second contact the rep may not see, must both stay out", rep, want)
	}
}

// The filter reads contacts and the edges to them, so a seat without either
// grant is not offered it.
func TestTheSingleContactFilterIsNotOfferedWithoutItsGrants(t *testing.T) {
	q := setupQuiet(t)
	for _, object := range []string{"contact", "relationship"} {
		_, err := q.openAmount(quietSeat(q.Env, object), t, askSingleContact)
		var refusal *analyticsquery.RefusalError
		if !errors.As(err, &refusal) || refusal.Kind != analyticsquery.RefusalUnsupported {
			t.Errorf("a seat with no %s grant asked single_contact and got %v, want it refused as no such field", object, err)
		}
	}
	if _, err := q.openAmount(quietSeat(q.Env), t, askSingleContact); err != nil {
		t.Errorf("a rep with both grants was refused: %v", err)
	}
}

// The drill-through opens the deals the count counted, for the asker's own
// contact scope.
func TestTheSingleContactDrillThroughOpensTheDealsTheCountCounted(t *testing.T) {
	c := setupSingleContact(t)
	query := analyticsquery.Query{
		Entity: "deals-by-stage", Filters: []analyticsquery.Filter{
			{Field: "status", Op: analyticsquery.OpEq, Value: "open"}, askSingleContact,
		},
		Measures: []analyticsquery.Measure{{Fn: analyticsquery.CountAll, As: "deals"}},
	}
	seat := quietSeat(c.Env)
	var counted, opened int
	if err := database.WithTx(seat, c.Pool, func(tx pgx.Tx) error {
		answer, err := compose.RunAnalyticsQuery(seat, tx, query, analyticsquery.Floor(1))
		if err != nil {
			return err
		}
		counted, _ = strconv.Atoi(fmt.Sprint(answer.Rows[0]["deals"]))
		explained, err := compose.ExplainAnalyticsCell(seat, tx, analyticsquery.Explain{Query: query}, analyticsquery.Floor(1))
		opened = len(explained.Rows)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if counted != 5 || opened != counted {
		t.Errorf("the count says %d deals and the drill-through opens %d, want both 5", counted, opened)
	}
}

// One answer on every door: the typed query and the report, over the route and
// the tool.
func TestSingleContactDealsAreOneAnswerOnEveryDoor(t *testing.T) {
	d := newTwoDoors(t, "single-contact-doors", "read")
	stages := apptest.DiscoverSeededPipeline(t, d.e)
	for i, seats := range []int{1, 2, 0} {
		for n := range dealsPerAge {
			deal := createdID(t, d.e, "/v1/deals", AnyMap{
				"name": fmt.Sprint("Committee ", seats, " ", n), "pipeline_id": stages.PipelineID, "stage_id": stages.Open,
				"source": "manual", "amount_minor": 1 << i, "currency": "EUR",
			})
			for range seats {
				seatContact(t, d, deal)
			}
		}
	}
	const want = dealsPerAge

	query := map[string]any{
		"entity": "deals-by-stage", "group_by": []any{"currency"}, "scope_kind": "workspace",
		"measures": []any{map[string]any{"fn": "sum", "field": "amount_minor", "as": "amount"}},
		"filters":  []any{map[string]any{"field": "single_contact", "op": "eq", "value": true}},
	}
	aggregates := []any{map[string]any{"fn": "sum", "field": "amount_minor", "as": "amount"}}
	report := map[string]any{
		"group_by": []any{"currency"}, "aggregates": aggregates, "filters": map[string]any{"single_contact": true},
	}
	toolReport := map[string]any{
		"report": "deals-by-stage", "group_by": report["group_by"], "aggregates": aggregates, "filters": report["filters"],
	}
	got := map[string]json.RawMessage{
		"analytics route": d.rest(t, "POST", "/v1/analytics/query", query),
		"analytics tool":  d.tool(t, "run_analytics_query", query),
		"report route":    d.rest(t, "POST", "/v1/reports/deals-by-stage", report),
		"report tool":     d.tool(t, "run_report", toolReport),
	}
	for door, raw := range got {
		var answer struct {
			Rows []map[string]any `json:"rows"`
		}
		if err := json.Unmarshal(raw, &answer); err != nil || len(answer.Rows) != 1 {
			t.Errorf("%s answered %s (%v), want one row", door, raw, err)
			continue
		}
		if sum := fmt.Sprint(answer.Rows[0]["amount"]); sum != fmt.Sprint(want) {
			t.Errorf("%s: deals on one contact sum to %s, want %d", door, sum, want)
		}
	}
}

// seatContact puts a new contact on a deal created through the API.
func seatContact(t *testing.T, d *twoDoors, deal string) {
	t.Helper()
	contact := ids.NewV7()
	ctx := context.Background()
	if _, err := d.e.Owner.Exec(ctx, `INSERT INTO contact (id, full_name, source, captured_by)
		VALUES ($1, 'Seat', 'manual', 'human:x')`, contact); err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	if _, err := d.e.Owner.Exec(ctx, `INSERT INTO relationship (kind, contact_id, deal_id, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'manual', 'human:x')`, contact, deal); err != nil {
		t.Fatalf("seating the contact: %v", err)
	}
}

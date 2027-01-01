// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"reflect"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestSalesPanelsKeepLiveDealsAndOutboundLeadsWithoutAdvice(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	ctx := e.Admin()
	now := clocktest.Now(t).UTC()
	clock := func() time.Time { return now }
	panels := SalesPanels{Pool: e.Pool, Day: newAttentionService(e.Pool, approvals.NewService(e.DB()), clock)}
	owner := ids.From[ids.UserKind](e.AdminUser)
	lead, _, err := e.Contacts.CreateLead(ctx, contacts.CreateLeadInput{FullName: new("Taylor Buyer"), Email: new("taylor@example.test"), Source: "manual", OwnerID: &owner})
	if err != nil {
		t.Fatal(err)
	}
	read := func() contacts.HomeLead {
		t.Helper()
		page := contacts.LeadCardWindow{}
		expected, err := newHomeLeadSource(e.Pool, clock).HomeLeads(ctx, &page)
		if err != nil {
			t.Fatal(err)
		}
		got, err := panels.Day.LeadPanel(ctx, contacts.LeadCardWindow{})
		if err != nil || !reflect.DeepEqual(expected, got.Rows) || len(got.Rows) != 1 || got.Rows[0].ID != ids.UUID(lead.Id) {
			t.Fatalf("lead list: %+v %v", got, err)
		}
		return got.Rows[0]
	}
	first := read()
	if first.OwesReply || first.LastInboundAt != nil || first.Deadline != nil {
		t.Fatal("invented an inbound request")
	}
	if !reflect.DeepEqual(first, read()) {
		t.Fatal("unchanged evidence drifted")
	}
	_, _, err = e.Activities.LogActivity(ctx, activities.LogActivityInput{Kind: "email", Direction: new("inbound"), OccurredAt: &now, Source: "manual", CounterpartyEmail: "taylor@example.test", Subject: new("Please quote 25 seats"), Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: first.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(); got.LastInboundAt == nil || len(got.InboundIDs) == 0 {
		t.Fatalf("reply missing: %+v", got)
	}
	pipeline, open, _ := integration.DealFixture(t, e)
	id := e.SeedDeal(t, "Annual seats", pipeline, open, &e.AdminUser)
	rows, err := panels.RankedDeals(ctx, nil)
	if err != nil || len(rows.Items) != 1 || rows.Items[0].QuoteRequested || rows.Items[0].Quote != nil {
		t.Fatalf("unexpected quote lookup: %+v %v", rows, err)
	}
	rows, err = panels.RankedDeals(ctx, map[ids.UUID]deals.HomeQuoteRef{id: {ID: ids.NewV7(), Revision: 1}})
	if err != nil || len(rows.Items) != 1 || ids.UUID(rows.Items[0].Row.Id) != id || !rows.Items[0].QuoteRequested || !rows.Items[0].Unconfirmed || rows.Items[0].Quote != nil {
		t.Fatalf("missing price: %+v %v", rows, err)
	}
	x, err := RegisterExtensions(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	x.BindRuntime(e.Pool, nil)
	for key, want := range map[string]string{"pipeline": id.String(), "leads": first.ID.String()} {
		content, err := x.HomeContent(ctx, key)
		if err != nil || len(content) != 1 || content[0].ID != want {
			t.Fatalf("%s returned %+v, want %s: %v", key, content, want, err)
		}
	}
}

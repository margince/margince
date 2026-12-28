// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package rowfacts

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestWorklistRowFactsTravelTogetherUnderTheReadersGrants(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contactID := e.SeedContact(t, "Alex", &e.Rep1)
	account := e.SeedCompany(t, "Example", &e.Rep1)
	meeting := ids.NewV7()
	now := clocktest.Now(t)
	e.WsExec(t, `INSERT INTO activity(id,kind,occurred_at,source,captured_by,audience) VALUES($1,'meeting',$2,'manual','human:test','workspace')`, meeting, now)
	e.WsExec(t, `INSERT INTO activity_participant(activity_id,role,address,user_id) SELECT $1,'organizer',email,id FROM app_user WHERE id=$2`, meeting, e.Rep1)
	read := Reader(e.Pool, func() time.Time { return now })
	request := attention.RowRequest{Contacts: []ids.UUID{contactID}, Unnamed: []ids.UUID{contactID}, Companies: []ids.UUID{account}, Meetings: []ids.UUID{meeting}, Rooms: []ids.UUID{meeting}}
	err := database.WithSnapshot(e.Admin(), e.Pool, func(ctx context.Context) error {
		ctx, meter := database.WithStatementMeter(ctx)
		facts, err := read(ctx, request)
		if err != nil {
			return err
		}
		cost := meter.Cost()
		if cost.Exchanges != 1 || cost.Statements < 6 {
			t.Errorf("row labels, touches, meeting and roster cost %+v", cost)
		}
		_, room := facts.Rooms[meeting]
		if !room || facts.Labels[contactID] != "Alex" || facts.Organizers[meeting] != e.Rep1 || facts.Owners[e.AdminUser] == "" {
			t.Errorf("missing row facts: %+v", facts)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(perms.Objects)
	delete(perms.Objects, "activity")
	request.Rooms = nil
	facts, err := read(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(facts.Contacts)+len(facts.Companies)+len(facts.Organizers) != 0 || facts.Labels[contactID] != "Alex" {
		t.Errorf("withheld activity changed the contact label or leaked facts: %+v", facts)
	}
}

func TestADealsCompanyIsReadUnderTheReadersGrants(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	file := func(company, deal string, companyOwner, dealOwner *ids.UUID) (companyID, dealID ids.UUID) {
		companyID, dealID = e.SeedCompany(t, company, companyOwner), e.SeedDeal(t, deal, pipeline, open, dealOwner)
		e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, companyID, dealID)
		return companyID, dealID
	}
	acme, retainer := file("Acme GmbH", "Retainer", &e.Rep1, &e.Rep1)
	private, withPrivate := file("Elsewhere AG", "Own deal", &e.Rep3, &e.Rep1)
	e.WsExec(t, `UPDATE company SET visibility = 'owner' WHERE id = $1`, private)
	_, archived := file("Nearby KG", "Past deal", &e.Rep1, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET archived_at = now() WHERE id = $1`, archived)
	noCompany := e.SeedDeal(t, "Unfiled", pipeline, open, &e.Rep1)
	read := Reader(e.Pool, func() time.Time { return clocktest.Now(t) })
	request := attention.RowRequest{Deals: []ids.UUID{retainer, withPrivate, archived, noCompany}}

	rep := integration.AccountRepPerms
	companyless := rep
	companyless.Objects = maps.Clone(rep.Objects)
	delete(companyless.Objects, "company")
	masked := rep
	masked.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "company_id", Condition: principal.MaskAlways}}

	named := map[ids.UUID]attention.CompanyName{retainer: {ID: acme, Name: "Acme GmbH"}}
	for name, reader := range map[string]struct {
		perms principal.Permissions
		want  map[ids.UUID]attention.CompanyName
	}{
		"sees the deal and its company":   {rep, named},
		"may not read companies":          {companyless, nil},
		"has the deal's company withheld": {masked, nil},
	} {
		facts, err := read(e.As(e.Rep1, nil, reader.perms), request)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !maps.Equal(facts.DealCompanies, reader.want) {
			t.Errorf("a reader who %s got %v, wanted %v", name, facts.DealCompanies, reader.want)
		}
	}
}

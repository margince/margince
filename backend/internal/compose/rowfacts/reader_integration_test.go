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

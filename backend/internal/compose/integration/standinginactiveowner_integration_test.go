// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// A deal whose owner was suspended, deactivated or archived still owes the
// buyer's unanswered mail to that owner. The deal's standing counts it, with
// its reply reminder. Every other reader, and the workspace's map of who
// answers which address, leaves that mail to nobody.

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// awayOwner is one deal of Rep2's with one buyer request Rep2 owes, and its
// reply reminder. The standing is read at 10:00, the request is due at 15:00.
type awayOwner struct {
	w                *requestWorld
	deal, request    ids.UUID
	now, due, leftAt time.Time
	stored           *dealstatus.StoredStandings
}

func newAwayOwner(t *testing.T) *awayOwner {
	t.Helper()
	e := integration.Setup(t)
	e.MoveToRole(t, e.Rep2, "rep")
	w := newRequestWorld(t, e)
	x := &awayOwner{w: w, deal: w.deal("Away owner", e.Rep2), now: monday.Add(10 * time.Hour), due: monday.Add(15 * time.Hour), leftAt: monday}
	x.request = w.mail(e.Rep2, x.deal, "Please answer by 15:00.", activities.OwedVerdictAsksUs, monday.Add(8*time.Hour))
	w.classify(monday.Add(9 * time.Hour))
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return x.now })
	x.stored = dealstatus.NewStoredStandings(svc, e.Deals, compose.DealStandingSeat(e.Pool))
	return x
}

// standing recomputes the deal's stored standing through the production seat
// and decodes it.
func (x *awayOwner) standing(t *testing.T) dealstatus.Stored {
	t.Helper()
	e := x.w.e
	system := principal.SystemActing(e.Admin(), "system:deal-standing")
	if err := database.WithTx(system, e.Pool, func(tx pgx.Tx) error {
		_, err := x.stored.RecomputeTx(system, tx, []ids.UUID{x.deal})
		return err
	}); err != nil {
		t.Fatalf("recomputing the standing: %+v", err)
	}
	doc, err := dealstatus.DecodeStored(json.RawMessage(e.WsScalar(t, `SELECT standing::text FROM deal WHERE id = $1`, x.deal)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// citesTheRequest fails unless the standing acts now on the request, due when
// its reminder is: the reminder was counted, not only the mail.
func (x *awayOwner) citesTheRequest(t *testing.T, label string, doc dealstatus.Stored) {
	t.Helper()
	if doc.State != dealstatus.StateActNow || doc.Source.Kind != dealstatus.SourceRequest ||
		doc.Source.ActivityID == nil || *doc.Source.ActivityID != x.request {
		t.Errorf("%s: the standing is %s on %s %v, want act_now on the request %s", label, doc.State, doc.Source.Kind, doc.Source.ActivityID, x.request)
	}
	if doc.DueAt == nil || !doc.DueAt.Equal(x.due) {
		t.Errorf("%s: the standing is due %v, want %v from the request's reminder", label, doc.DueAt, x.due)
	}
}

// identities reads the workspace's map and the inactive owners' map for seats
// in one transaction.
func (x *awayOwner) identities(t *testing.T, seats ...ids.UUID) (workspace, owners map[string][]string) {
	t.Helper()
	e := x.w.e
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		var err error
		if workspace, err = storekit.UnambiguousMailSeatIdentities(e.Admin(), tx); err != nil {
			return err
		}
		owners, err = storekit.InactiveOwnerMailIdentities(e.Admin(), tx, seats)
		return err
	}); err != nil {
		t.Fatalf("reading the mail identities: %v", err)
	}
	return workspace, owners
}

// dealReads runs the two batched deal reads the standing makes, with owners as
// the deals' inactive owners. It reports whether they found the request and
// its reminder.
func (x *awayOwner) dealReads(t *testing.T, owners ...ids.UUID) (request, reminder bool) {
	t.Helper()
	e := x.w.e
	mail, limit := "email", 8
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		requests, err := activities.ListActivitiesByDealTx(e.Admin(), tx, []ids.UUID{x.deal}, activities.ListActivitiesInput{
			Kind: &mail, Limit: &limit, RequestCurrentAsOf: &x.now, ReadableOnly: true, InactiveDealOwners: owners,
		})
		if err != nil {
			return err
		}
		for _, row := range requests[x.deal].Activities {
			request = request || ids.UUID(row.Id) == x.request
		}
		tasks, err := activities.OpenTasksByDealTx(e.Admin(), tx, []ids.UUID{x.deal}, activities.ListOpenTasksInput{
			AsOf: x.now, Limit: 8, ExcludeSystemMinted: true, KeepSourceSystem: activities.EmailRequestTaskSource,
			AssignedToDealOwner: true, InactiveDealOwners: owners,
		})
		if err != nil {
			return err
		}
		for _, task := range tasks[x.deal].Tasks {
			reminder = reminder || (task.SourceActivityID != nil && *task.SourceActivityID == x.request)
		}
		return nil
	}); err != nil {
		t.Fatalf("reading the deal's requests and tasks: %v", err)
	}
	return request, reminder
}

func TestAnInactiveOwnersUnansweredMailStillCountsInTheirDealsStanding(t *testing.T) {
	t.Parallel()
	x := newAwayOwner(t)
	e := x.w.e
	if reminders := e.WsScalar(t, `SELECT count(*)::text FROM activity
		WHERE source_system = 'email_request' AND source_activity_id = $1 AND assignee_id = $2`, x.request, e.Rep2); reminders != "1" {
		t.Fatalf("the request has %s reminders for its owner, want 1, so this test proves nothing", reminders)
	}
	x.citesTheRequest(t, "active", x.standing(t))
	for _, status := range []struct{ name, set string }{
		{"suspended", `UPDATE app_user SET status = 'suspended', archived_at = NULL WHERE id = $1`},
		{"deactivated", `UPDATE app_user SET status = 'deactivated', archived_at = NULL WHERE id = $1`},
		{"archived", `UPDATE app_user SET status = 'active', archived_at = $2 WHERE id = $1`},
	} {
		if status.name == "archived" {
			e.WsExec(t, status.set, e.Rep2, x.leftAt)
		} else {
			e.WsExec(t, status.set, e.Rep2)
		}
		x.citesTheRequest(t, status.name, x.standing(t))
	}
}

func TestOnlyTheStandingCountsAnInactiveOwnersMail(t *testing.T) {
	t.Parallel()
	x := newAwayOwner(t)
	e := x.w.e
	address := scalar[string](t, e, `SELECT lower(email) FROM app_user WHERE id = $1`, e.Rep2)
	workspace, owners := x.identities(t, e.Rep1, e.Rep2)
	if !slices.Contains(workspace[e.Rep2.String()], address) || len(owners) != 0 {
		t.Fatalf("an active owner: workspace %v, inactive owners %v; want the address in the workspace's map and no inactive owner", workspace[e.Rep2.String()], owners)
	}
	if request, reminder := x.dealReads(t, e.Rep2); !request || !reminder {
		t.Fatalf("an active owner's deal read request %v, reminder %v; want both", request, reminder)
	}

	e.WsExec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, e.Rep2)
	workspace, owners = x.identities(t, e.Rep1, e.Rep2)
	if _, held := workspace[e.Rep2.String()]; held {
		t.Errorf("the workspace's map still gives the deactivated owner %v", workspace[e.Rep2.String()])
	}
	if !slices.Contains(owners[e.Rep2.String()], address) || len(owners[e.Rep1.String()]) != 0 {
		t.Errorf("the inactive owners' map is %v, want only the deactivated owner's address", owners)
	}
	if request, reminder := x.dealReads(t); request || reminder {
		t.Errorf("a deal read without the owner's addresses found request %v, reminder %v; every other reader must leave them to nobody", request, reminder)
	}
	if request, reminder := x.dealReads(t, e.Rep2); !request || !reminder {
		t.Errorf("the standing's deal read found request %v, reminder %v; want both", request, reminder)
	}

	// A removed member's addresses are not brought back for any deal.
	e.WsExec(t, `UPDATE app_user SET removed_at = $2 WHERE id = $1`, e.Rep2, x.leftAt)
	if _, owners = x.identities(t, e.Rep2); len(owners) != 0 {
		t.Errorf("a removed owner still holds %v", owners)
	}
}

func TestAnAddressALiveColleagueHoldsStaysTheirs(t *testing.T) {
	t.Parallel()
	x := newAwayOwner(t)
	e := x.w.e
	address := scalar[string](t, e, `SELECT lower(email) FROM app_user WHERE id = $1`, e.Rep2)
	e.WsExec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, e.Rep2)
	// The colleague took over the departed owner's mailbox.
	e.WsExec(t, `INSERT INTO capture_connection (user_id, provider, mail_posture, account_label, status)
		VALUES ($1, 'gmail', 'shared', $2, 'connected')`, e.Rep1, address)
	workspace, owners := x.identities(t, e.Rep2)
	if !slices.Contains(workspace[e.Rep1.String()], address) {
		t.Fatalf("the colleague does not hold the mailbox's address: %v", workspace)
	}
	if len(owners) != 0 {
		t.Errorf("the inactive owner still holds %v, which the live colleague answers for", owners)
	}
	if request, reminder := x.dealReads(t, e.Rep2); !request || reminder {
		t.Errorf("the standing's deal read found request %v, reminder %v; want the colleague's request and not the old owner's reminder", request, reminder)
	}
}

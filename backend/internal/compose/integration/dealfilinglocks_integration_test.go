// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The order every change of a filing takes its locks in: companies, deals and
// projects first, the activity last. Two changes that agree on it cannot wait
// on each other.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// whileHeld runs change while another transaction holds the row lockSQL names,
// calls probe once change waits for that row, and then lets change finish.
func whileHeld(t *testing.T, lockSQL string, row ids.UUID, change func() error, probe func(other *pgx.Conn)) {
	t.Helper()
	ctx := context.Background()
	holder, err := FreshOwnerConn(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, lockSQL, row); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- change() }()
	waitUntilBlockedBy(t, holder)
	probe(FreshOwnerConn(t))
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil {
		t.Errorf("the change failed once the row was free: %v", err)
	}
}

// lockedElsewhere reports whether another transaction holds the row.
func lockedElsewhere(t *testing.T, conn *pgx.Conn, probeSQL string, row ids.UUID) bool {
	t.Helper()
	_, err := conn.Exec(context.Background(), probeSQL, row)
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.Code == "55P03" {
		return true
	}
	if err != nil {
		t.Fatal(err)
	}
	return false
}

const (
	lockActivityRow = `SELECT 1 FROM activity WHERE id = $1 FOR UPDATE`
	lockDealRow     = `SELECT 1 FROM deal WHERE id = $1 FOR UPDATE`
	lockCompanyRow  = `SELECT 1 FROM company WHERE id = $1 FOR UPDATE`
	lockProjectRow  = `SELECT 1 FROM project WHERE id = $1 FOR UPDATE`
)

func (w dealEvidenceWorld) company(t *testing.T) ids.UUID {
	t.Helper()
	return ids.MustParse(w.e.WsScalar(t, `SELECT company_id::text FROM deal WHERE id = $1`, w.deal.UUID))
}

func TestAFilingChangeLocksTheDealsBeforeTheActivity(t *testing.T) {
	t.Parallel()
	moveTo := func(deal ids.DealID) activities.RelinkActivityInput {
		return activities.RelinkActivityInput{EntityType: "deal", EntityID: deal.UUID, ReplaceExistingOfType: true}
	}
	filed := func(t *testing.T, w dealEvidenceWorld) ids.UUID {
		return w.meeting(t, "kickoff", w.now.AddDate(0, 0, -2), false)
	}
	for name, door := range map[string]struct {
		seed func(t *testing.T, w dealEvidenceWorld) ids.UUID
		// change acts on the activity, which sits on first unless seed left it unfiled.
		change func(first, second dealEvidenceWorld, activity ids.ActivityID) error
		// destination says the deal to find locked is second, not first.
		destination bool
	}{
		"one meeting moved to another deal": {seed: filed, change: func(first, second dealEvidenceWorld, id ids.ActivityID) error {
			_, err := first.e.Activities.RelinkActivity(first.e.Admin(), id, moveTo(second.deal))
			return err
		}},
		"a named set moved to another deal": {seed: filed, change: func(first, second dealEvidenceWorld, id ids.ActivityID) error {
			_, err := first.e.Activities.RelinkActivities(first.e.Admin(), []ids.UUID{id.UUID}, moveTo(second.deal))
			return err
		}},
		"a conversation moved to another deal": {seed: filed, change: func(first, second dealEvidenceWorld, id ids.ActivityID) error {
			_, err := first.e.Activities.RelinkThread(first.e.Admin(), id, moveTo(second.deal))
			return err
		}},
		"a meeting marked not about the deal": {seed: filed, change: func(first, _ dealEvidenceWorld, id ids.ActivityID) error {
			_, err := first.e.Activities.SetDealRelevance(first.e.Admin(), id, first.deal.UUID, "unrelated")
			return err
		}},
		"an automatic filing": {
			seed: func(t *testing.T, w dealEvidenceWorld) ids.UUID { return w.contactMeeting(t, w.now.AddDate(0, 0, -2)) },
			change: func(first, second dealEvidenceWorld, id ids.ActivityID) error {
				system := principal.SystemActing(first.e.Admin(), "system:dealevidence-test")
				return database.WithTx(system, first.e.Pool, func(tx pgx.Tx) error {
					_, err := activities.FileOnDealIfUnfiledTx(system, tx, id, second.deal.UUID, nil, "")
					return err
				})
			},
			destination: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			first := newDealEvidenceWorld(t)
			second := first.secondDeal(t)
			id := ids.From[ids.ActivityKind](door.seed(t, first))
			deal := first.deal
			if door.destination {
				deal = second.deal
			}
			company := first.company(t)
			whileHeld(t, lockActivityRow, id.UUID, func() error { return door.change(first, second, id) }, func(other *pgx.Conn) {
				if !lockedElsewhere(t, other, lockDealRow+" NOWAIT", deal.UUID) {
					t.Error("the change waits for the activity without holding the deal whose clock it moves")
				}
				if !lockedElsewhere(t, other, lockCompanyRow+" NOWAIT", company) {
					t.Error("the change waits for the activity without holding the deal's company")
				}
			})
		})
	}
}

// A project sorts after a deal, so a filing that still waits for the deal
// holds no lock on the project.
func TestAProjectFilingHoldsNoProjectWhileItWaitsForTheDeal(t *testing.T) {
	t.Parallel()
	w := newDealEvidenceWorld(t)
	project := seedProject(w.e.Admin(), t, w.e, "Rollout", w.company(t), &w.e.Rep1).ID
	id := ids.From[ids.ActivityKind](w.meeting(t, "kickoff", w.now.AddDate(0, 0, -2), false))
	whileHeld(t, lockDealRow, w.deal.UUID, func() error {
		_, err := w.e.Activities.RelinkActivity(w.e.Admin(), id, activities.RelinkActivityInput{EntityType: "project", EntityID: project.UUID})
		return err
	}, func(other *pgx.Conn) {
		if lockedElsewhere(t, other, lockProjectRow+" NOWAIT", project.UUID) {
			t.Error("the filing holds the project while it waits for the deal")
		}
	})
}

// The deal's row is locked by then, and a company is locked before its deals.
func TestChangingTheDealsProjectWaitsForNoCompany(t *testing.T) {
	t.Parallel()
	w := newDealEvidenceWorld(t)
	company := w.company(t)
	project := seedProject(w.e.Admin(), t, w.e, "Rollout", company, &w.e.Rep1).ID
	holder, err := FreshOwnerConn(t).Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(context.Background(), `SELECT 1 FROM company WHERE id = $1 FOR NO KEY UPDATE`, company); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(w.e.Admin(), 5*time.Second)
	defer cancel()
	if _, err := w.e.Deals.UpdateDeal(ctx, w.deal, deals.UpdateDealInput{ProjectID: &project}); err != nil {
		t.Errorf("changing the project while the company is locked: %v", err)
	}
	if err := holder.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
}

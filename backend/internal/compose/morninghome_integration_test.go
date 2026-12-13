// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The morning mail reads Home's build of the reader's deals.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// storeStanding computes the stored standing Home reads for the deals, as the
// overnight writer does.
func storeStanding(t *testing.T, e *integration.Env, at time.Time, deals ...ids.UUID) {
	t.Helper()
	perms := integration.AccountRepPerms
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return at })
	seat := func(_ context.Context, _ pgx.Tx, owner ids.UUID) (context.Context, bool, error) {
		return e.As(owner, []ids.UUID{e.Team1}, perms), true, nil
	}
	stored := dealstatus.NewStoredStandings(svc, e.Deals, seat)
	system := principal.SystemActing(e.Admin(), "system:deal-standing")
	if err := database.WithTx(system, e.Pool, func(tx pgx.Tx) error {
		_, err := stored.RecomputeTx(system, tx, deals)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTheMorningMailNamesADealOfHomeLinksItAndMarksItUnchangedTheNextDay(t *testing.T) {
	t.Parallel()
	relay := &countingMailer{}
	b := setupBriefJob(t).withMailer(relay)
	morning := time.Date(2026, 6, 4, 9, 0, 0, 0, time.UTC)
	pipeline, open, _ := integration.DealFixture(t, b.Env)
	deal := b.SeedDeal(t, "Globex Renewal", pipeline, open, &b.Rep1)
	yesterday := morning.Add(-24 * time.Hour)
	title, assignee := "Send the revised Globex quote", ids.From[ids.UserKind](b.Rep1)
	if _, _, err := b.Activities.LogActivity(b.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &title, AssigneeID: &assignee, DueAt: &yesterday, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatal(err)
	}
	storeStanding(t, b.Env, morning.Add(-time.Hour), deal)

	b.now = morning
	if err := b.run(t); err != nil {
		t.Fatal(err)
	}
	if relay.count() != 1 {
		t.Fatalf("the morning was mailed %d times, want once", relay.count())
	}
	first := relay.bodies[0]
	for _, want := range []string{"Globex Renewal", "Deals that need you today", "/#/home?deal=" + deal.String()} {
		if !strings.Contains(first, want) {
			t.Errorf("the first mail does not carry %q:\n%s", want, first)
		}
	}
	if strings.Contains(first, "Unchanged since the last email") {
		t.Error("the first mail marked its only advice as unchanged")
	}

	b.now = morning.Add(24 * time.Hour)
	if err := b.run(t); err != nil {
		t.Fatal(err)
	}
	if relay.count() != 2 {
		t.Fatalf("two mornings were mailed %d times, want twice", relay.count())
	}
	if !strings.Contains(relay.bodies[1], "Unchanged since the last email") {
		t.Errorf("the second mail presents the same advice as news:\n%s", relay.bodies[1])
	}
	if err := b.run(t); err != nil || relay.count() != 2 {
		t.Fatalf("a second run of the same morning mailed again: %d sends, err %v", relay.count(), err)
	}
}

// seedActNowDeal makes a deal of Rep1 with an overdue task, so it reads Act now
// on every morning, and stores its standing.
func seedActNowDeal(t *testing.T, b *briefJobEnv, morning time.Time) ids.UUID {
	t.Helper()
	pipeline, open, _ := integration.DealFixture(t, b.Env)
	deal := b.SeedDeal(t, "Globex Renewal", pipeline, open, &b.Rep1)
	due, title, assignee := morning.Add(-24*time.Hour), "Send the revised Globex quote", ids.From[ids.UserKind](b.Rep1)
	if _, _, err := b.Activities.LogActivity(b.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &title, AssigneeID: &assignee, DueAt: &due, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatal(err)
	}
	storeStanding(t, b.Env, morning.Add(-time.Hour), deal)
	return deal
}

func TestAClaimedMailThatNeverReachedTheRelayIsNotTheLastEmail(t *testing.T) {
	t.Parallel()
	relay := &countingMailer{fail: errRelayRefused}
	b := setupBriefJob(t).withMailer(relay)
	morning := time.Date(2026, 6, 4, 9, 0, 0, 0, time.UTC)
	seedActNowDeal(t, b, morning)
	b.now = morning
	if err := b.run(t); err != nil {
		t.Fatal(err)
	}
	// A crash before the relay leaves a claim with no recorded error.
	if _, err := integration.OwnerConn(t).Exec(context.Background(), `UPDATE brief_run SET mail_error = NULL`); err != nil {
		t.Fatal(err)
	}
	relay.fail = nil
	b.now = morning.Add(24 * time.Hour)
	if err := b.run(t); err != nil {
		t.Fatal(err)
	}
	last := relay.bodies[len(relay.bodies)-1]
	if !strings.Contains(last, "Globex Renewal") {
		t.Fatalf("the second morning did not name the deal:\n%s", last)
	}
	if strings.Contains(last, "Unchanged since the last email") {
		t.Error("a claim that never reached the relay counted as the last email")
	}
}

func TestADealThatChangedOwnerBeforeTheReservationIsNotMailed(t *testing.T) {
	t.Parallel()
	relay := &countingMailer{}
	b := setupBriefJob(t).withMailer(relay)
	morning := time.Date(2026, 6, 4, 9, 0, 0, 0, time.UTC)
	deal := seedActNowDeal(t, b, morning)
	b.now = morning
	ctx := b.As(b.Rep1, []ids.UUID{b.Team1}, integration.AdminPerms)
	candidate, ready, err := b.worker.prepareMorningMail(ctx, morning)
	if err != nil || !ready || !strings.Contains(candidate.body.Text, "Globex Renewal") {
		t.Fatalf("the first read did not name the deal (ready %v, err %v)", ready, err)
	}
	b.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, deal, b.Rep2)
	b.worker.sendMorning(ctx, candidate, morning)
	for _, body := range relay.bodies {
		if strings.Contains(body, "Globex Renewal") {
			t.Errorf("the former owner was mailed a deal that moved to a colleague:\n%s", body)
		}
	}
}

func TestADealWhoseStandingChangedBeforeTheReservationRefusesIt(t *testing.T) {
	t.Parallel()
	b := setupBriefJob(t).withMailer(&countingMailer{})
	morning := time.Date(2026, 6, 4, 9, 0, 0, 0, time.UTC)
	deal := seedActNowDeal(t, b, morning)
	b.now = morning
	ctx := b.As(b.Rep1, []ids.UUID{b.Team1}, integration.AdminPerms)
	candidate, ready, err := b.worker.prepareMorningMail(ctx, morning)
	if err != nil || !ready {
		t.Fatalf("the morning was not ready: %v", err)
	}
	b.WsExec(t, `UPDATE deal SET standing = jsonb_set(standing, '{moved}', 'true') WHERE id = $1`, deal)
	if _, _, _, err := b.worker.claimMorningMail(ctx, candidate, morning); !errors.Is(err, errSendBasisChanged) {
		t.Fatalf("a moved standing did not refuse the reservation: %v", err)
	}
}

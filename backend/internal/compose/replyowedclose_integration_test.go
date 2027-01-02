// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const unanswered = "open unanswered_request 475000"

// asksLongAgo is a buyer's request on the silent deal, long past the waiting horizon.
func (c *closeLostEnv) asksLongAgo(t *testing.T) ids.UUID {
	t.Helper()
	return c.asksUs(t, c.silent, c.Rep1, c.now.AddDate(0, 0, -150), true)
}

// answersIt is the seat's reply on the request's own thread, ten days later.
func (c *closeLostEnv) answersIt(t *testing.T, request ids.UUID) {
	t.Helper()
	var seat string
	if err := integration.OwnerConn(t).QueryRow(t.Context(), `SELECT email FROM app_user WHERE id = $1`, c.Rep1).
		Scan(&seat); err != nil {
		t.Fatal(err)
	}
	subject, outbound, at := "Re: the proposal", "outbound", c.now.AddDate(0, 0, -140)
	if _, _, err := c.Activities.LogActivity(c.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &outbound, OccurredAt: &at, Source: "manual",
		EmailFrom: seat, EmailTo: []string{"someone@customer.test"},
		ThreadKey: c.WsScalar(t, `SELECT thread_key FROM activity WHERE id = $1`, request),
		Links:     []activities.ActivityLinkInput{{EntityType: "deal", EntityID: c.silent}},
	}); err != nil {
		t.Fatal(err)
	}
}

func (c *closeLostEnv) wantStatus(t *testing.T, want deals.DealStatus) {
	t.Helper()
	c.run(t)
	if got := c.status(t, c.silent); got != string(want) {
		t.Errorf("deal = %s, want %s", got, want)
	}
}

func TestADealWithAnOldUnansweredBuyerRequestIsNotClosedAsSilent(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	c.asksLongAgo(t)

	c.wantStatus(t, deals.DealOpen)
	if got := closingWhy(c.review(c.owner(t), t, c.silent)); got != string(closeUnanswered) {
		t.Errorf("the card says %q, want %q", got, closeUnanswered)
	}
	c.check(t)
	c.check(t)
	if got := c.decision(t, c.silent); got != unanswered {
		t.Errorf("decision = %q, want %q", got, unanswered)
	}
	if n := c.WsCount(t, `SELECT count(*) FROM assurance_exception WHERE type = 'deal_undecided' AND subject_id = $1`, c.silent); n != 1 {
		t.Errorf("decisions = %d after two runs, want 1", n)
	}
}

func TestAnAnsweredOldRequestNoLongerHoldsTheClose(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	c.answersIt(t, c.asksLongAgo(t))

	c.wantStatus(t, deals.DealLost)
}

func TestADismissedOldRequestNoLongerHoldsTheClose(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	request := c.asksLongAgo(t)
	if err := activities.NewStore(c.DB()).SetThreadNotSales(c.Admin(), ids.From[ids.ActivityKind](request)); err != nil {
		t.Fatal(err)
	}

	c.wantStatus(t, deals.DealLost)
}

func TestARefusalAfterAnUnansweredRequestStillCloses(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	c.asksLongAgo(t)
	c.refuses(t, c.silent, c.now.Add(-100*24*time.Hour))

	c.wantStatus(t, deals.DealLost)
}

func TestAPrivateUnansweredRequestHoldsTheCloseWithoutADayCount(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	c.writesPrivately(t, c.now.AddDate(0, 0, -150))

	c.wantStatus(t, deals.DealOpen)
	c.check(t)
	observed := c.WsScalar(t, `SELECT observed::text FROM assurance_exception
		WHERE type = 'deal_undecided' AND subject_id = $1`, c.silent)
	if observed != `{"reason": "unanswered_request"}` {
		t.Errorf("observed = %s, want the reason alone", observed)
	}
}

// The control: the same writers, ten days old, are read as a reply owed.
func TestTheSameRequestTenDaysOldIsReadAsOwed(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	c.asksUs(t, c.silent, c.Rep1, c.now.AddDate(0, 0, -10), true)

	var owed map[string]bool
	if err := InstallationDB(c.Pool).Tx(c.Admin(), func(tx pgx.Tx) (err error) {
		owed, err = repliesOwed(c.Admin(), tx, c.now, []string{c.silent.String()})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !owed[c.silent.String()] {
		t.Errorf("owed = %v, want the ten day old request owed", owed)
	}
}

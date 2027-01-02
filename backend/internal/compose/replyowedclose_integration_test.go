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
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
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

// A request only its participants can read keeps the deal open, and nobody
// outside them is told that there is one.
func TestAPrivateRequestHoldsTheCloseAndIsNotSpokenOf(t *testing.T) {
	t.Parallel()
	for name, daysAgo := range map[string]int{"past the waiting horizon": 150, "current": 10} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := setupCloseLost(t)
			// To a colleague, so the deal's owner is outside the audience.
			mail := c.asksUs(t, c.silent, c.Rep2, c.now.AddDate(0, 0, -daysAgo), true)
			c.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, mail)
			c.run(t)
			c.check(t)

			if got := c.status(t, c.silent); got != string(deals.DealOpen) {
				t.Errorf("deal = %s, want open", got)
			}
			card := c.review(c.owner(t), t, c.silent).Closing
			if card == nil || string(card.Why) != string(closeSilenceTooShort) || card.NextOn != nil || card.Meeting != nil {
				t.Errorf("the owner's card = %+v, want only that the silence is too short", card)
			}
			if got := c.decision(t, c.silent); got != "none" {
				t.Errorf("decision = %q, want none", got)
			}
		})
	}
}

func TestARequestSentToTwoColleaguesHoldsTheClose(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	request := c.asksLongAgo(t)
	c.WsExec(t, `INSERT INTO activity_participant (activity_id, address, address_domain_folded, role)
		SELECT $1, email, split_part(email, '@', 2), 'to' FROM app_user WHERE id = $2`, request, c.Rep2)
	c.WsExec(t, `UPDATE activity_participant SET role = 'to' WHERE activity_id = $1 AND user_id = $2`, request, c.Rep2)

	c.wantStatus(t, deals.DealOpen)
	c.check(t)
	if got := c.WsScalar(t, `SELECT observed ->> 'reason' FROM assurance_exception
		WHERE type = 'deal_undecided' AND subject_id = $1`, c.silent); got != "unanswered_request" {
		t.Errorf("reason = %q, want unanswered_request", got)
	}
}

func TestARequestMarkedUnrelatedToTheDealDoesNotHoldIt(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	request := c.asksLongAgo(t)
	c.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`,
		request, c.supported)
	if _, err := activities.NewStore(c.DB()).SetDealRelevance(c.Admin(), ids.From[ids.ActivityKind](request),
		c.silent, relstrength.DealUnrelated); err != nil {
		t.Fatal(err)
	}

	c.wantStatus(t, deals.DealLost)
	c.check(t)
	if got := c.decision(t, c.silent); got != "none" {
		t.Errorf("decision = %q, want none", got)
	}
}

// The control: the same writers, ten days old, are read as a reply owed.
func TestTheSameRequestTenDaysOldIsReadAsOwed(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	c.asksUs(t, c.silent, c.Rep1, c.now.AddDate(0, 0, -10), true)

	var owed map[string]buyerRequests
	if err := InstallationDB(c.Pool).Tx(c.Admin(), func(tx pgx.Tx) (err error) {
		owed, err = repliesOwed(c.Admin(), tx, c.now, []string{c.silent.String()})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if owed[c.silent.String()].newest.IsZero() {
		t.Errorf("owed = %v, want the ten day old request owed", owed)
	}
}

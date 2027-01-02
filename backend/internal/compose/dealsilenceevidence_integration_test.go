// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// What ends a deal's silence: the customer's mail whoever may read it, and a
// meeting recorded as held on the deal. Only the date of a private mail counts.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// silentDaysOf is the silence the input check and the silent close each read on
// the deal.
func (c *closeLostEnv) silentDaysOf(t *testing.T, deal ids.UUID) (check, closing int) {
	t.Helper()
	err := database.WithTx(c.Admin(), c.Pool, func(tx pgx.Tx) error {
		ctx := c.Admin()
		zone, err := installationZoneTx(ctx, tx)
		if err != nil {
			return err
		}
		subjects, err := assuranceSubjects(ctx, tx, c.now, AssuranceCoverage(ctx, tx, c.now), []ids.UUID{deal})
		if err != nil {
			return err
		}
		facts, err := closeFactsFor(ctx, tx, c.now, subjects)
		if err != nil {
			return err
		}
		if len(subjects) != 1 {
			t.Fatalf("read %d subjects for one deal", len(subjects))
		}
		found := facts[subjects[0].DealID]
		check = subjects[0].Viability.SilentDays
		closing = daysSince(found.anyProgressAt, found.anyProgressDateOnly, c.now, zone)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return check, closing
}

const privateSubject = "Confidential budget for the board"

// writesPrivately is a mail from the buyer on the deal that only its
// participants may read.
func (c *closeLostEnv) writesPrivately(t *testing.T, at time.Time) ids.UUID {
	t.Helper()
	mail := c.asksUs(t, c.silent, c.Rep1, at, true)
	c.WsExec(t, `UPDATE activity SET audience = 'participants', subject = $2, body = $2 WHERE id = $1`, mail, privateSubject)
	return mail
}

func TestPrivateCustomerMailEndsTheSilenceByItsDateAlone(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	c.writesPrivately(t, c.now.AddDate(0, 0, -3))

	check, closing := c.silentDaysOf(t, c.silent)
	if check != 3 || closing != 3 {
		t.Fatalf("the check reads %d silent days and the close %d, want 3 on both", check, closing)
	}
	c.check(t)
	if outcome, reasons := c.receiptOf(t, c.silent); hasReason(reasons, "customer_silent") {
		t.Fatalf("the deal reads %s:%s after the customer wrote", outcome, reasons)
	}

	var subjects []assurance.Subject
	if err := database.WithTx(c.Admin(), c.Pool, func(tx pgx.Tx) error {
		var err error
		subjects, err = AssuranceSubjects(context.Background(), tx, c.now, AssuranceCoverage(c.Admin(), tx, c.now))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	stranger := c.As(c.Rep2, []ids.UUID{c.Team1}, integration.AdminPerms)
	deal, err := c.Deals.GetDeal(stranger, ids.From[ids.DealKind](c.silent), 0)
	if err != nil {
		t.Fatal(err)
	}
	for name, answer := range map[string]any{"the check": subjects, "the deal": deal} {
		raw, err := json.Marshal(answer)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), privateSubject) || strings.Contains(string(raw), c.buyer.String()) {
			t.Errorf("%s discloses the private mail: %s", name, raw)
		}
	}
}

func TestMailNobodyMayCountLeavesTheSilence(t *testing.T) {
	t.Parallel()
	for name, mark := range map[string]string{
		"hidden":              `UPDATE activity SET hidden_at = now() WHERE id = $1`,
		"restricted":          "",
		"personal":            `UPDATE activity SET audience_reason = 'personal' WHERE id = $1`,
		"not about this deal": `UPDATE activity_link SET deal_relevance = 'unrelated', relevance_source = 'human' WHERE activity_id = $1 AND deal_id IS NOT NULL`,
		"sent by us":          `UPDATE activity SET direction = 'outbound' WHERE id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := setupCloseLost(t)
			mail := c.writesPrivately(t, c.now.AddDate(0, 0, -3))
			if mark == "" {
				restrict(t, c.Env, mail)
			} else {
				c.WsExec(t, mark, mail)
			}
			if check, _ := c.silentDaysOf(t, c.silent); check != 196 {
				t.Fatalf("the check reads %d silent days, want the 196 before the mail", check)
			}
		})
	}
}

func TestAMeetingHeldOnTheDealAloneEndsTheSilence(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		status     string
		colleagues int
		outsider   bool
		want       int
	}{
		"held with nobody named":              {"held", 0, false, 2},
		"held by one colleague":               {"held", 1, false, 2},
		"held by colleagues with an outsider": {"held", 2, true, 2},
		"held among colleagues":               {"held", 2, false, 196},
		"canceled":                            {"canceled", 0, false, 196},
		"never reported":                      {"", 0, false, 196},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := setupCloseLost(t)
			subject, at := "Workshop", c.now.AddDate(0, 0, -2)
			in := activities.LogActivityInput{
				Kind: "meeting", Subject: &subject, OccurredAt: &at, Source: "manual",
				Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: c.silent}},
			}
			if tc.status != "" {
				in.MeetingStatus = &tc.status
			}
			meeting, _, err := c.Activities.LogActivity(c.Admin(), in)
			if err != nil {
				t.Fatal(err)
			}
			c.WsExec(t, `DELETE FROM activity_participant WHERE activity_id = $1`, ids.UUID(meeting.Id))
			for _, colleague := range []ids.UUID{c.Rep1, c.Rep2}[:tc.colleagues] {
				c.WsExec(t, `INSERT INTO activity_participant (activity_id, role, user_id) VALUES ($1, 'attendee', $2)`, ids.UUID(meeting.Id), colleague)
			}
			if tc.outsider {
				c.WsExec(t, `INSERT INTO activity_participant (activity_id, role, address) VALUES ($1, 'attendee', 'guest@buyer.test')`, ids.UUID(meeting.Id))
			}
			check, closing := c.silentDaysOf(t, c.silent)
			if check != tc.want || closing != tc.want {
				t.Fatalf("the check reads %d silent days and the close %d, want %d on both", check, closing, tc.want)
			}
		})
	}
}

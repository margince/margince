// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// What a colleague's question counts and quotes, and what an answer that names no
// customer is told.

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAColleagueWhoAnswersWithNothingUsableIsToldEachTimeUpToThreeTimesAndNothingIsFiled(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		a := c.forward("f1", "price?")
		c.settle(a)
		c.sweep()
		unusable := &connector.ChatSharedContact{DisplayName: "No Account"}
		for i, answer := range []struct {
			body string
			card *connector.ChatSharedContact
		}{{"thanks", nil}, {"[contacts]", unusable}, {"ok", nil}, {"fine", nil}} {
			if err := c.reply(fmt.Sprintf("u%d", i), c.n.askID(1), answer.body, answer.card); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
				t.Fatalf("answer %d = %v, want it consumed", i, err)
			}
			c.sweep()
		}
		c.requireSent(c.n.question(1, "price?"), c.n.hint(), c.n.hint(), c.n.hint())
		if !c.held(a) {
			t.Fatal("the forward was filed on a guess")
		}
		c.requireNoColleagueContact()
		if n := wsCount(t, c.e, `SELECT count(*) FROM activity WHERE kind = 'message'`); n != 1 {
			t.Fatalf("History holds %d messages, want the one forward", n)
		}
	})
}

func TestEveryAnswerThatNamesAColleagueIsToldItFiledNothingAndNothingIsFiled(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		other := newClarifyOther(t, c)
		a := c.forward("f1", "price?")
		c.settle(a)
		c.sweep()
		own := &connector.ChatSharedContact{DisplayName: "Rep", UserID: c.n.colleague, Phones: []string{c.n.colleague}}
		answers := []struct {
			name string
			body string
			card *connector.ChatSharedContact
		}{{"own card", "[contacts]", own}, {"another colleague's card", "[contacts]", c.n.card}}
		if c.n.provider == "whatsapp" {
			answers = append(answers, struct {
				name string
				body string
				card *connector.ChatSharedContact
			}{"a colleague's number", "+" + c.n.colleague, nil})
		}
		for i, answer := range answers {
			if err := c.reply(fmt.Sprintf("c%d", i), c.n.askID(1), answer.body, answer.card); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
				t.Fatalf("%s: filing the answer = %v, want it consumed", answer.name, err)
			}
			c.sweep()
		}
		want := []string{c.n.question(1, "price?")}
		for range answers {
			want = append(want, c.n.hint())
		}
		c.requireSent(want...)
		if !c.held(a) {
			t.Fatal("the forward was filed on a colleague")
		}
		c.requireNoColleagueContact()
		if n := wsCount(t, c.e, `SELECT count(*) FROM contact_channel_identity WHERE channel_user_id = $1`, other); n != 0 {
			t.Fatalf("another colleague got %d channel identities, want none", n)
		}
	})
}

// A provider may deliver one reply twice. Its receipt keeps the second delivery
// from spending a reminder that a later reply is owed.
func TestAReplyDeliveredTwiceSpendsOneReminder(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		a := c.forward("f1", "price?")
		c.settle(a)
		c.sweep()
		for _, id := range []string{"u1", "u1", "u2"} {
			if err := c.reply(id, c.n.askID(1), "thanks", nil); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
				t.Fatalf("reply %s = %v, want it consumed", id, err)
			}
			c.sweep()
		}
		c.requireSent(c.n.question(1, "price?"), c.n.hint(), c.n.hint())
		if n := wsCount(t, c.e, `SELECT ask_hint_count FROM raw_capture r JOIN activity a ON a.raw_capture_id = r.id WHERE a.id = $1`, a); n != 2 {
			t.Fatalf("the set has %d reminders counted, want 2", n)
		}
	})
}

// A forward filed by hand after the sweep read its batch is not asked about. The
// question counts and quotes only what its claim still held.
func TestTheQuestionCountsAndQuotesOnlyTheForwardsItsClaimHeld(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		filed := c.asked("f0")
		c.used("r0", c.n.askID(1), "[contacts]", c.n.card)
		first, second, third := c.forward("f1", "first"), c.forward("f2", "second"), c.forward("f3", "third")
		c.settle(first, second, third)
		var due []capturemod.ClarifyBatch
		inTx(t, c, func(tx pgx.Tx) (err error) {
			if _, err = capturemod.FormClarifyBatchesTx(context.Background(), tx); err != nil {
				return err
			}
			due, err = capturemod.DueClarifyBatchesTx(context.Background(), tx)
			return err
		})
		if len(due) != 1 {
			t.Fatalf("%d batches due, want the one set", len(due))
		}
		wsExec(t, c.e, `INSERT INTO activity_link (activity_id, entity_type, contact_id)
			SELECT $1, 'contact', contact_id FROM activity_link WHERE activity_id = $2`, first, filed)
		var claimed capturemod.ClaimedBatch
		inTx(t, c, func(tx pgx.Tx) (err error) {
			claimed, err = capturemod.ClaimClarifyBatchTx(context.Background(), tx, due[0].ID)
			return err
		})
		if claimed != (capturemod.ClaimedBatch{Count: 2, First: "second"}) {
			t.Fatalf("claimed %+v, want the 2 forwards still held, starting with the second", claimed)
		}
		inTx(t, c, func(tx pgx.Tx) (err error) {
			claimed, err = capturemod.ClaimClarifyBatchTx(context.Background(), tx, due[0].ID)
			return err
		})
		if claimed.Count != 0 {
			t.Fatalf("a second claim got %d forwards, want none", claimed.Count)
		}
	})
}

func inTx(t *testing.T, c *clarifyCase, run func(tx pgx.Tx) error) {
	t.Helper()
	if err := database.WithTx(c.ctx, c.e.Pool, run); err != nil {
		t.Fatal(err)
	}
}

// newClarifyOther confirms the customer card's account as a second colleague's.
func newClarifyOther(t *testing.T, c *clarifyCase) string {
	t.Helper()
	extra := ""
	if c.n.provider == "zalo_oa" {
		extra = ", chat_zalo_oa_id = '88'"
	}
	wsExec(t, c.e, `UPDATE app_user SET `+c.n.verify+` = $2, `+c.n.verifiedAt+` = now()`+extra+` WHERE id = $1`, c.e.Rep3, c.n.customerID)
	return c.n.customerID
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// What a colleague is told when their answer to a question names no customer.

import (
	"errors"
	"fmt"
	"testing"

	capturemod "github.com/margince/margince/backend/internal/modules/capture"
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

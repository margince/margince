// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAReplyDeliveredTwiceAnswersOnlyTheQuestionItFirstAnswered(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		c.used("r2", choose, "1", nil)
		if !c.linkedTo(a, known) {
			t.Fatal("the pick did not file the set")
		}
		c.sweep()
		wsExec(t, c.e, `DELETE FROM contact_channel_identity WHERE channel_user_id = $1`, c.n.customerID)
		b := c.asked("f2")
		c.namedBy("r3")
		sent := len(c.n.provider2.messages())
		c.used("r2", choose, "1", nil)
		c.sweep()
		if !c.held(b) || len(c.n.provider2.messages()) != sent {
			t.Fatal("the redelivered reply answered the next question")
		}
	}, "whatsapp", "telegram")
}

func TestAReplyToAQuestionWhoseListWasReplacedIsAskedAgainWithTheCurrentList(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		first := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		left := c.namesake("Buyer", c.e.Rep1, "workspace", 48*time.Hour)
		third := c.namesake("CFO", c.e.Rep1, "workspace", 72*time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		wsExec(t, c.e, `UPDATE contact SET archived_at = now() WHERE id = $1`, first)
		c.used("r2", choose, "1", nil)
		c.sweep()
		rechoose := c.n.askID(len(c.n.provider2.messages()))
		c.used("r3", choose, "2", nil)
		if c.linkedTo(a, third) || !c.held(a) {
			t.Fatal("a number from the replaced list filed the set")
		}
		c.sweep()
		if c.n.askID(len(c.n.provider2.messages())) == rechoose {
			t.Fatal("the reply to the replaced list was not asked again")
		}
		c.used("r4", rechoose, "1", nil)
		if !c.linkedTo(a, left) {
			t.Fatal("a pick from the current list did not file the set")
		}
	}, "whatsapp", "telegram")
}

func TestAReplyToASettledQuestionIsToldSoAndLeavesTheNextQuestionWaiting(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		c.namesake("Buyer", c.e.Rep1, "workspace", 48*time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		c.used("r2", choose, "NEW", nil)
		if c.held(a) {
			t.Fatal("NEW did not file the set")
		}
		c.sweep()
		wsExec(t, c.e, `DELETE FROM contact_channel_identity WHERE channel_user_id = $1`, c.n.customerID)
		b := c.asked("f2")
		c.namedBy("r3")
		sent := len(c.n.provider2.messages())
		c.used("r4", choose, "2", nil)
		if !c.held(b) {
			t.Fatal("a reply to the settled question filed the next set")
		}
		c.sweep()
		if len(c.n.provider2.messages()) != sent+1 || !strings.HasPrefix(c.lastSent(), "This was already filed") {
			t.Fatalf("after a reply to the settled question = %q, want it told the set was filed", c.lastSent())
		}
	}, "whatsapp", "telegram")
}

func TestAnUnquotedNumberWithTwoSetsWaitingForAChoiceFilesNeitherAndListsThem(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		b := c.asked("f2")
		c.namedBy("r2")
		c.used("r3", "", "1", nil)
		if !c.held(a) || !c.held(b) {
			t.Fatal("an unquoted number filed one of two sets waiting for a choice")
		}
		c.sweep()
		if !strings.HasPrefix(c.lastSent(), "Several sets of forwarded messages are waiting") {
			t.Fatalf("after an unquoted number = %q, want the list of the waiting sets", c.lastSent())
		}
		c.used("r4", choose, "1", nil)
		if c.held(a) || !c.held(b) {
			t.Fatal("the quoted number did not file its own set alone")
		}
	}, "whatsapp", "telegram")
}

func TestTwoChoiceQuestionsThatReadTheSameGoOutApartAndAReplyFilesOnlyItsOwnSet(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		b := c.asked("f2")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.used("r2", c.n.askID(2), "[contacts]", c.n.card)
		c.sweep()
		if n := len(c.n.provider2.messages()); n != 4 {
			t.Fatalf("messages sent = %d, want both questions and one choice question for each set", n)
		}
		quoted := c.n.askID(3)
		mine, other := a, b
		if c.asksAbout(quoted, b) {
			mine, other = b, a
		}
		if !c.asksAbout(quoted, mine) {
			t.Fatalf("the choice question %s names neither set", quoted)
		}
		c.used("r3", quoted, "1", nil)
		if c.held(mine) || !c.held(other) {
			t.Fatal("a reply to one choice question did not file exactly the set it asks about")
		}
	}, "whatsapp", "telegram")
}

func TestANumberQuotingAnotherSetsQuestionLeavesTheWaitingChoiceAlone(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		b := c.asked("f2")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.used("r2", c.n.askID(2), "1", nil)
		if !c.held(a) || !c.held(b) {
			t.Fatal("a number quoting one set's question filed a set")
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM raw_capture r JOIN activity x ON x.raw_capture_id = r.id
			WHERE x.id = $1 AND r.ask_choice_user IS NOT NULL AND r.ask_choice_retold_at IS NULL`, a); n != 1 {
			t.Fatal("a number quoting another set's question used up the waiting choice")
		}
	}, "whatsapp", "telegram")
}

func TestANumberQuotingTheSetsFirstQuestionAnswersItsChoice(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.used("r2", c.n.askID(1), "1", nil)
		if !c.linkedTo(a, known) {
			t.Fatal("a number quoting the set's first question did not answer its choice")
		}
	}, "whatsapp", "telegram")
}

func TestOnZaloANumberQuotingTheSetsFirstQuestionIsNoChoice(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.used("r2", c.n.askID(1), "1", nil)
		if !c.held(a) || c.linkedTo(a, known) {
			t.Fatal("on Zalo a number quoting the first question answered the contact choice")
		}
	}, "zalo")
}

func TestAnErasedCustomerIsNeverKeptOnAForwardAsTheOneToChooseFor(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		c.eraseTheCustomer()
		c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.assertNoErasedChoiceKept()
	}, "whatsapp")
}

func TestACustomerErasedWhileTheNamesakesAreReadIsNeverKeptForAChoice(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		alike := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		c.asked("f1")
		sink, ok := c.sink.(*capturemod.Sink)
		if !ok {
			t.Fatalf("the clarify case's sink is %T, want the capture sink", c.sink)
		}
		c.sink = sink.WithContactChoices(choicesErasedMidRead{c: c, alike: alike})
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.assertNoErasedChoiceKept()
	}, "whatsapp")
}

// choicesErasedMidRead erases the customer after reading their namesakes, as an
// erasure that commits between the read and the write of the choice.
type choicesErasedMidRead struct {
	c     *clarifyCase
	alike ids.UUID
}

func (r choicesErasedMidRead) Namesakes(context.Context, ids.UUID, connector.ChannelIdentity, string, int) ([]ids.UUID, error) {
	r.c.eraseTheCustomer()
	return []ids.UUID{r.alike}, nil
}

func (choicesErasedMidRead) Chosen(_ context.Context, _, contact ids.UUID) (ids.UUID, bool, error) {
	return contact, true, nil
}

// asksAbout says the sent notice message asks about forward's set.
func (c *clarifyCase) asksAbout(message string, forward ids.UUID) bool {
	c.t.Helper()
	return wsCount(c.t, c.e, `SELECT count(*) FROM capture_chat_notice WHERE message_id = $1 AND activity_id = $2`, message, forward) == 1
}

// eraseTheCustomer erases a contact that holds the customer's account, which
// suppresses the account.
func (c *clarifyCase) eraseTheCustomer() {
	c.t.Helper()
	gone := c.e.SeedID(c.t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Former Customer', 'manual', 'human:x')`)
	wsExec(c.t, c.e, `INSERT INTO contact_channel_identity (contact_id, provider, channel_user_id, source, captured_by)
		VALUES ($1, $2, $3, 'manual', 'human:x')`, gone, c.n.provider, c.n.customerID)
	if err := compose.ComposedEraser(c.e.Pool, blobstore.NewMemory()).EraseContact(erasureCtx(c.e), gone, "subject request"); err != nil {
		c.t.Fatalf("erasing the contact: %v", err)
	}
}

func (c *clarifyCase) assertNoErasedChoiceKept() {
	c.t.Helper()
	if n := wsCount(c.t, c.e, `SELECT count(*) FROM raw_capture WHERE ask_choice_user IS NOT NULL OR ask_choice_name IS NOT NULL`); n != 0 {
		c.t.Fatal("a forward kept the erased customer's account and name for a choice")
	}
	if c.lastSent() == oneAnnaWeber {
		c.t.Fatal("the colleague was asked to choose a contact for an erased customer")
	}
}

func TestErasingTheContactThatGotTheAccountClearsItFromAForwardWaitingForAChoice(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		c.namedBy("r1")
		wsExec(t, c.e, `INSERT INTO contact_channel_identity (contact_id, provider, channel_user_id, source, captured_by)
			VALUES ($1, $2, $3, 'manual', 'human:x')`, known, c.n.provider, c.n.customerID)
		if err := compose.ComposedEraser(c.e.Pool, blobstore.NewMemory()).EraseContact(erasureCtx(c.e), known, "subject request"); err != nil {
			t.Fatalf("erasing the contact: %v", err)
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM raw_capture WHERE ask_choice_user IS NOT NULL OR ask_choice_name IS NOT NULL`); n != 0 {
			t.Fatal("the held forward kept the erased account and name")
		}
		if !c.held(a) {
			t.Fatal("the colleague's forward was erased with the contact")
		}
	}, "whatsapp")
}

func TestErasingACustomerClearsOnlyTheChoicesOfTheirOwnAccount(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		network, scope string
		kept           int
	}{
		"the same official account":      {"zalo", "88", 0},
		"another official account":       {"zalo", "99", 1},
		"a Zalo ID with no scope":        {"zalo", "", 0},
		"the same business account":      {"whatsapp", "waba-1", 0},
		"another business account":       {"whatsapp", "waba-2", 1},
		"a WhatsApp phone with no scope": {"whatsapp", "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
				c.asColleagueWhoMayReadContacts()
				c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
				c.asked("f1")
				c.namedBy("r1")
				gone := c.e.SeedID(t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Former Customer', 'manual', 'human:x')`)
				wsExec(t, c.e, `INSERT INTO contact_channel_identity (contact_id, provider, channel_user_id, account_scope, source, captured_by)
					VALUES ($1, $2, $3, $4, 'manual', 'human:x')`, gone, c.n.provider, c.n.customerID, tc.scope)
				if err := compose.ComposedEraser(c.e.Pool, blobstore.NewMemory()).EraseContact(erasureCtx(c.e), gone, "subject request"); err != nil {
					t.Fatalf("erasing the contact: %v", err)
				}
				if n := wsCount(t, c.e, `SELECT count(*) FROM raw_capture WHERE ask_choice_user IS NOT NULL`); n != tc.kept {
					t.Fatalf("forwards still waiting for their contact = %d, want %d", n, tc.kept)
				}
			}, tc.network)
		})
	}
}

func TestAChoiceQuestionTheNetworkRefusedForNowIsSentAgain(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		c.asked("f1")
		refusing := true
		c.n.provider2.fail = func(int) (int, string) {
			if refusing {
				return http.StatusTooManyRequests, `{"error":{"code":130429,"message":"rate limit"}}`
			}
			return 0, ""
		}
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		if n := len(c.n.provider2.messages()); n != 1 {
			t.Fatalf("messages delivered = %d, want only the first question", n)
		}
		refusing = false
		wsExec(t, c.e, `UPDATE capture_chat_notice SET send_next_at = now() - interval '1 second' WHERE send_next_at IS NOT NULL`)
		c.sweep()
		if c.lastSent() != oneAnnaWeber {
			t.Fatalf("after the network recovered = %q, want the choice question", c.lastSent())
		}
	}, "whatsapp")
}

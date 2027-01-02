// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/chatclarify"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/tracesweep"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// namesake seeds a contact named like the customer the colleague will name.
// visibility 'owner' with another owner hides it from the colleague.
func (c *clarifyCase) namesake(title string, owner ids.UUID, visibility string, activeAgo time.Duration) ids.UUID {
	c.t.Helper()
	return c.e.SeedID(c.t, `INSERT INTO contact (id, full_name, title, owner_id, visibility, last_activity_at, source, captured_by)
		VALUES ($1, 'Anna Weber', NULLIF($2, ''), $3, $4, now() - $5::interval, 'manual', 'human:x')`, title, owner, visibility, activeAgo.String())
}

// asColleagueWhoMayReadContacts gives the colleague the seeded rep role, so the
// contacts they may see are the ones the question lists.
func (c *clarifyCase) asColleagueWhoMayReadContacts() *clarifyCase {
	c.e.GrantRole(c.t, c.e.Rep1, "rep")
	return c
}

// namedBy answers the batch's question with the customer's card and sends the
// question that follows, returning the id the colleague quotes to answer it.
func (c *clarifyCase) namedBy(answerID string) string {
	c.t.Helper()
	c.used(answerID, c.n.askID(len(c.n.provider2.messages())), "[contacts]", c.n.card)
	c.sweep()
	return c.n.askID(len(c.n.provider2.messages()))
}

func (c *clarifyCase) lastSent() string {
	c.t.Helper()
	sent := c.n.provider2.messages()
	if len(sent) == 0 {
		c.t.Fatal("nothing was sent to the colleague")
	}
	return sent[len(sent)-1].text
}

// customerContact is the contact the customer's account is bound to, zero when none.
func (c *clarifyCase) customerContact() ids.UUID {
	c.t.Helper()
	if wsCount(c.t, c.e, `SELECT count(*) FROM contact_channel_identity WHERE provider = $1 AND channel_user_id = $2`, c.n.provider, c.n.customerID) != 1 {
		return ids.UUID{}
	}
	return ids.MustParse(wsScalar(c.t, c.e, `SELECT contact_id::text FROM contact_channel_identity WHERE provider = $1 AND channel_user_id = $2`, c.n.provider, c.n.customerID))
}

func (c *clarifyCase) linkedTo(a, contact ids.UUID) bool {
	c.t.Helper()
	return wsCount(c.t, c.e, `SELECT count(*) FROM activity_link WHERE activity_id = $1 AND contact_id = $2`, a, contact) == 1
}

func (c *clarifyCase) reviewsQueued() int {
	c.t.Helper()
	return wsCount(c.t, c.e, `SELECT count(*) FROM dedupe_candidate WHERE entity_type = 'contact'`)
}

const oneAnnaWeber = "I know 1 contact with this name: Anna Weber, COO. Is it them? Reply 1, or NEW for a new contact."

func TestANamesakeIsAskedAboutBeforeAnythingIsFiledAndTheChosenOneKeepsTheAccount(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a, b := c.forward("f1", "price?"), c.forward("f2", "and delivery?")
		c.settle(a, b)
		c.sweep()
		choose := c.namedBy("r1")
		if c.lastSent() != oneAnnaWeber {
			t.Fatalf("question = %q, want %q", c.lastSent(), oneAnnaWeber)
		}
		if !c.held(a) || !c.held(b) || !c.customerContact().IsZero() {
			t.Fatal("a forward was filed or a contact bound before the colleague chose")
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM contact WHERE full_name = 'Anna Weber'`); n != 1 {
			t.Fatalf("contacts named Anna Weber = %d, want only the known one", n)
		}

		c.used("r2", choose, "1", nil)
		if c.customerContact() != known || !c.linkedTo(a, known) || !c.linkedTo(b, known) {
			t.Fatal("the batch was not filed on the chosen contact, or the account not kept there")
		}
		if c.reviewsQueued() != 0 {
			t.Fatal("a duplicate review was queued for a contact the colleague chose")
		}
		c.sweep()
		if c.lastSent() != "Filed 2 messages on Anna Weber." {
			t.Fatalf("answer = %q, want the filed note", c.lastSent())
		}

		next := c.asked("f3")
		before := len(c.n.provider2.messages())
		c.used("r3", c.n.askID(before), "[contacts]", c.n.card)
		if !c.linkedTo(next, known) {
			t.Fatal("the next forward from the same account was not filed on the chosen contact without a question")
		}
		c.sweep()
		if c.lastSent() != "Filed on Anna Weber." {
			t.Fatalf("answer = %q, want the filed note", c.lastSent())
		}
	})
}

func TestSeveralNamesakesAreListedTheLastActiveFirstAndAHiddenOneIsNeverNamed(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		older := c.namesake("Buyer", c.e.Rep1, "workspace", 48*time.Hour)
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		c.namesake("Secret", c.e.Rep3, "owner", time.Minute)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		want := "I know these contacts named Anna Weber:\n1. Anna Weber, COO\n2. Anna Weber, Buyer\n" +
			"Reply with the number of the one who wrote the messages, or NEW for a new contact."
		if c.lastSent() != want {
			t.Fatalf("question = %q, want %q", c.lastSent(), want)
		}
		c.used("r2", choose, "2", nil)
		if !c.linkedTo(a, older) {
			t.Fatal("the forward was not filed on the second contact listed")
		}
	}, "whatsapp")
}

func TestNamesakesAllHiddenFromTheColleagueLeaveTheAnswerAsItWas(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		hidden := c.namesake("Secret", c.e.Rep3, "owner", time.Minute)
		a := c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		if !c.filedOnCustomer(a) || c.customerContact() == hidden {
			t.Fatal("the answer was not filed on a contact of its own")
		}
		c.sweep()
		for _, m := range c.n.provider2.messages() {
			if strings.Contains(m.text, "Secret") || strings.Contains(m.text, "I know") {
				t.Fatalf("the colleague was told about a contact hidden from them: %q", m.text)
			}
		}
	}, "whatsapp")
}

func TestNewFilesOnANewContactAndQueuesNoDuplicateReview(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		c.used("r2", c.namedBy("r1"), "NEW", nil)
		fresh := c.customerContact()
		if fresh.IsZero() || fresh == known || !c.linkedTo(a, fresh) {
			t.Fatal("NEW did not file the forward on a new contact")
		}
		if c.reviewsQueued() != 0 {
			t.Fatal("a duplicate review was queued after the colleague said the contact is new")
		}
	}, "whatsapp", "zalo")
}

func TestAnyOtherReplyRepeatsTheChoicesOnceAndAnUnansweredChoiceExpires(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		c.used("r2", choose, "maybe the second?", nil)
		c.sweep()
		if want := "Please answer with one of these.\n" + oneAnnaWeber; c.lastSent() != want {
			t.Fatalf("repeat = %q, want %q", c.lastSent(), want)
		}
		sent := len(c.n.provider2.messages())
		c.used("r3", choose, "7", nil)
		c.sweep()
		if len(c.n.provider2.messages()) != sent || !c.held(a) {
			t.Fatal("a second wrong reply was answered again, or the forward was filed")
		}

		wsExec(t, c.e, `UPDATE activity SET created_at = now() - $2::interval WHERE id = $1`, a, (pendingforward.Window + time.Hour).String())
		purger := compose.NewCapturePurger(c.e.Pool, compose.NewRetentionServiceFor(compose.InstallationDB(c.e.Pool), nil, slog.Default()))
		if err := tracesweep.ExpireForwards(principal.SystemActing(workspaceConnectorCtx(), "system:test-forward-expiry"), c.e.Pool, purger); err != nil {
			t.Fatal(err)
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM raw_capture WHERE ask_choice_user IS NOT NULL OR held_by IS NOT NULL`); n != 0 {
			t.Fatal("the expired forward kept the customer it waited to be filed on")
		}
	}, "whatsapp", "telegram")
}

func TestAContactTheColleagueMayNotChangeIsFiledOnWithoutTheirAccount(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.e.GrantRole(t, c.e.Rep1, "read_only")
		others := c.namesake("COO", c.e.Rep3, "workspace", time.Hour)
		a := c.asked("f1")
		c.used("r2", c.namedBy("r1"), "1", nil)
		if !c.linkedTo(a, others) || !c.customerContact().IsZero() {
			t.Fatal("the forward was not filed on the contact, or the account was kept on a contact the colleague may not change")
		}
		c.sweep()
		if want := "Filed on Anna Weber. You may not change this contact, so the number was not added to it."; c.lastSent() != want {
			t.Fatalf("answer = %q, want %q", c.lastSent(), want)
		}
	}, "whatsapp")
}

func TestAChosenContactArchivedSinceTheQuestionLeavesTheAnswerAsItWas(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		wsExec(t, c.e, `UPDATE contact SET archived_at = now() WHERE id = $1`, known)
		c.used("r2", choose, "1", nil)
		if fresh := c.customerContact(); fresh.IsZero() || fresh == known || !c.linkedTo(a, fresh) {
			t.Fatal("the forward was not filed on a contact of its own once the chosen one was archived")
		}
	}, "whatsapp")
}

func TestTheQuestionAndTheFiledNoteLinkTheContactInTheApp(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		sweep := c.n.sweep
		c.n.sweep = func(e *testworkspace.TwoTeams, v keyvault.Vault) chatclarify.Sweep {
			s := sweep(e, v)
			s.PublicBaseURL = "https://crm.example"
			return s
		}
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		link := "\nhttps://crm.example/#/contacts/" + known.String()
		c.asked("f1")
		choose := c.namedBy("r1")
		if want := oneAnnaWeber + link; c.lastSent() != want {
			t.Fatalf("question = %q, want %q", c.lastSent(), want)
		}
		c.used("r2", choose, "1", nil)
		c.sweep()
		if want := "Filed on Anna Weber." + link; c.lastSent() != want {
			t.Fatalf("answer = %q, want %q", c.lastSent(), want)
		}
	}, "whatsapp")
}

func TestAZaloMessageThatQuotesNoQuestionIsHeldWhileAChoiceWaits(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		if err := c.reply("next", "", "can you send the invoice?", nil); err != nil {
			t.Fatalf("the next customer's message = %v, want it held as a submission", err)
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM activity a WHERE a.body = 'can you send the invoice?' AND `+pendingforward.Predicate("a")); n != 1 {
			t.Fatal("a message that quotes no question was used as the answer to the choice")
		}
		c.used("r2", choose, "1", nil)
		if !c.linkedTo(a, known) {
			t.Fatal("the quoted answer did not file the set on the chosen contact")
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM activity a WHERE a.body = 'can you send the invoice?' AND `+pendingforward.Predicate("a")); n != 1 {
			t.Fatal("the message that quoted no question was filed with the chosen set instead of staying a submission")
		}
	}, "zalo")
}

func TestAPickThatWentAwayIsAskedAgainWithTheContactsLeft(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		first := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		left := c.namesake("Buyer", c.e.Rep1, "workspace", 48*time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		wsExec(t, c.e, `UPDATE contact SET archived_at = now() WHERE id = $1`, first)
		c.used("r2", choose, "1", nil)
		c.sweep()
		want := "Please answer with one of these.\nI know 1 contact with this name: Anna Weber, Buyer. Is it them? Reply 1, or NEW for a new contact."
		if c.lastSent() != want || !c.held(a) {
			t.Fatalf("after the pick went away = %q, want %q and the set still held", c.lastSent(), want)
		}
		c.used("r3", c.n.askID(len(c.n.provider2.messages())), "1", nil)
		if !c.linkedTo(a, left) {
			t.Fatal("the pick from the refreshed list did not file the set")
		}
	}, "whatsapp")
}

func TestAQuestionWhoseContactsAllWentHiddenIsDroppedAndTheNextCardFiles(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		wsExec(t, c.e, `UPDATE contact SET owner_id = $2, visibility = 'owner' WHERE id = $1`, known, c.e.Rep3)
		c.sweep()
		if n := len(c.n.provider2.messages()); n != 1 {
			t.Fatalf("messages sent = %d, want only the first question", n)
		}
		c.used("r2", c.n.askID(1), "[contacts]", c.n.card)
		if fresh := c.customerContact(); fresh.IsZero() || fresh == known || !c.linkedTo(a, fresh) {
			t.Fatal("the card sent again did not file the set on a contact of its own")
		}
	}, "whatsapp")
}

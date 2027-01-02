// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// What a member gets back for each message they send to a company account.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/chatmembers"
	"github.com/margince/margince/backend/internal/compose/tracesweep"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	confirmedText = "Confirmed. You can now forward customer messages here."
	guideText     = "To file a message, forward the customer's message first. Then reply to my question with their contact card."
	relinkText    = ` To change it, open the message in Margince and use "File under another record".`
)

func settledText(name string) string { return "This was already filed on " + name + "." + relinkText }

// requireSent compares everything the account sent, in order, with want.
func (c *clarifyCase) requireSent(want ...string) {
	c.t.Helper()
	var got []string
	for _, m := range c.n.provider2.messages() {
		if m.to != c.n.colleague || m.business != c.n.business {
			c.t.Fatalf("%q went to %s through %q, want the colleague's own chat", m.text, m.to, m.business)
		}
		got = append(got, m.text)
	}
	if !slices.Equal(got, want) {
		c.t.Fatalf("messages sent =\n%q, want\n%q", got, want)
	}
}

// used sends one message of the colleague that must be used up.
func (c *clarifyCase) used(id, quoting, body string, card *connector.ChatSharedContact) {
	c.t.Helper()
	if err := c.reply(id, quoting, body, card); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
		c.t.Fatalf("message %s = %v, want it consumed", id, err)
	}
}

// ownText sends a colleague's words that are no submission: Zalo marks no
// forwards, so there only words that quote the account are the colleague's own.
func (c *clarifyCase) ownText(id, quoting, body string) {
	c.t.Helper()
	if c.n.provider != "zalo_oa" {
		quoting = ""
	}
	c.used(id, quoting, body, nil)
}

// askedAbout is the question about the forward that asked(id) files.
func (c *clarifyCase) askedAbout(id string) string { return c.n.question(1, "price of "+id+"?") }

// asked files one forward and has it asked about, as the account's n-th message.
func (c *clarifyCase) asked(id string) ids.UUID {
	c.t.Helper()
	a := c.forward(id, "price of "+id+"?")
	c.settle(a)
	c.sweep()
	return a
}

// echoed files the provider's copy of the account's n-th message.
func (c *clarifyCase) echoed(n int) {
	c.t.Helper()
	echo := c.n.message(c.n.askID(n), c.n.provider2.messages()[n-1].text, clocktest.Now(c.t))
	echo.Direction, echo.StoredOriginal = connector.DirectionOutbound, storeOriginal(c.t, c.e, fmt.Sprintf("%s-echo-%d", c.n.name, n))
	if _, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), echo); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
		c.t.Fatalf("the echo of %q = %v, want it consumed", c.n.provider2.messages()[n-1].text, err)
	}
	if n := wsCount(c.t, c.e, `SELECT count(*) FROM raw_capture WHERE id = $1`, echo.StoredOriginal); n != 0 {
		c.t.Fatal("the echo's raw row survived")
	}
}

func (c *clarifyCase) unverify() {
	c.t.Helper()
	extra := ""
	if c.n.provider == "zalo_oa" {
		extra = ", chat_zalo_oa_id = NULL"
	}
	wsExec(c.t, c.e, `UPDATE app_user SET `+c.n.verify+` = NULL, `+c.n.verifiedAt+` = NULL`+extra+` WHERE id = $1`, c.e.Rep1)
}

func (c *clarifyCase) sendCode(id, code string) {
	c.t.Helper()
	msg := c.n.message(id, code, clocktest.Now(c.t))
	msg.StoredOriginal = storeOriginal(c.t, c.e, c.n.name+"-"+id)
	if _, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), msg); !errors.Is(err, capturemod.ErrChatCodeRedeemed) {
		c.t.Fatalf("sending a code = %v, want it redeemed", err)
	}
}

func (c *clarifyCase) codeFor(member ids.UUID) string {
	c.t.Helper()
	network := map[string]identity.ChatNetwork{"whatsapp": identity.ChatWhatsApp, "telegram": identity.ChatTelegram, "zalo": identity.ChatZalo}[c.n.name]
	code, _, err := identity.NewServiceFor(compose.InstallationDB(c.e.Pool)).StartChatVerification(humanCtx(member), network)
	if err != nil {
		c.t.Fatal(err)
	}
	return code
}

func TestAnAcceptedCodeIsConfirmedOnceInTheChatItCameFrom(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.unverify()
		c.sendCode("code", c.codeFor(c.e.Rep1))
		if c.n.provider2.callCount() != 0 {
			t.Fatal("the answer went out from the webhook")
		}
		c.sweep()
		c.sweep()
		c.requireSent(confirmedText)
		// The echo is the account's own copy, also once the member is no member.
		c.unverify()
		c.echoed(1)
		if n := wsCount(t, c.e, `SELECT count(*) FROM activity WHERE kind = 'message'`); n != 0 {
			t.Fatalf("History holds %d messages, want none", n)
		}
	})
}

func TestACodeSentFromAnotherMembersAccountConfirmsNothingAndItsAccountHolderGetsTheGuide(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.sendCode("code", c.codeFor(c.e.Rep3))
		c.sweep()
		c.requireSent(guideText)
	})
}

func TestASetOfForwardsIsAcknowledgedOnceAndNotAfterItsQuestion(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		a, b := c.forward("f1", "one"), c.forward("f2", "two")
		c.sweep()
		c.sweep()
		d := c.forward("f3", "a third of the same set")
		c.sweep()
		c.requireSent(c.n.received())
		c.echoed(1)
		c.settle(a, b, d)
		c.sweep()
		three := c.n.question(3, "one")
		c.requireSent(c.n.received(), three)

		c.settle(c.forward("f4", "asked before its acknowledgement"))
		c.sweep()
		late := c.n.question(1, "asked before its acknowledgement")
		c.requireSent(c.n.received(), three, late)
		c.forward("f5", "a new set")
		c.sweep()
		c.requireSent(c.n.received(), three, late, c.n.received())
	})
}

func TestAnAnswerThatFiledItsSetIsToldWhereAndASecondOneThatItWasFiled(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		filed := "Filed on Anna Weber."
		c.requireSent(c.askedAbout("f1"), filed)
		c.echoed(2)
		other := &connector.ChatSharedContact{DisplayName: "Someone Else", UserID: "9999", Phones: []string{"4917099999999"}}
		c.used("quoted", c.n.askID(1), "[contacts]", other)
		c.sweep()
		c.requireSent(c.askedAbout("f1"), filed, settledText("Anna Weber"))
		c.used("unquoted", "", "[contacts]", other)
		c.sweep()
		c.sweep()
		c.requireSent(c.askedAbout("f1"), filed, settledText("Anna Weber"), settledText("Anna Weber"))
		if n := wsCount(t, c.e, `SELECT count(*) FROM contact_channel_identity WHERE channel_user_id IN ('9999', '4917099999999')`); n != 0 {
			t.Fatal("a second answer made a contact")
		}
	})
}

func TestAnAnswerToASetFiledByHandIsToldWhereItIs(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		first, second := c.asked("f1"), c.asked("f2")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		wsExec(t, c.e, `INSERT INTO activity_link (activity_id, entity_type, contact_id)
			SELECT $1, 'contact', contact_id FROM activity_link WHERE activity_id = $2`, second, first)
		c.used("r2", c.n.askID(2), "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(c.askedAbout("f1"), c.askedAbout("f2"), "Filed on Anna Weber.", settledText("Anna Weber"))
	})
}

func TestAnAnswerNamesNoContactTheMemberMayNotRead(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		wsExec(t, c.e, `UPDATE contact SET visibility = 'owner', owner_id = $1 WHERE full_name = 'Anna Weber'`, c.e.Rep3)
		c.sweep()
		c.used("r2", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(c.askedAbout("f1"), "Filed in Margince.", "This was already filed."+relinkText)
		if n := wsCount(t, c.e, `SELECT count(*) FROM capture_chat_notice n WHERE to_jsonb(n)::text ILIKE '%anna%' OR to_jsonb(n)::text LIKE '%' || $1::text || '%'`, c.n.colleague+":"); n != 0 {
			t.Fatalf("%d stored answers hold the contact's name or the colleague's chat", n)
		}
	})
}

func TestAnAnswerToASetThatWentAwayClaimsNoSuccess(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		a := c.asked("f1")
		wsExec(t, c.e, `UPDATE activity SET archived_at = now() WHERE id = $1`, a)
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(c.askedAbout("f1"), guideText)
	})
}

func TestAnAnswerQuotingAnEarlierResultNeverFilesTheSetThatWaits(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		waiting := c.asked("f2")
		other := &connector.ChatSharedContact{DisplayName: "Someone Else", UserID: "9999", Phones: []string{"4917099999999"}}
		c.used("r2", c.n.askID(2), "[contacts]", other)
		if !c.held(waiting) {
			t.Fatal("a correction of a filed set was filed on the set that waits")
		}
		c.sweep()
		c.requireSent(c.askedAbout("f1"), "Filed on Anna Weber.", c.askedAbout("f2"), settledText("Anna Weber"))
	})
}

func TestWordsWithNoQuestionWaitingGetOneAnswerForSeveralAndNoneForARedelivery(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		filed := []string{c.askedAbout("f1"), "Filed on Anna Weber."}
		for i := range 2 {
			c.ownText(fmt.Sprintf("t%d", i), c.n.askID(2), "this is from John Doe")
		}
		c.sweep()
		c.requireSent(append(filed, guideText)...)
		again := c.n.message("t1", "this is from John Doe", clocktest.Now(t))
		again.ReplyToID = c.n.askID(2)
		if _, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), again); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
			t.Fatalf("a redelivered text = %v, want it consumed", err)
		}
		c.sweep()
		c.requireSent(append(filed, guideText)...)
		c.ownText("t9", c.n.askID(3), "ok, will do")
		c.sweep()
		c.requireSent(append(filed, guideText, guideText)...)
	})
}

func TestTheGuideIsGivenThreeTimesInAnHourAndAgainAfterIt(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		code := func(n int) {
			t.Helper()
			// A colleague's code from this account is owed the guide on every network.
			c.sendCode(fmt.Sprintf("code%d", n), c.codeFor(c.e.Rep3))
			c.sweep()
		}
		for n := range 4 {
			code(n)
		}
		c.requireSent(guideText, guideText, guideText)
		c.unverify()
		c.sendCode("own", c.codeFor(c.e.Rep1))
		c.sweep()
		c.requireSent(guideText, guideText, guideText, confirmedText)
		wsExec(t, c.e, `UPDATE capture_chat_notice SET created_at = created_at - interval '61 minutes'`)
		code(5)
		c.requireSent(guideText, guideText, guideText, confirmedText, guideText)
	})
}

// failsOnce is a name read that fails the first time.
type failsOnce struct{ failed bool }

func (f *failsOnce) NameFor(context.Context, ids.UUID, ids.UUID) (string, error) {
	if !f.failed {
		f.failed = true
		return "", errors.New("the name could not be read")
	}
	return "Anna Weber", nil
}

func (f *failsOnce) Choices(context.Context, ids.UUID, []ids.UUID) (map[ids.UUID]capturemod.ContactChoice, error) {
	return map[ids.UUID]capturemod.ContactChoice{}, nil
}

func TestASecondAnswerIsToldThreeTimesInAnHourThatItsSetWasFiled(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		want := []string{c.askedAbout("f1"), "Filed on Anna Weber."}
		c.sweep()
		for n := range 5 {
			c.used(fmt.Sprintf("late%d", n), "", "[contacts]", c.n.card)
			c.sweep()
		}
		told := settledText("Anna Weber")
		want = append(want, told, told, told)
		c.requireSent(want...)
		wsExec(t, c.e, `UPDATE capture_chat_notice SET created_at = created_at - interval '61 minutes'`)
		c.used("later", "", "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(append(want, told)...)
	})
}

func TestAnAnswerThatNamesNoSetIsAskedAboutThreeTimesInAnHour(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		first, second := c.asked("f1"), c.asked("f2")
		for n := range 5 {
			c.used(fmt.Sprintf("r%d", n), "", "[contacts]", c.n.card)
			c.sweep()
		}
		if n := len(c.n.provider2.messages()); n != 5 {
			t.Fatalf("messages sent = %d, want two questions and three lists of the waiting sets", n)
		}
		if !c.held(first) || !c.held(second) {
			t.Fatal("an answer that names no set filed one")
		}
		wsExec(t, c.e, `UPDATE capture_chat_notice SET created_at = created_at - interval '61 minutes'`)
		c.used("later", "", "[contacts]", c.n.card)
		c.sweep()
		if n := len(c.n.provider2.messages()); n != 6 {
			t.Fatalf("messages sent = %d after an hour, want one more list", n)
		}
	})
}

// A card or words that arrive before the question file nothing and get no guide.
// The member is told when the question comes, and the card may answer it then.
func TestAMessageBeforeTheQuestionIsUsedUpAndOnlyTheForwardIsAnswered(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		a := c.forward("f1", "price?")
		c.used("card", "", "[contacts]", c.n.card)
		if c.n.provider != "zalo_oa" {
			c.used("words", "", "this is from Anna", nil)
		}
		c.sweep()
		c.requireSent(c.n.received(), c.n.early())
		if !c.held(a) {
			t.Fatal("a card sent before the question filed the forward")
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM raw_capture WHERE source_id = ANY($1)`, []string{c.n.name + "-card", c.n.name + "-words"}); n != 0 {
			t.Fatalf("%d messages sent before the question kept their originals, want none", n)
		}
		c.settle(a)
		c.sweep()
		c.used("again", c.n.askID(2), "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(c.n.received(), c.n.early(), c.n.question(1, "price?"), "Filed on Anna Weber.")
	})
}

// A forward whose question never comes is no reason to stay silent. The guide says
// how to go on. A forward that will still be asked about is told when it will be.
func TestAMessageBesideAForwardThatIsNeverAskedAboutGetsTheGuide(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		spent := func(forward ids.UUID) {
			wsExec(t, c.e, `UPDATE raw_capture SET ask_attempts = 8 WHERE id = (SELECT raw_capture_id FROM activity WHERE id = $1)`, forward)
		}
		old := c.forwardAt("old", "the old one", clocktest.Now(t).Add(-49*time.Hour))
		if c.n.provider == "telegram" {
			spent(old)
		}
		c.settle(old)
		c.sweep()
		c.used("card", "", "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(guideText)
		refused := c.forward("refused", "price?")
		c.settle(refused)
		c.n.provider2.fail = func(int) (int, string) { return c.n.refuse(0) }
		c.sweep()
		c.n.provider2.fail = nil
		if c.n.retryable {
			spent(refused)
		}
		c.used("card2", "", "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(guideText, guideText)
		c.forward("fresh", "and by Friday?")
		c.used("card3", "", "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(guideText, guideText, c.n.received(), c.n.early())
		if !c.held(old) || !c.held(refused) {
			t.Fatal("a card without a question filed a forward")
		}
	})
}

func TestAnAnswerBeforeTheQuestionIsToldWhenItComesThreeTimesInAnHour(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.forward("f1", "price?")
		for n := range 4 {
			c.used(fmt.Sprintf("card%d", n), "", "[contacts]", c.n.card)
			c.sweep()
		}
		c.requireSent(c.n.received(), c.n.early(), c.n.early(), c.n.early())
	})
}

// An early note promises a question. A set filed by hand before the note went
// out is owed none, so the note is dropped, not sent.
func TestAnEarlyNoteWhoseSetWasFiledByHandBeforeItWentOutIsDropped(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		filed := c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		second := c.forward("f2", "price of f2?")
		c.used("card", "", "[contacts]", c.n.card)
		wsExec(t, c.e, `INSERT INTO activity_link (activity_id, entity_type, contact_id)
			SELECT $1, 'contact', contact_id FROM activity_link WHERE activity_id = $2`, second, filed)
		c.sweep()
		for _, m := range c.n.provider2.messages() {
			if m.text == c.n.early() {
				t.Fatalf("sent %q for a set already filed", m.text)
			}
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM capture_chat_notice WHERE kind = 'early' AND claimed_at IS NULL`); n != 0 {
			t.Fatalf("%d early notes still wait, want the dropped one claimed", n)
		}
	})
}

// A question the provider asked to wait for comes when that wait ends, so a card
// sent meanwhile is promised no time and told nothing.
func TestAnAnswerWhileTheQuestionWaitsOutARateLimitIsPromisedNoTime(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.n.provider2.fail = func(int) (int, string) {
			return http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":300}}`
		}
		a := c.forward("f1", "price?")
		c.settle(a)
		c.sweep()
		c.used("card", "", "[contacts]", c.n.card)
		c.sweep()
		if calls := c.n.provider2.callCount(); calls != 1 {
			t.Fatalf("provider calls = %d, want only the refused question", calls)
		}
		if !c.held(a) {
			t.Fatal("a card sent while the question waited filed the forward")
		}
	}, "telegram")
}

func TestASetWhoseFilingWasTakenBackBeforeTheAnswerWentOutClaimsNoSuccess(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		a := c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		wsExec(t, c.e, `DELETE FROM activity_link WHERE activity_id = $1`, a)
		c.sweep()
		c.requireSent(c.askedAbout("f1"), guideText)
	})
}

func TestOldAnswersAreDeletedWithTheHeldForwardsPastTheirWindow(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.sendCode("old", c.codeFor(c.e.Rep3))
		c.sweep()
		wsExec(t, c.e, `UPDATE capture_chat_notice SET created_at = now() - $1::interval`, (pendingforward.Window + time.Hour).String())
		c.sendCode("fresh", c.codeFor(c.e.Rep3))
		purger := compose.NewCapturePurger(c.e.Pool, compose.NewRetentionServiceFor(compose.InstallationDB(c.e.Pool), nil, slog.Default()))
		if err := tracesweep.ExpireForwards(principal.SystemActing(workspaceConnectorCtx(), "system:test-forward-expiry"), c.e.Pool, purger); err != nil {
			t.Fatal(err)
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM capture_chat_notice`); n != 1 {
			t.Fatalf("%d answers kept, want only the fresh one", n)
		}
	}, "whatsapp")
}

func TestAnAnswerWhoseNameCouldNotBeReadGoesOutWithTheNextSweep(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asked("f1")
		c.used("r1", c.n.askID(1), "[contacts]", c.n.card)
		c.sendCode("code", c.codeFor(c.e.Rep3))
		pass := c.n.sweep(c.e, c.n.vault)
		db := database.ForInstallation(pass.Pool)
		asker := capturemod.ChatAsker{
			DB: db, Members: chatmembers.New(pass.Pool, pass.Rbac), Names: &failsOnce{},
			Senders: pass.Senders(db), Now: pass.Now, Log: pass.Log,
		}
		ctx := principal.SystemActing(context.Background(), "system:test-chat-answers")
		if err := asker.Sweep(ctx); err == nil {
			t.Fatal("a sweep that could not read a name reported no fault")
		}
		c.requireSent(c.askedAbout("f1"), guideText)
		for range 2 {
			if err := asker.Sweep(ctx); err != nil {
				t.Fatal(err)
			}
		}
		c.requireSent(c.askedAbout("f1"), guideText, "Filed on Anna Weber.")
	})
}

func TestWordsWhileAQuestionWaitsGetTheHintAndNotTheGuide(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asked("f1")
		for i := range 2 {
			c.ownText(fmt.Sprintf("t%d", i), c.n.askID(1), "thanks")
			c.sweep()
		}
		c.requireSent(c.askedAbout("f1"), c.n.hint(), c.n.hint())
	})
}

func TestOnlyASenderWhoIsAVerifiedMemberWhenTheAnswerGoesOutGetsOne(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		// A code from a colleague's confirmed account owes that colleague an answer.
		c.sendCode("code", c.codeFor(c.e.Rep3))
		c.unverify()
		if err := c.reply("t1", "", "hello", nil); err != nil {
			t.Fatalf("a stranger's message = %v, want it filed", err)
		}
		c.sweep()
		if calls := c.n.provider2.callCount(); calls != 0 {
			t.Fatalf("%d messages went to an account no member holds", calls)
		}
		verifyColleague(t, c.e, c.n)
		c.sweep()
		if calls := c.n.provider2.callCount(); calls != 0 {
			t.Fatalf("%d stale answers went out once the account was confirmed again", calls)
		}
	})
}

func TestAnAnswerTheProviderRefusedOrMayHaveTakenIsNotSentAgain(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		failures := map[string]func(int) (int, string){
			"refused": c.n.refuse,
			"unknown": func(int) (int, string) { return http.StatusInternalServerError, `{}` },
		}
		for name, fail := range failures {
			c.sendCode("code-"+name, c.codeFor(c.e.Rep3))
			c.forward("f-"+name, "price?")
			before := c.n.provider2.callCount()
			c.n.provider2.fail = fail
			c.sweep()
			tried := c.n.provider2.callCount() - before
			c.n.provider2.fail = nil
			c.sweep()
			if again := c.n.provider2.callCount() - before - tried; tried == 0 || again != 0 {
				t.Fatalf("%s: %d sends, then %d more once the provider recovered; want some and none", name, tried, again)
			}
			wsExec(t, c.e, `UPDATE activity SET archived_at = now() WHERE kind = 'message'`)
		}
	})
}

func TestAnAnswerPastTheProvidersReplyWindowIsDropped(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.sendCode("code", c.codeFor(c.e.Rep3))
		wsExec(t, c.e, `UPDATE capture_chat_notice SET written_at = now() - interval '3 days'`)
		c.forwardAt("f1", "price?", clocktest.Now(t).Add(-72*time.Hour))
		c.sweep()
		if calls := c.n.provider2.callCount(); calls != 0 {
			t.Fatalf("%d messages went out past the reply window", calls)
		}
	}, "whatsapp", "zalo")
}

func TestAForwardWhoseAuthorTelegramNamesIsToldWhereItWasFiled(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		send := func(id string, author connector.ChatParty) {
			msg := c.n.message(id, "price?", clocktest.Now(t))
			msg.Forward = &connector.ChatForward{Author: &author}
			msg.StoredOriginal = storeOriginal(t, c.e, c.n.name+"-"+id)
			if _, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), msg); err != nil {
				t.Fatal(err)
			}
		}
		customer := connector.ChatParty{UserID: "6002", DisplayName: "Anna Weber"}
		send("n1", customer)
		send("n2", customer)
		c.sweep()
		c.sweep()
		c.requireSent("Filed on Anna Weber.")
		send("n3", connector.ChatParty{UserID: c.n.colleague, DisplayName: "Rep"})
		c.sweep()
		c.requireSent("Filed on Anna Weber.", guideText)
	}, "telegram")
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// The conversation an answered forward is filed under, on the thread scopes the
// networks' adapters bind a linked account with.

import (
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/activities"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// linkedAccount binds the case's messages as a linked business account does:
// under the account's own thread scope and through its seat.
func (c *clarifyCase) linkedAccount() {
	c.t.Helper()
	giveSeat(c.t, c.e, c.n)
	c.n.seat = ids.MustParse(wsScalar(c.t, c.e, `SELECT seat_id::text FROM channel_connection WHERE id = $1`, c.n.connection))
	account := map[string]string{"whatsapp": "109", "telegram": "8800", "zalo": "88"}[c.n.name]
	c.n.linkScope = connector.CaptureOnlyThreadScope + ":" + account
}

func (c *clarifyCase) threadOf(activity ids.UUID) string {
	c.t.Helper()
	return wsScalar(c.t, c.e, `SELECT thread_key FROM activity WHERE id = $1`, activity)
}

func TestAnAnsweredForwardIsItsOwnConversationAndOffersNoReplyToTheForwarder(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.linkedAccount()
		a, b := c.forward("f1", "price for 20 seats?"), c.forward("f2", "and by Friday?")
		if c.n.provider == "zalo_oa" {
			b = c.submission("f3", "a message Zalo marks as no forward")
		}
		if keys := wsCount(t, c.e, `SELECT count(*) FROM activity WHERE id = ANY($1)
			AND (business_chat_customer_keys IS NOT NULL OR business_chat_link_id IS NOT NULL)`, []ids.UUID{a, b}); keys != 0 {
			t.Errorf("%d held forwards name the colleague as the chat's customer, want none", keys)
		}
		chat := c.threadOf(a)
		c.settle(a, b)
		c.sweep()
		if err := c.reply("r1", c.n.askID(1), "[contacts]", c.n.card); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
			t.Fatalf("filing the answer = %v, want it consumed", err)
		}
		if !c.filedOnCustomer(a) || !c.filedOnCustomer(b) {
			t.Fatal("the forwards are not on the customer the answer named")
		}
		if c.threadOf(a) == c.threadOf(b) {
			t.Error("two answered forwards share one conversation")
		}
		for _, forward := range []ids.UUID{a, b} {
			key := c.threadOf(forward)
			if key == chat || connector.RepliesIntoBusinessChat(c.n.provider, key) {
				t.Errorf("a filed forward is on thread %q, which takes a reply that reaches the colleague", key)
			}
			if !connector.IsCaptureOnlyThread(c.n.provider, key) {
				t.Errorf("thread %q no longer reads as a business account's", key)
			}
		}
	})
}

// A forward filed by hand, or before forwards got conversations of their own,
// still carries the key of the colleague's chat.
func TestASecondAnswerIsRecognisedWhateverConversationTheFiledForwardIsOn(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.linkedAccount()
		a := c.forward("f1", "price?")
		chat := c.threadOf(a)
		c.settle(a)
		c.sweep()
		if err := c.reply("r1", c.n.askID(1), "[contacts]", c.n.card); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
			t.Fatal(err)
		}
		before := wsCount(t, c.e, `SELECT count(*) FROM activity`)
		other := &connector.ChatSharedContact{DisplayName: "Someone Else", UserID: "9999", Phones: []string{"4917099999999"}}
		for i, thread := range []string{c.threadOf(a), chat} {
			wsExec(t, c.e, `UPDATE activity SET thread_key = $2 WHERE id = $1`, a, thread)
			if err := c.reply("late"+string(rune('0'+i)), c.n.askID(1), "[contacts]", other); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
				t.Fatalf("a second answer with the forward on %q = %v, want it consumed", thread, err)
			}
			echo := c.n.message(c.n.askID(1), c.n.questionText, clocktest.Now(t))
			echo.Direction, echo.StoredOriginal = connector.DirectionOutbound, storeOriginal(t, c.e, c.n.name+"-echo-"+string(rune('0'+i)))
			if _, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), echo); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
				t.Fatalf("the question's echo with the forward on %q = %v, want it consumed", thread, err)
			}
		}
		if after := wsCount(t, c.e, `SELECT count(*) FROM activity`); after != before {
			t.Fatalf("late answers added %d activities, want none", after-before)
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM contact_channel_identity WHERE channel_user_id IN ('9999', '4917099999999')`); n != 0 {
			t.Fatal("a late answer made a contact")
		}
	})
}

// contactNamed makes a contact through the real store.
func (c *clarifyCase) contactNamed(name string) ids.UUID {
	c.t.Helper()
	made, err := contacts.NewStore(compose.InstallationDB(c.e.Pool)).CreateContact(c.e.AsFullUser(), contacts.CreateContactInput{FullName: name, Source: "manual"})
	if err != nil {
		c.t.Fatal(err)
	}
	return ids.UUID(made.Id)
}

func (c *clarifyCase) requireOwnConversation(chat string, forward ids.UUID) string {
	c.t.Helper()
	key := c.threadOf(forward)
	if key == chat || connector.RepliesIntoBusinessChat(c.n.provider, key) {
		c.t.Fatalf("a forward filed by hand is on thread %q, which takes a reply that reaches the colleague", key)
	}
	return key
}

func TestAForwardFiledByHandIsItsOwnConversationAndItsLateAnswerIsRecognised(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.linkedAccount()
		a := c.asked("f1")
		chat := c.threadOf(a)
		store := activities.NewStore(compose.InstallationDB(c.e.Pool))
		file := func(contact ids.UUID, replace bool) {
			t.Helper()
			if _, err := store.RelinkActivity(c.e.AsFullUser(), ids.From[ids.ActivityKind](a), activities.RelinkActivityInput{
				EntityType: "contact", EntityID: contact, ReplaceExistingOfType: replace,
			}); err != nil {
				t.Fatalf("filing the forward by hand: %v", err)
			}
		}
		anna, bert := c.contactNamed("Anna Weber"), c.contactNamed("Bert Vogel")
		file(anna, false)
		own := c.requireOwnConversation(chat, a)
		file(anna, false)
		file(bert, true)
		if again := c.threadOf(a); again != own {
			t.Errorf("filing the forward again moved it from %q to %q", own, again)
		}
		c.used("late", c.n.askID(1), "[contacts]", c.n.card)
		c.sweep()
		c.requireSent(c.n.questionText, settledText("Bert Vogel"))
	})
}

func TestMovingTheRestOfAForwardedChatGivesEachForwardItsOwnConversation(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.linkedAccount()
		a, b := c.forward("f1", "one"), c.forward("f2", "two")
		chat := c.threadOf(a)
		moved, err := activities.NewStore(compose.InstallationDB(c.e.Pool)).RelinkThread(c.e.AsFullUser(), ids.From[ids.ActivityKind](a),
			activities.RelinkActivityInput{EntityType: "contact", EntityID: c.contactNamed("Anna Weber")})
		if err != nil || moved.Relinked != 2 {
			t.Fatalf("moving the chat filed %d forwards, %v; want both", moved.Relinked, err)
		}
		if c.requireOwnConversation(chat, a) == c.requireOwnConversation(chat, b) {
			t.Error("two forwards moved together share one conversation")
		}
	})
}

// submission files a colleague's message that carries no forward marker.
func (c *clarifyCase) submission(id, body string) ids.UUID {
	c.t.Helper()
	msg := c.n.message(id, body, clocktest.Now(c.t).Add(-30*time.Minute))
	msg.StoredOriginal = storeOriginal(c.t, c.e, c.n.name+"-"+id)
	ref, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), msg)
	if err != nil {
		c.t.Fatalf("submitting %s: %v", id, err)
	}
	return ref.ID
}

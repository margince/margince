// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestANativeAppReplyToAVerifiedColleagueCreatesNoCustomerCorrespondence(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		msg := c.n.message("colleague-outbound", "internal reply", chatChangeEpoch)
		msg.Direction = connector.DirectionOutbound
		msg.StoredOriginal = storeOriginal(t, c.e, c.n.name+"-colleague-outbound")
		_, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), msg)
		if !errors.Is(err, capturemod.ErrChatMessageConsumed) {
			t.Fatalf("colleague reply = %v, want consumed", err)
		}
		c.requireNoColleagueContact()
		if count := wsCount(t, c.e, `SELECT count(*) FROM activity WHERE kind='message'`); count != 0 {
			t.Fatalf("customer correspondence = %d, want 0", count)
		}
		if count := wsCount(t, c.e, `SELECT count(*) FROM raw_capture WHERE id=$1`, msg.StoredOriginal); count != 0 {
			t.Fatal("the colleague reply retained its original")
		}
	})
}

func TestAZaloSubmissionQuotingAnUnknownMessageStaysHeldForItsAuthor(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		if err := c.reply("quoted-submission", "customer-original", "customer quotation", nil); err != nil {
			t.Fatal(err)
		}
		if count := wsCount(t, c.e, `SELECT count(*) FROM activity WHERE kind='message' AND audience='participants'`); count != 1 {
			t.Fatalf("held submissions = %d, want 1", count)
		}
		c.requireNoColleagueContact()
	}, "zalo")
}

func TestABusinessForwardKeepsItsCaptureOnlyThread(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		binding := c.n.bindingOf()
		binding.ThreadScope = "biz:77"
		binding.KeyScope = "77:biz:77"
		provider := binding.Provider
		if provider == "telegram" {
			provider = "telegram_business"
		}
		err := database.WithTx(c.e.Admin(), c.e.Pool, func(tx pgx.Tx) error {
			var err error
			binding.SeatID, err = capturemod.EnsureChatSeatTx(c.e.Admin(), tx, capturemod.ChatSeat{
				Provider: provider, Account: "77", Owner: c.e.Rep1, By: c.e.Rep1,
			})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, messageID := range []string{"forward-one", "forward-two"} {
			msg := c.n.message(messageID, "customer message", chatChangeEpoch)
			msg.Forward = &connector.ChatForward{Author: &connector.ChatParty{
				UserID: c.n.customerID, DisplayName: "Anna Weber",
			}}
			ref, err := capturemod.FileChatMessage(c.ctx, c.sink, binding, msg)
			if err != nil {
				t.Fatal(err)
			}
			thread := wsScalar(t, c.e, `SELECT thread_key FROM activity WHERE id=$1`, ref.ID)
			want := binding.Provider + ":biz:77:" + msg.ConversationID + ":" + binding.KeyScope + ":" + msg.ConversationID + ":" + messageID
			if thread != want || !connector.IsCaptureOnlyThread(binding.Provider, thread) {
				t.Fatalf("forward thread = %q, want capture-only %q", thread, want)
			}
		}
		c.requireNoColleagueContact()
	})
}

func TestANativeAppColleagueReplyDoesNotScheduleAnAuthorReminder(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		held := c.forward("waiting-for-author", "customer material")
		c.settle(held)
		c.sweep()
		msg := c.n.message("staff-reply", "thanks", chatChangeEpoch)
		msg.Direction = connector.DirectionOutbound
		_, err := capturemod.FileChatMessage(c.ctx, c.sink, c.n.bindingOf(), msg)
		if !errors.Is(err, capturemod.ErrChatMessageConsumed) {
			t.Fatalf("staff reply: %v", err)
		}
		if count := wsCount(t, c.e, `SELECT count(*) FROM raw_capture WHERE ask_sent_at IS NOT NULL AND ask_hint_due_at IS NOT NULL`); count != 0 {
			t.Fatal("staff reply scheduled an author reminder")
		}
	})
}

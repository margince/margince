// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A reply sent from Margince into a Telegram Business chat. The real HTTP
// door, send job, poll and ingest worker run over the faked Bot API.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// A reader's reply goes out as the account and, once sent, closes the
// conversation's reply task. The account's own copy of it lands on the reply, not beside it.
func TestAReadersReplyGoesOutAsTheAccountAndItsCopyIsStoredOnce(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	c.linkOnSeat(t, 880051, "bc-reply", "connected", "held")
	question := businessMessage{
		updateID: 7701, messageID: 21, chatID: 990051, fromID: 990051, connection: "bc-reply",
		text: "Do you deliver on Saturday?", at: time.Now().Add(-time.Minute).Unix(),
	}
	c.deliverMessage(t, sub, question)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	asked, _ := c.filed(t, question.sourceID(880051))
	c.grantConsent(t, asked.contact, "transactional")
	c.assertNativeReplyWork(t, false)

	if offer := c.businessReplyOffer(t, asked.id); offer == nil || offer.Refusal != nil || offer.AnchorId.String() != asked.id {
		t.Fatalf("a reader is offered %+v, want a reply on the message", offer)
	}
	var sent crmcontracts.Activity
	if status := c.Call(t, http.MethodPost, "/v1/activities/"+asked.id+"/send-message", integration.AnyMap{
		"body": "Yes, until noon.", "consent_purpose": "transactional",
	}, nil, &sent); status != http.StatusAccepted {
		t.Fatalf("a reader's reply into the business chat → %d, want 202", status)
	}
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())
	c.assertNativeReplyWork(t, true)
	if n := c.count(t, `SELECT count(*) FROM activity task JOIN comms_outbound o ON o.activity_id = $1
		WHERE task.source_system = 'business_chat_reply' AND task.done_at = o.sent_at`, sent.Id); n != 1 {
		t.Error("the reply task is done at another time than the reply was sent")
	}

	wire := c.api.sentMessages()
	if len(wire) != 1 || wire[0].BusinessConnectionID != "bc-reply" || wire[0].ChatID != 990051 || wire[0].Text != "Yes, until noon." {
		t.Fatalf("transmitted %+v, want one message as the account into the customer's chat", wire)
	}
	if n := c.count(t, `SELECT count(*) FROM comms_outbound o JOIN channel_connection link ON link.seat_id = o.connection_id
		WHERE o.activity_id = $1 AND link.channel_id = 'bc-reply' AND o.status = 'sent'`, sent.Id); n != 1 {
		t.Fatalf("%d sent deliveries name the account's seat, want 1", n)
	}
	if sent.Audience == nil || *sent.Audience != crmcontracts.ActivityAudienceParticipants {
		t.Errorf("the reply into a held account's chat has audience %v, want the account's readers", sent.Audience)
	}

	copied := businessMessage{
		updateID: 7702, messageID: c.sentProviderMessageID(t, sent.Id.String()), chatID: 990051, fromID: 880051,
		connection: "bc-reply", text: "Yes, until noon.", at: time.Now().Unix(),
	}
	c.deliverMessage(t, sub, copied)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())

	if n := c.count(t, `SELECT count(*) FROM activity WHERE thread_key = $1 AND direction = 'outbound'`, asked.thread); n != 1 {
		t.Fatalf("%d outbound messages on the conversation after the account's copy, want 1", n)
	}
	echo, ok := c.filed(t, copied.sourceID(880051))
	if !ok || echo.id != sent.Id.String() {
		t.Fatalf("the account's copy is filed as %+v (%v), want the sent reply %s", echo, ok, sent.Id)
	}
	if n := c.count(t, `SELECT count(*) FROM capture_import WHERE activity_id = $1 AND user_id IS NULL`, sent.Id); n != 1 {
		t.Errorf("%d seat imports on the reply, want the account's copy recorded once", n)
	}
	c.assertNativeReplyWork(t, true)
}

// Each reason a reply cannot go is refused before anything is staged, and the
// row offers Reply disabled with the same reason.
func TestABusinessReplyThatCannotGoIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	recent := time.Now().Add(-time.Minute).Unix()
	cases := []struct {
		reason  crmcontracts.ActivityBusinessReplyRefusal
		account int64
		at      int64
		setup   string
		ended   bool
	}{
		{reason: crmcontracts.ActivityBusinessReplyRefusalWindowClosed, account: 880061, at: telegramProviderDate},
		{
			reason: crmcontracts.ActivityBusinessReplyRefusalNoReplyRight, account: 880062, at: recent,
			setup: `UPDATE channel_connection SET business_can_reply = false WHERE account_id = $1`,
		},
		{
			reason: crmcontracts.ActivityBusinessReplyRefusalNotReader, account: 880063, at: recent,
			setup: `DELETE FROM team_membership WHERE team_id = (SELECT reader_team_id FROM capture_connection WHERE account_label = $1)`,
		},
		{reason: crmcontracts.ActivityBusinessReplyRefusalAccountOffline, account: 880064, at: recent, ended: true},
	}
	for i, tc := range cases {
		connection := fmt.Sprintf("bc-refused-%d", tc.account)
		c.link(t, tc.account, connection, "connected")
		if tc.setup != "" {
			c.exec(t, tc.setup, fmt.Sprint(tc.account))
		}
		m := businessMessage{
			updateID: 7801 + int64(i), messageID: 31, chatID: 990061 + int64(i), fromID: 990061 + int64(i),
			connection: connection, text: "hello", at: tc.at,
		}
		c.deliverMessage(t, sub, m)
		awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
		filed, _ := c.filed(t, m.sourceID(tc.account))
		c.grantConsent(t, filed.contact, "transactional")
		if tc.ended {
			c.deliver(t, sub, businessUpdate{updateID: 7851, connectionID: connection, ownerID: tc.account, firstName: "Mia"})
		}

		if offer := c.businessReplyOffer(t, filed.id); offer == nil || offer.Refusal == nil || *offer.Refusal != tc.reason {
			t.Errorf("%s: the row offers %+v, want Reply disabled for that reason", tc.reason, offer)
		}
		var refusal json.RawMessage
		status := c.Call(t, http.MethodPost, "/v1/activities/"+filed.id+"/send-message", integration.AnyMap{
			"body": "reply from the CRM", "consent_purpose": "transactional",
		}, nil, &refusal)
		if status != http.StatusUnprocessableEntity || !strings.Contains(string(refusal), "business_reply_"+string(tc.reason)) {
			t.Errorf("%s: the reply → %d %s, want 422 naming the reason", tc.reason, status, refusal)
		}
		if n := c.count(t, `SELECT count(*) FROM activity WHERE direction = 'outbound' AND thread_key = $1`, filed.thread); n != 0 {
			t.Errorf("%s: %d outbound activities staged, want none", tc.reason, n)
		}
	}
	if n := len(c.api.sentMessages()); n != 0 {
		t.Errorf("%d messages reached the Telegram API, want none", n)
	}
}

// businessReplyOffer reads the row as the admin, a member of every reader
// team these cases make.
func (c *telegramEnv) businessReplyOffer(t *testing.T, activity string) *crmcontracts.ActivityBusinessReply {
	t.Helper()
	var row crmcontracts.Activity
	if status := c.Call(t, http.MethodGet, "/v1/activities/"+activity, nil, nil, &row); status != http.StatusOK {
		t.Fatalf("reading activity %s → %d", activity, status)
	}
	return row.BusinessReply
}

// sentProviderMessageID is the id the Bot API gave the reply's message.
func (c *telegramEnv) sentProviderMessageID(t *testing.T, activity string) int64 {
	t.Helper()
	var id int64
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT provider_message_id::bigint FROM comms_outbound WHERE activity_id = $1`, activity).Scan(&id)
	}); err != nil {
		t.Fatalf("reading the reply's provider message id: %v", err)
	}
	return id
}

func (c *telegramEnv) exec(t *testing.T, statement string, args ...any) {
	t.Helper()
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), statement, args...)
		return err
	}); err != nil {
		t.Fatalf("exec (%s): %v", statement, err)
	}
}

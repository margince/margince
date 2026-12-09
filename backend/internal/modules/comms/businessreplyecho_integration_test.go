// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package comms

// Which reply a business account's copy of a sent message belongs to, read off
// the deliveries. It rides the shared fixture in store_integration_test.go.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const businessReplyBody = "Yes, until noon."

// A copy's number finds a sent or parked reply of its own seat and
// conversation, and nothing on another seat or conversation.
func TestACopysNumberFindsTheReplyOfItsSeatAndConversationOnly(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	seat, otherSeat := e.businessSeat(t), e.businessSeat(t)
	sent, sentActivity := e.businessReply(t, seat, "990001")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, sent))
	e.mustAdvance(t, e.store.RecordSent(e.ctx, sent, connector.SendReceipt{ProviderMessageID: "501"}))
	parked, parkedActivity := e.businessReply(t, seat, "990001")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, parked))
	e.mustAdvance(t, e.store.ParkTransmitted(e.ctx, parked, unknownOutcomeReason, "502"))
	now := e.clockValue.Add(time.Minute)

	for _, tc := range []struct {
		name, conversation, message string
		seat                        ids.UUID
		want                        BusinessReplySend
	}{
		{"sent", "990001", "501", seat, BusinessReplySend{Activity: sentActivity}},
		{"parked with its number", "990001", "502", seat, BusinessReplySend{Activity: parkedActivity}},
		{"another conversation", "990002", "501", seat, BusinessReplySend{}},
		{"another seat", "990001", "501", otherSeat, BusinessReplySend{}},
	} {
		if got := e.businessReplySent(t, tc.seat, tc.conversation, tc.message, businessReplyBody, now); got != tc.want {
			t.Errorf("%s: the copy finds %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// A send still in flight holds the copy back for five minutes. After that, or
// once parked, a send that recorded no number is the copy's reply when the
// words match.
func TestACopyWaitsForASendInFlightThenTakesTheOneWithItsWords(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	seat := e.businessSeat(t)
	lost, lostActivity := e.businessReply(t, seat, "990003")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, lost))
	e.businessReply(t, seat, "990004")
	early, late := e.clockValue.Add(time.Minute), e.clockValue.Add(businessReplyInFlightFor+time.Minute)

	for _, tc := range []struct {
		name, conversation, body string
		now                      time.Time
		want                     BusinessReplySend
	}{
		{"in flight", "990003", businessReplyBody, early, BusinessReplySend{InFlight: true}},
		{"past the window", "990003", "  " + businessReplyBody + "\n", late, BusinessReplySend{Activity: lostActivity}},
		{"other words", "990003", "Something else.", late, BusinessReplySend{}},
		{"never in flight", "990004", businessReplyBody, late, BusinessReplySend{}},
	} {
		if got := e.businessReplySent(t, seat, tc.conversation, "777", tc.body, tc.now); got != tc.want {
			t.Errorf("%s: the copy finds %+v, want %+v", tc.name, got, tc.want)
		}
	}

	e.mustAdvance(t, e.store.Park(e.ctx, lost, unknownOutcomeReason))
	if got := e.businessReplySent(t, seat, "990003", "777", businessReplyBody, early); got != (BusinessReplySend{Activity: lostActivity}) {
		t.Errorf("a parked send with no number: the copy finds %+v, want the reply", got)
	}
}

// businessSeat is a capture seat a delivery goes out as; comms reads only its id.
func (e *storeEnv) businessSeat(t *testing.T) ids.UUID {
	t.Helper()
	var seat ids.UUID
	if err := e.owner.QueryRow(context.Background(), `INSERT INTO capture_connection (provider, user_id, account_label, status)
		VALUES ('gmail', $1, gen_random_uuid()::text, 'connected') RETURNING id`, e.user).Scan(&seat); err != nil {
		t.Fatalf("connecting the business seat: %v", err)
	}
	return seat
}

func (e *storeEnv) businessReply(t *testing.T, seat ids.UUID, conversation string) (ids.UUID, ids.ActivityID) {
	t.Helper()
	activity := e.telegramActivity(t)
	delivery := e.stageChannel(t, StageChannelInput{
		ActivityID: activity, Provider: "telegram", ConnectionID: seat, Body: businessReplyBody, ConsentPurpose: "transactional",
		Recipient: connector.ChannelIdentity{Provider: "telegram", ChannelUserID: conversation},
	})
	return delivery, activity
}

func (e *storeEnv) businessReplySent(t *testing.T, seat ids.UUID, conversation, message, body string, now time.Time) BusinessReplySend {
	t.Helper()
	var found BusinessReplySend
	if err := database.WithTx(e.ctx, e.store.db.Pool(), func(tx pgx.Tx) error {
		var err error
		found, err = BusinessReplySentTx(e.ctx, tx, seat, "telegram", conversation, message, body, now)
		return err
	}); err != nil {
		t.Fatalf("finding the reply a copy belongs to: %v", err)
	}
	return found
}

func (e *storeEnv) mustAdvance(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("moving the delivery on: %v", err)
	}
}

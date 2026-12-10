// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package comms

// Which reply a business account's copy of a sent message belongs to, read off
// the deliveries. It rides the shared fixture in store_integration_test.go.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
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
		if got := e.businessReplySent(t, tc.seat, tc.conversation, tc.message, businessReplyBody, now, now); got != tc.want {
			t.Errorf("%s: the copy finds %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// A send still in flight holds the copy back for five minutes. After that, or
// once parked, a send that recorded no number is the copy's reply. The words
// must match, and the copy must have gone close to the send.
func TestACopyWaitsForASendInFlightThenTakesTheOneWithItsWords(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	seat := e.businessSeat(t)
	lost, lostActivity := e.businessReply(t, seat, "990003")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, lost))
	e.businessReply(t, seat, "990004")
	early, late := e.clockValue.Add(time.Minute), e.clockValue.Add(businessReplyInFlightFor+time.Minute)
	daysLater := e.clockValue.Add(48 * time.Hour)
	found := BusinessReplySend{Activity: lostActivity, Unnumbered: lost}

	for _, tc := range []struct {
		name, conversation, body string
		copied, now              time.Time
		want                     BusinessReplySend
	}{
		{"in flight", "990003", businessReplyBody, early, early, BusinessReplySend{InFlight: true}},
		{"past the window", "990003", "  " + businessReplyBody + "\n", early, late, found},
		{"other words", "990003", "Something else.", early, late, BusinessReplySend{}},
		{"typed days later", "990003", businessReplyBody, daysLater, daysLater, BusinessReplySend{}},
		{"never in flight", "990004", businessReplyBody, early, late, BusinessReplySend{}},
	} {
		if got := e.businessReplySent(t, seat, tc.conversation, "777", tc.body, tc.copied, tc.now); got != tc.want {
			t.Errorf("%s: the copy finds %+v, want %+v", tc.name, got, tc.want)
		}
	}

	e.mustAdvance(t, e.store.Park(e.ctx, lost, unknownOutcomeReason))
	if got := e.businessReplySent(t, seat, "990003", "777", businessReplyBody, early, early); got != found {
		t.Errorf("a parked send with no number: the copy finds %+v, want the reply", got)
	}
}

// Two lost sends with the same words each take one copy. The first copy's
// number is written onto the delivery it found, so the second finds the other.
// The numbered delivery reads as sent, so nothing asks to send it again.
func TestTwoLostRepliesWithTheSameWordsTakeOneCopyEach(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	seat := e.businessSeat(t)
	first, firstActivity := e.businessReply(t, seat, "990005")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, first))
	e.mustAdvance(t, e.store.Park(e.ctx, first, unknownOutcomeReason))
	e.clockValue = e.clockValue.Add(time.Minute)
	second, secondActivity := e.businessReply(t, seat, "990005")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, second))
	e.mustAdvance(t, e.store.Park(e.ctx, second, unknownOutcomeReason))
	at := e.clockValue

	if got := e.businessReplySent(t, seat, "990005", "801", businessReplyBody, at, at); got != (BusinessReplySend{Activity: firstActivity, Unnumbered: first}) {
		t.Fatalf("the first copy finds %+v, want the older lost reply", got)
	}
	if err := e.numberBusinessReply(first, "801", at); err != nil {
		t.Fatalf("numbering the first reply from its copy: %v", err)
	}
	var status string
	var reason *string
	var parkedAt *time.Time
	var sentAt time.Time
	if err := e.owner.QueryRow(context.Background(), `SELECT status, reason, parked_at, sent_at FROM comms_outbound WHERE id = $1`,
		first).Scan(&status, &reason, &parkedAt, &sentAt); err != nil {
		t.Fatalf("reading the numbered delivery: %v", err)
	}
	if status != "sent" || reason != nil || parkedAt != nil || !sentAt.Equal(at) {
		t.Errorf("the numbered delivery is %s (reason %v, parked %v, sent %v), want sent at the copy's time", status, reason, parkedAt, sentAt)
	}
	if err := e.numberBusinessReply(first, "802", at); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a second copy numbering the same reply got %v, want ErrConflict", err)
	}
	if got := e.businessReplySent(t, seat, "990005", "802", businessReplyBody, at, at); got != (BusinessReplySend{Activity: secondActivity, Unnumbered: second}) {
		t.Fatalf("the second copy finds %+v, want the other lost reply", got)
	}
	if got := e.businessReplySent(t, seat, "990005", "801", businessReplyBody, at, at); got != (BusinessReplySend{Activity: firstActivity}) {
		t.Errorf("the first copy again finds %+v, want its numbered reply", got)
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

func (e *storeEnv) businessReplySent(t *testing.T, seat ids.UUID, conversation, message, body string, copied, now time.Time) BusinessReplySend {
	t.Helper()
	var found BusinessReplySend
	if err := database.WithTx(e.ctx, e.store.db.Pool(), func(tx pgx.Tx) error {
		var err error
		found, err = BusinessReplySentTx(e.ctx, tx, seat, "telegram", conversation, message, body, copied, now)
		return err
	}); err != nil {
		t.Fatalf("finding the reply a copy belongs to: %v", err)
	}
	return found
}

func (e *storeEnv) numberBusinessReply(delivery ids.UUID, message string, copiedAt time.Time) error {
	return database.WithTx(e.ctx, e.store.db.Pool(), func(tx pgx.Tx) error {
		return NumberBusinessReplyTx(e.ctx, tx, delivery, message, copiedAt)
	})
}

func (e *storeEnv) mustAdvance(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("moving the delivery on: %v", err)
	}
}

// A business reply the provider took settles its task whether the receipt was
// recorded or the delivery parked keeping the provider's number. One that
// never went does not.
func TestEveryBusinessReplyThatReachedTheCustomerSettlesItsTask(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	var settled []ids.ActivityID
	e.store = NewStore(e.store.db, func() time.Time { return e.clockValue }, honouredIdentity{},
		WithSentReplySettlement(func(_ context.Context, reply ids.ActivityID, sentAt time.Time) error {
			if !sentAt.Equal(e.clockValue) {
				t.Errorf("reply %s settled as of %s, want the send time %s", reply, sentAt, e.clockValue)
			}
			settled = append(settled, reply)
			return nil
		}))
	seat := e.businessSeat(t)
	sent, sentActivity := e.businessReply(t, seat, "990006")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, sent))
	e.mustAdvance(t, e.store.RecordSent(e.ctx, sent, connector.SendReceipt{ProviderMessageID: "901"}))
	unrecorded, unrecordedActivity := e.businessReply(t, seat, "990006")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, unrecorded))
	e.mustAdvance(t, e.store.ParkTransmitted(e.ctx, unrecorded, receiptUnrecordedReason, "902"))
	lost, _ := e.businessReply(t, seat, "990006")
	e.mustAdvance(t, e.store.MarkInFlight(e.ctx, lost))
	e.mustAdvance(t, e.store.Park(e.ctx, lost, unknownOutcomeReason))

	if want := []ids.ActivityID{sentActivity, unrecordedActivity}; !slices.Equal(settled, want) {
		t.Errorf("settled %v, want the sent and the transmitted reply %v", settled, want)
	}
}

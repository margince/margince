// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A rep schedules a mail, then sends the same one from their own mailbox. The
// scheduled one waits for them to say whether it goes too.

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const handSentCc = "assistant@preflight.test"

type handSentEnv struct {
	*preflightEnv
	mailbox ids.UUID
}

func setupHandSent(t *testing.T) handSentEnv {
	t.Helper()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	h := handSentEnv{preflightEnv: p}
	if err := p.Owner.QueryRow(t.Context(),
		`SELECT id FROM capture_connection WHERE provider = 'gmail' AND user_id = $1`, p.user).Scan(&h.mailbox); err != nil {
		t.Fatalf("reading the rep's mailbox: %v", err)
	}
	return h
}

// schedule asks the reply door for "Monday morning", due in two hours.
func (h handSentEnv) schedule(t *testing.T, extra AnyMap) ids.UUID {
	t.Helper()
	var scheduled struct {
		ID     string `json:"id"`
		Detail string `json:"detail"`
	}
	body := h.scheduleBody(clocktest.Now(t).Add(2*time.Hour), extra)
	if status := h.Call(t, "POST", "/v1/activities/"+h.activityID+"/send-email", body, nil, &scheduled); status != http.StatusCreated {
		t.Fatalf("scheduling → %d, want 201: %s", status, scheduled.Detail)
	}
	return uuidOf(t, scheduled.ID)
}

// copyOf is the scheduled message as the rep's own mailbox holds it, sent
// after a delay counted from when the message was scheduled.
func (h handSentEnv) copyOf(t *testing.T, id ids.UUID, delay time.Duration) handsent.Copy {
	t.Helper()
	return handsent.Copy{
		Seat: uuidOf(t, h.user), Connection: h.mailbox, Provider: "gmail",
		Activity: ids.From[ids.ActivityKind](uuidOf(t, h.activityID)),
		Subject:  " monday morning ", To: []string{"Buyer@preflight.test"},
		SentAt: h.scheduledCreation(t, id).Add(delay),
	}
}

// capture runs the production hook as the mailbox connector runs it.
func (h handSentEnv) capture(t *testing.T, sentCopy handsent.Copy) {
	t.Helper()
	ctx := h.mailboxCtx(t)
	if err := h.DB().Tx(ctx, func(tx pgx.Tx) error {
		return compose.NewHandSentReconcile(h.Pool)(ctx, tx, sentCopy)
	}); err != nil {
		t.Fatalf("matching the captured copy: %v", err)
	}
}

func (h handSentEnv) wantStatus(t *testing.T, id ids.UUID, wantStatus, wantReason string) {
	t.Helper()
	if status, reason := h.scheduledStatus(t, id); status != wantStatus || reason != wantReason {
		t.Fatalf("the message reads %q/%q, want %q/%q", status, reason, wantStatus, wantReason)
	}
}

func (h handSentEnv) wantHeld(t *testing.T, id ids.UUID) {
	t.Helper()
	h.wantStatus(t, id, activities.ScheduledStatusHeld, activities.HeldSentByHand)
}

func (h handSentEnv) wantWaiting(t *testing.T, id ids.UUID) {
	t.Helper()
	h.wantStatus(t, id, activities.ScheduledStatusScheduled, "")
}

func (h handSentEnv) fireDue(t *testing.T, id ids.UUID) {
	t.Helper()
	h.makeDue(t, id)
	h.fire(t, id)
	// The worker role names the mailbox through its send authority, which the
	// test worker has none of.
	h.inWorkspace(t, `UPDATE comms_outbound SET connection_id = $1 WHERE connection_id IS NULL`, h.mailbox)
}

func TestAScheduledMailItsAuthorSentByHandWaitsForThem(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		message func(handSentEnv) AnyMap
		copied  func(*handsent.Copy)
	}{
		{
			"from the mailbox they chose",
			func(h handSentEnv) AnyMap { return AnyMap{"from_connection_id": h.mailbox.String()} },
			func(*handsent.Copy) {},
		},
		{
			"from any of their mailboxes when they chose none",
			func(handSentEnv) AnyMap { return nil },
			func(c *handsent.Copy) { c.Connection = ids.NewV7() },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := setupHandSent(t)
			id := h.schedule(t, tc.message(h))
			before := h.rowVersion(t, id)
			sentCopy := h.copyOf(t, id, time.Minute)
			tc.copied(&sentCopy)

			h.capture(t, sentCopy)
			h.capture(t, sentCopy)

			h.wantHeld(t, id)
			if after := h.rowVersion(t, id); after != before+1 {
				t.Errorf("version %d, want %d: one hold, whatever the number of syncs", after, before+1)
			}
			if _, carded := h.heldCardFor(t, id); !carded {
				t.Error("the held message raised no card in its author's inbox")
			}
			if cards := h.cardsFor(t, id); cards != 1 {
				t.Errorf("%d cards, want 1", cards)
			}
			if kind, actor := h.auditActor(t, "scheduled_send", id, "hold"); kind != "system" {
				t.Errorf("the hold is audited as %s %s, want the system", kind, actor)
			}
			h.fireDue(t, id)
			if n := h.countDeliveries(t); n != 0 {
				t.Errorf("%d deliveries staged for a held message, want none", n)
			}
		})
	}
}

func TestAScheduledMailWithCopiedRecipientsIsHeldByTheSameMail(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	const blind = "archive@preflight.test"
	for address, name := range map[string]string{handSentCc: "Consented Assistant", blind: "Consented Archive"} {
		contact := h.seedConsentedRecipient(t, name, address)
		if status := h.Call(t, "POST", "/v1/relationships", AnyMap{
			"kind": "deal_stakeholder", "deal_id": h.dealID, "contact_id": contact, "source": "manual",
		}, nil, new(AnyMap)); status != http.StatusCreated {
			t.Fatalf("staking %s on the deal → %d", address, status)
		}
		apptest.AskedAboutTheDeal(t, h.AppEnv, contact, address, h.dealID)
	}
	id := h.scheduleClaimingAt(t, AnyMap{
		"consent_purpose": "transactional", "evidence": AnyMap{"deal_id": h.dealID},
		"cc": []string{handSentCc}, "bcc": []string{blind},
	}, "/v1/emails")
	sentCopy := h.copyOf(t, id, time.Minute)
	sentCopy.Subject = "Next steps"
	h.capture(t, sentCopy)
	h.wantWaiting(t, id)

	sentCopy.Cc, sentCopy.Bcc = []string{handSentCc}, []string{blind}
	h.capture(t, sentCopy)
	h.wantHeld(t, id)
}

func TestAnotherMailLeavesTheScheduledOneWaiting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		other func(*handsent.Copy)
	}{
		{"another subject", func(c *handsent.Copy) { c.Subject = "Re: Monday morning" }},
		{"another recipient", func(c *handsent.Copy) { c.To = []string{"someone@preflight.test"} }},
		{"one more recipient", func(c *handsent.Copy) { c.To = append(c.To, "someone@preflight.test") }},
		{"an extra Cc", func(c *handsent.Copy) { c.Cc = []string{handSentCc} }},
		{"an extra Bcc", func(c *handsent.Copy) { c.Bcc = []string{handSentCc} }},
		{"a colleague's mailbox", func(c *handsent.Copy) { c.Seat = ids.NewV7() }},
		{"a mailbox they did not choose", func(c *handsent.Copy) { c.Connection = ids.NewV7() }},
		{"sent before scheduling", func(c *handsent.Copy) { c.SentAt = c.SentAt.Add(-time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := setupHandSent(t)
			id := h.schedule(t, AnyMap{"from_connection_id": h.mailbox.String()})
			sentCopy := h.copyOf(t, id, time.Minute)
			tc.other(&sentCopy)
			h.capture(t, sentCopy)
			h.wantWaiting(t, id)
			h.fireDue(t, id)
			if !h.sent(t, id) {
				t.Error("the message was not sent when it came due")
			}
		})
	}
}

func TestACopyThatCouldMeanTwoMessagesHoldsNeither(t *testing.T) {
	t.Parallel()
	t.Run("two scheduled", func(t *testing.T) {
		t.Parallel()
		h := setupHandSent(t)
		first, second := h.schedule(t, nil), h.schedule(t, nil)
		h.capture(t, h.copyOf(t, second, time.Minute))
		h.wantWaiting(t, first)
		h.wantWaiting(t, second)
	})
	for _, handedOver := range []bool{false, true} {
		t.Run(map[bool]string{false: "one waiting delivery", true: "one delivery with the provider"}[handedOver], func(t *testing.T) {
			t.Parallel()
			h := setupHandSent(t)
			chosen := AnyMap{"from_connection_id": h.mailbox.String()}
			fired, waiting := h.schedule(t, chosen), h.schedule(t, chosen)
			h.fireDue(t, fired)
			delivery, _ := h.deliveryFor(t, h.releasedActivity(t, fired))
			if handedOver {
				h.inWorkspace(t, `UPDATE comms_outbound SET handover_at = now() WHERE id = $1`, delivery)
			}
			h.capture(t, h.copyOf(t, waiting, time.Minute))
			h.wantWaiting(t, waiting)
			if row := h.readScheduled(t, fired); row.DeliveryStatus != "in_progress" {
				t.Errorf("the fired message reads %q, want it still in progress", row.DeliveryStatus)
			}
		})
	}
}

// park ends a fired message's delivery the way the dispatcher does.
type park func(context.Context, *comms.Store, ids.UUID) error

func givenUp(ctx context.Context, store *comms.Store, delivery ids.UUID) error {
	return store.Park(ctx, delivery, "retry ladder exhausted")
}

func (h handSentEnv) fireAndPark(t *testing.T, id ids.UUID, end park) {
	t.Helper()
	h.fireDue(t, id)
	delivery, _ := h.deliveryFor(t, h.releasedActivity(t, id))
	now := clocktest.Now(t)
	if err := end(h.privacyAdmin(t), comms.NewStore(h.DB(), func() time.Time { return now }, activities.NewStore(h.DB())), delivery); err != nil {
		t.Fatalf("parking the delivery: %v", err)
	}
}

func (h handSentEnv) wantDelivery(t *testing.T, id ids.UUID, want string) {
	t.Helper()
	if row := h.readScheduled(t, id); row.DeliveryStatus != want {
		t.Errorf("the fired message reads %q, want %q", row.DeliveryStatus, want)
	}
}

// Mutation: drop the settled check, and the second sync stops the parked delivery too.
func TestADeliveryGivenUpOnDoesNotMakeAWaitingMessageAmbiguous(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	chosen := AnyMap{"from_connection_id": h.mailbox.String()}
	parked, waiting := h.schedule(t, chosen), h.schedule(t, chosen)
	h.fireAndPark(t, parked, givenUp)
	sentCopy := h.copyOf(t, waiting, time.Minute)

	h.capture(t, sentCopy)
	h.wantHeld(t, waiting)
	h.capture(t, sentCopy)
	h.wantDelivery(t, parked, "parked")

	h.rescheduleTo(t, waiting, clocktest.Now(t).Add(3*time.Hour))
	h.capture(t, sentCopy)
	h.wantDelivery(t, parked, "parked")
	mustCall(t, h.AppEnv, http.MethodPost, "/v1/scheduled-sends/"+waiting.String()+"/cancel", nil, http.StatusNoContent, nil)
	h.capture(t, sentCopy)
	h.wantDelivery(t, parked, "parked")
}

func TestADeliveryThatMayHaveLeftLeavesTheWaitingMessageAlone(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]park{
		"handed over, then given up": func(ctx context.Context, store *comms.Store, delivery ids.UUID) error {
			if err := store.MarkHandover(ctx, delivery); err != nil {
				return err
			}
			return givenUp(ctx, store, delivery)
		},
		"accepted, receipt lost": func(ctx context.Context, store *comms.Store, delivery ids.UUID) error {
			return store.ParkTransmitted(ctx, delivery, "the receipt could not be recorded", "provider-1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := setupHandSent(t)
			chosen := AnyMap{"from_connection_id": h.mailbox.String()}
			parked, waiting := h.schedule(t, chosen), h.schedule(t, chosen)
			h.fireAndPark(t, parked, end)
			h.capture(t, h.copyOf(t, waiting, time.Minute))
			h.wantWaiting(t, waiting)
		})
	}
}

func TestACopySettlesOneOfAHeldMessageAndTheDeliveriesGivenUpOn(t *testing.T) {
	t.Parallel()
	for _, deliveries := range []int{1, 2} {
		t.Run(fmt.Sprintf("%d given up", deliveries), func(t *testing.T) {
			t.Parallel()
			h := setupHandSent(t)
			chosen := AnyMap{"from_connection_id": h.mailbox.String()}
			var parked []ids.UUID
			for range deliveries {
				id := h.schedule(t, chosen)
				h.fireAndPark(t, id, givenUp)
				parked = append(parked, id)
			}
			held := h.schedule(t, chosen)
			h.setDueAt(t, held, clocktest.Now(t).Add(-2*time.Hour))
			h.fire(t, held)
			sentCopy := h.copyOf(t, held, time.Minute)

			h.capture(t, sentCopy)
			h.capture(t, sentCopy)
			// One delivery takes the copy. Two are ambiguous, so the held message notes it.
			alone := deliveries == 1
			for _, id := range parked {
				h.wantDelivery(t, id, map[bool]string{true: "sent_by_hand", false: "parked"}[alone])
			}
			if noted, _ := h.handSentMarks(t, held); noted == alone {
				t.Errorf("the held message notes the copy: %v, want %v", noted, !alone)
			}
		})
	}
}

// Mutation: keep the mark in the payload, and the second refusal finds no twin.
func TestARefusedMessageWithANotedCopyIsStillHeldOnce(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	h.withdrawConsent(t)
	refuse := func() {
		if status, code, _ := h.send(t); status != http.StatusConflict {
			t.Fatalf("sending to a contact who withdrew → %d %q, want 409", status, code)
		}
	}
	refuse()
	id := uuidOf(t, heldSends(t, h.AppEnv)[0].id)
	sentCopy := h.copyOf(t, id, time.Minute)
	sentCopy.Subject = "Re: Inbound question"
	h.capture(t, sentCopy)
	refuse()

	if held := heldSends(t, h.AppEnv); len(held) != 1 {
		t.Errorf("%d held messages after the same send was refused twice, want 1", len(held))
	}
	if reviews := openReviews(t, h.AppEnv); len(reviews) != 1 {
		t.Errorf("%d reviews after the same send was refused twice, want 1", len(reviews))
	}
	if seen, _ := h.handSentMarks(t, id); !seen {
		t.Error("the refused message does not record the copy, so the counts above prove nothing")
	}
}

func TestSendAnywayLaterOutlastsACopyItsAuthorReviewed(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	id := h.schedule(t, nil)
	h.withdrawConsent(t)
	h.fireDue(t, id)
	body := confirmationFor(t, h.AppEnv, h.liveReviewFor(t, id))
	body["scheduled_at"], body["scheduled_tz"] = momentIn(time.Hour), "UTC"
	if status := h.Call(t, "POST", "/v1/communication-reviews/"+h.liveReviewFor(t, id)+"/direct-send", body, nil, nil); status != http.StatusAccepted {
		t.Fatalf("Send anyway later → %d, want 202", status)
	}
	h.capture(t, h.copyOf(t, id, time.Minute))
	h.wantHeld(t, id)
	h.rescheduleTo(t, id, clocktest.Now(t).Add(3*time.Hour))
	h.fireDue(t, id)
	if deliveries, authority := h.deliveriesUnderAuthority(t); deliveries != 1 || authority != "instruction" {
		t.Errorf("%d deliveries under %q, want 1 under the recorded instruction", deliveries, authority)
	}
}

func (h handSentEnv) handSentMarks(t *testing.T, id ids.UUID) (seen, reviewed bool) {
	t.Helper()
	if err := h.Owner.QueryRow(t.Context(), `
		SELECT sent_by_hand_at IS NOT NULL, sent_by_hand_reviewed_at IS NOT NULL
		  FROM scheduled_send WHERE id = $1`, id).Scan(&seen, &reviewed); err != nil {
		t.Fatalf("reading the marks: %v", err)
	}
	return seen, reviewed
}

func TestErasingTheRecipientClearsWhenACopyWasSent(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	id := h.schedule(t, nil)
	first := h.copyOf(t, id, time.Minute)
	h.capture(t, first)
	h.rescheduleTo(t, id, clocktest.Now(t).Add(3*time.Hour))
	newer := first
	newer.SentAt = first.SentAt.Add(time.Hour)
	h.capture(t, newer)
	if seen, reviewed := h.handSentMarks(t, id); !seen || !reviewed {
		t.Fatalf("before the erasure: seen %v, reviewed %v, want both", seen, reviewed)
	}
	h.eraseTheRecipient(t)
	if seen, reviewed := h.handSentMarks(t, id); seen || reviewed {
		t.Errorf("after the erasure: seen %v, reviewed %v, want neither", seen, reviewed)
	}
}

func TestACopySeenWhileHeldForAnotherReasonHoldsTheMessageWhenDue(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	id := h.schedule(t, nil)
	h.setDueAt(t, id, clocktest.Now(t).Add(-2*time.Hour))
	h.fire(t, id)
	sentCopy := h.copyOf(t, id, time.Minute)
	h.capture(t, sentCopy)
	h.wantStatus(t, id, activities.ScheduledStatusHeld, activities.HeldMissedWindow)

	h.rescheduleTo(t, id, clocktest.Now(t).Add(3*time.Hour))
	h.fireDue(t, id)
	h.wantHeld(t, id)
	if _, carded := h.heldCardFor(t, id); !carded {
		t.Error("the message held when due raised no card in its author's inbox")
	}

	h.rescheduleTo(t, id, clocktest.Now(t).Add(3*time.Hour))
	h.capture(t, sentCopy)
	h.wantWaiting(t, id)
	h.fireDue(t, id)
	if !h.sent(t, id) {
		t.Error("the message its author released was not sent")
	}
}

func TestAReleasedMessageIsHeldOnlyByANewerCopy(t *testing.T) {
	t.Parallel()
	for name, release := range map[string]func(*testing.T, handSentEnv, ids.UUID){
		"rescheduled": func(t *testing.T, h handSentEnv, id ids.UUID) {
			h.rescheduleTo(t, id, clocktest.Now(t).Add(3*time.Hour))
		},
		"card accepted": func(t *testing.T, h handSentEnv, id ids.UUID) {
			card, _ := h.heldCardFor(t, id)
			if status := h.Call(t, "POST", "/v1/approvals/"+card.ID+"/approve", AnyMap{}, nil, nil); status != http.StatusOK {
				t.Fatalf("accepting the card → %d, want 200", status)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := setupHandSent(t)
			chosen := AnyMap{"from_connection_id": h.mailbox.String()}
			id := h.schedule(t, chosen)
			first := h.copyOf(t, id, time.Minute)
			h.capture(t, first)
			release(t, h, id)
			h.capture(t, first)
			h.wantWaiting(t, id)

			newer := first
			newer.SentAt = first.SentAt.Add(time.Hour)
			h.capture(t, newer)
			h.wantHeld(t, id)

			release(t, h, id)
			h.fireDue(t, id)
			h.capture(t, newer)
			if row := h.readScheduled(t, id); row.DeliveryStatus != "in_progress" {
				t.Errorf("the released message reads %q, want it on its way", row.DeliveryStatus)
			}
		})
	}
}

func TestACopySentBeforeTheFireButCapturedAfterStopsTheDelivery(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	id := h.schedule(t, AnyMap{"from_connection_id": h.mailbox.String()})
	sentCopy := h.copyOf(t, id, time.Millisecond)
	h.fireDue(t, id)
	h.capture(t, sentCopy)
	if row := h.readScheduled(t, id); row.DeliveryStatus != "sent_by_hand" {
		t.Errorf("the fired message reads %q, want sent_by_hand", row.DeliveryStatus)
	}
}

func TestACopySentBeforeAHeldMessageWasSentAnywayLeavesItsDelivery(t *testing.T) {
	t.Parallel()
	h := setupHandSent(t)
	id := h.schedule(t, AnyMap{"from_connection_id": h.mailbox.String()})
	h.withdrawConsent(t)
	h.fireDue(t, id)
	h.wantStatus(t, id, activities.ScheduledStatusHeld, activities.HeldConsentWithdrawn)
	sentCopy, review := h.copyOf(t, id, time.Millisecond), h.liveReviewFor(t, id)
	// Seen while the review stands: the note must not void what the author confirms.
	confirmation := confirmationFor(t, h.AppEnv, review)
	h.capture(t, sentCopy)
	if status := h.Call(t, "POST", "/v1/communication-reviews/"+review+"/direct-send", confirmation, nil, nil); status != http.StatusCreated {
		t.Fatalf("sending it anyway → %d, want 201", status)
	}
	h.inWorkspace(t, `UPDATE comms_outbound SET connection_id = $1`, h.mailbox)
	h.capture(t, sentCopy)
	if row := h.readScheduled(t, id); row.DeliveryStatus != "in_progress" {
		t.Errorf("the message sent anyway reads %q, want it on its way", row.DeliveryStatus)
	}
}

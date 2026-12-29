// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package bounceresend_test

import (
	"testing"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// copyState is what the rep's History reads for one saved copy.
func (f bounceFixture) copyState(t *testing.T, activity ids.UUID) activities.EmailRowState {
	t.Helper()
	var states map[ids.UUID]activities.EmailRowState
	if err := database.WithTx(f.rep, f.e.Pool, func(tx pgx.Tx) error {
		var err error
		states, err = activities.EmailStatesFor(f.rep, tx, []ids.UUID{activity}, clocktest.Now(t))
		return err
	}); err != nil {
		t.Fatalf("reading the copy's state: %v", err)
	}
	return states[activity]
}

// The bounced copy waits for no reply. Once Send again delivers its repeat,
// the copy answers with the repeat's delivery and reads as sent. The repeat
// is the thread's newest mail, so the thread waits on it.
func TestADeliveredSendAgainMakesTheBouncedCopyReadAsSent(t *testing.T) {
	t.Parallel()
	f := newBounceFixture(t)
	original := ids.MustParse(f.e.WsScalar(t, `SELECT activity_id::text FROM comms_outbound WHERE id = $1`, f.bounceID))
	if state := f.copyState(t, original); state.Move != commonapi.EmailSummaryMoveNone {
		t.Fatalf("the bounced copy reads %q, want it waiting on nobody", state.Move)
	}

	sent, err := f.svc.SendAgain(f.rep, f.bounceID, correctedAddress)
	if err != nil {
		t.Fatalf("SendAgain: %v", err)
	}
	if state := f.copyState(t, original); state.Move != commonapi.EmailSummaryMoveNone || state.Delivery.BouncedAt == nil {
		t.Fatalf("with the repeat on its way the copy reads %q (bounced at %v), want it still bounced", state.Move, state.Delivery.BouncedAt)
	}

	repeat := ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound WHERE activity_id = $1`, ids.UUID(sent.Id)))
	if err := f.svc.Bounces.RecordSent(f.rep, repeat, connector.SendReceipt{ProviderMessageID: "repeat-1"}); err != nil {
		t.Fatalf("recording the repeat sent: %v", err)
	}
	if move := f.copyState(t, ids.UUID(sent.Id)).Move; move != commonapi.EmailSummaryMoveWaitingForThem {
		t.Errorf("the delivered repeat reads %q, want it waiting for their reply", move)
	}
	state := f.copyState(t, original)
	if state.Delivery.Status != "sent" || state.Delivery.BouncedAt != nil || state.Delivery.SentAt == nil {
		t.Errorf("after the repeat arrived the copy's delivery is %+v, want the repeat's sent delivery", state.Delivery)
	}
}

func TestASendAgainWhoseReceiptWasLostAnswersForTheBouncedCopy(t *testing.T) {
	t.Parallel()
	for name, providerID := range map[string]string{"with the provider's id": "repeat-1", "with an empty id": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newBounceFixture(t)
			original := ids.MustParse(f.e.WsScalar(t, `SELECT activity_id::text FROM comms_outbound WHERE id = $1`, f.bounceID))
			sent, err := f.svc.SendAgain(f.rep, f.bounceID, correctedAddress)
			if err != nil {
				t.Fatalf("SendAgain: %v", err)
			}
			repeat := ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound WHERE activity_id = $1`, ids.UUID(sent.Id)))
			if err := f.svc.Bounces.ParkTransmitted(f.rep, repeat, "receipt not written", providerID); err != nil {
				t.Fatalf("closing the repeat without its receipt: %v", err)
			}
			state := f.copyState(t, original).Delivery
			if state.Status != "sent" || state.BouncedAt != nil || state.SentAt != nil {
				t.Errorf("the first copy's delivery is %+v, want the repeat's: sent, with no moment and no bounce", state)
			}
		})
	}
}

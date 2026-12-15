// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package comms

// A sender may cancel a mail delivery only while no attempt may have put it on
// the wire. The senders here have the Gmail and Graph shape. Their retries
// detect a prior send, so only the handover marker can refuse the cancel.

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func (e *storeEnv) handoverDispatcher(sender connector.EmailSender, gate ConsentGate) *Dispatcher {
	return NewDispatcher(e.store,
		fakeResolver{sender: sender, granted: []string{sendScope}}, liveSeat(), nil, gate,
		nil, func() time.Time { return e.clockValue }, time.Hour, 10)
}

func (e *storeEnv) cancelBySender(id ids.UUID) error {
	return e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		_, err := e.store.StopBySenderTx(e.ctx, tx, id)
		return err
	})
}

func (e *storeEnv) handedOver(t *testing.T, id ids.UUID) bool {
	t.Helper()
	var marked bool
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT handover_at IS NOT NULL FROM comms_outbound WHERE id = $1`, id).Scan(&marked)
	}); err != nil {
		t.Fatalf("reading the handover marker: %v", err)
	}
	return marked
}

func TestASenderCannotCancelAMailWhoseProviderAnswerWasLost(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.stage(t, e.baseInput(e.activity, "msg-answer-lost@example.com"))
	sender := &fakeSender{err: fmt.Errorf("gmail: decoding /messages/send: %w", connector.ErrUnreachable)}

	if outcome, _, _ := e.handoverDispatcher(sender, &stubConsent{}).DispatchWithWait(e.ctx, id); outcome != OutcomeRetry {
		t.Fatalf("dispatch → %v, want the delivery back on the ladder", outcome)
	}
	if !e.handedOver(t, id) {
		t.Fatal("no handover marker after an attempt that reached the provider")
	}
	if err := e.cancelBySender(id); !errors.Is(err, ErrTerminal) {
		t.Fatalf("cancel = %v, want ErrTerminal: the provider may already hold this mail", err)
	}
	if status, _, _ := e.deliveryRow(t, id); status != StatusPending {
		t.Errorf("status = %q after a refused cancel, want pending so the retry's lookup can settle it", status)
	}
}

func TestASenderMayCancelAMailTheProviderThrottled(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.stage(t, e.baseInput(e.activity, "msg-throttled-cancel@example.com"))
	sender := &fakeSender{err: &connector.RateLimitedError{RetryAfter: time.Minute}}

	if outcome, _, _ := e.handoverDispatcher(sender, &stubConsent{}).DispatchWithWait(e.ctx, id); outcome != OutcomePostponed {
		t.Fatalf("dispatch → %v, want postponed by the provider's interval", outcome)
	}
	if e.handedOver(t, id) {
		t.Fatal("the handover marker survived a refusal that proves nothing left")
	}
	if err := e.cancelBySender(id); err != nil {
		t.Fatalf("cancel = %v, want it admitted", err)
	}
}

func TestARefusedCredentialRetractsTheHandoverAsItParks(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.stage(t, e.baseInput(e.activity, "msg-credential-refused@example.com"))
	sender := &fakeSender{err: fmt.Errorf("gmail: send: %w", connector.ErrAuthRejected)}

	if outcome, _, _ := e.handoverDispatcher(sender, &stubConsent{}).DispatchWithWait(e.ctx, id); outcome != OutcomeParked {
		t.Fatalf("dispatch → %v, want parked on a refused credential", outcome)
	}
	if e.handedOver(t, id) {
		t.Error("a parked delivery the provider refused still reads as handed over")
	}
}

func TestASenderMayCancelAfterAFaultBeforeTheWire(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.stage(t, e.baseInput(e.activity, "msg-before-wire@example.com"))
	sender := &fakeSender{}

	if outcome, _, _ := e.handoverDispatcher(sender, &stubConsent{readyErr: errors.New("lease unavailable")}).DispatchWithWait(e.ctx, id); outcome != OutcomeRetry {
		t.Fatalf("dispatch → %v, want a retry", outcome)
	}
	if sender.calls != 0 || e.handedOver(t, id) {
		t.Fatalf("calls=%d handedOver=%v, want no transmission and no marker", sender.calls, e.handedOver(t, id))
	}
	if err := e.cancelBySender(id); err != nil {
		t.Fatalf("cancel = %v, want it admitted for a mail that never reached the provider", err)
	}
}

// cancelDuringSendSender tries the sender's cancel while the provider call
// runs. A cancel that takes the lease after the provider accepted the mail,
// and before the receipt is written, sees the same row.
type cancelDuringSendSender struct {
	fakeSender
	env       *storeEnv
	id        ids.UUID
	cancelErr error
}

func (c *cancelDuringSendSender) SendEmail(ctx context.Context, auth connector.Auth, m connector.EmailMessage) (connector.SendReceipt, error) {
	c.cancelErr = c.env.cancelBySender(c.id)
	return c.fakeSender.SendEmail(ctx, auth, m)
}

func TestACancelBetweenAcceptanceAndReceiptIsRefused(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.stage(t, e.baseInput(e.activity, "msg-narrow-window@example.com"))
	sender := &cancelDuringSendSender{env: e, id: id}

	if outcome, _, err := e.handoverDispatcher(sender, &stubConsent{}).DispatchWithWait(e.ctx, id); outcome != OutcomeSent {
		t.Fatalf("dispatch → %v (%v), want sent: the receipt must not find the row cancelled", outcome, err)
	}
	if !errors.Is(sender.cancelErr, ErrTerminal) {
		t.Errorf("cancel during the provider call = %v, want ErrTerminal", sender.cancelErr)
	}
	if status, _, _ := e.deliveryRow(t, id); status != StatusSent {
		t.Errorf("status = %q, want sent", status)
	}
}

// An IMAP mailbox cannot find a prior send, so its user mail row carries the
// in-flight marker, and the schema must take it.
func TestAUserMailRowTakesTheInFlightMarkerAndRefusesCancel(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.stage(t, e.baseInput(e.activity, "msg-imap-inflight@example.com"))

	if err := e.store.MarkInFlight(e.ctx, id); err != nil {
		t.Fatalf("MarkInFlight on a user mail row: %v", err)
	}
	if !e.handedOver(t, id) {
		t.Error("MarkInFlight left no handover marker")
	}
	if err := e.cancelBySender(id); !errors.Is(err, ErrTerminal) {
		t.Fatalf("cancel = %v, want ErrTerminal once the mail is in flight", err)
	}
}

func TestAMailboxWithoutAPriorSendLookupDelivers(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.stage(t, e.baseInput(e.activity, "msg-imap-sends@example.com"))
	sender := &noLookupSender{}

	if outcome, _, err := e.handoverDispatcher(sender, &stubConsent{}).DispatchWithWait(e.ctx, id); outcome != OutcomeSent {
		t.Fatalf("dispatch → %v (%v), want sent: the in-flight write must not be refused", outcome, err)
	}
	if sender.calls != 1 {
		t.Errorf("calls = %d, want one transmission", sender.calls)
	}
}

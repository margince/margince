// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestOnlyAnAnswerThatProvesNothingLeftClearsTheHandover(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"credential refused", fmt.Errorf("gmail: send: %w", connector.ErrAuthRejected), true},
		{"rate limited", &connector.RateLimitedError{Status: 429}, true},
		{"recipient refused", connector.ErrRecipientUnreachable, true},
		{"files refused", connector.ErrFilesNotCarried, true},
		{"provider unreachable", fmt.Errorf("gmail: /messages/send: %w", connector.ErrUnreachable), false},
		{"response body unreadable", fmt.Errorf("gmail: decoding /messages/send: %w", connector.ErrUnreachable), false},
		{"transport fault with no class", errors.New("connection reset by peer"), false},
		{"outcome unknown", connector.ErrSendOutcomeUnknown, false},
		{"refusal after the handoff deadline", errors.Join(connector.ErrAuthRejected, connector.ErrSendOutcomeUnknown), false},
		{"no failure", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := provesNothingLeft(tc.err); got != tc.want {
				t.Errorf("provesNothingLeft(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestAMailSendWhoseAnswerWasLostKeepsItsHandover(t *testing.T) {
	store := &fakeStore{delivery: liveDelivery()}
	sender := &fakeSender{err: fmt.Errorf("gmail: decoding /messages/send: %w", connector.ErrUnreachable)}
	d := newTestDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}}, &stubConsent{})

	outcome, _ := dispatch(context.Background(), d, store.delivery.ID)
	if outcome != OutcomeRetry || sender.calls != 1 {
		t.Fatalf("outcome=%s calls=%d, want one transmission back on the ladder", outcome, sender.calls)
	}
	if !store.handedOver {
		t.Error("the handover marker was cleared after an answer that does not prove the mail stayed; Cancel would archive a mail Gmail may hold")
	}
	if store.marked != 0 {
		t.Errorf("a seam with a prior-send lookup was marked in flight %d time(s)", store.marked)
	}
}

func TestARefusedCredentialRetractsTheHandover(t *testing.T) {
	store := &fakeStore{delivery: liveDelivery()}
	sender := &fakeSender{err: fmt.Errorf("gmail: send: %w", connector.ErrAuthRejected)}
	d := newTestDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}}, &stubConsent{})

	if outcome, _ := dispatch(context.Background(), d, store.delivery.ID); outcome != OutcomeParked {
		t.Fatalf("outcome=%s, want parked on a refused credential", outcome)
	}
	if store.handedOver {
		t.Error("the handover marker survived a refusal that proves nothing left")
	}
}

func TestAFaultBeforeTheWireNeverSetsTheHandover(t *testing.T) {
	store := &fakeStore{delivery: liveDelivery()}
	sender := &fakeSender{}
	d := newTestDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}}, &stubConsent{readyErr: errors.New("lease unavailable")})

	if outcome, _ := dispatch(context.Background(), d, store.delivery.ID); outcome != OutcomeRetry || sender.calls != 0 {
		t.Fatalf("outcome=%s calls=%d, want a retry before any transmission", outcome, sender.calls)
	}
	if store.handedOver {
		t.Error("the handover marker was set for an attempt that never reached the provider; its sender could no longer cancel")
	}
}

// handoverWitness is a mail sender that records whether the handover marker
// was already set when the provider call began.
type handoverWitness struct {
	fakeSender
	store       *fakeStore
	markedFirst bool
}

func (w *handoverWitness) SendEmail(ctx context.Context, auth connector.Auth, m connector.EmailMessage) (connector.SendReceipt, error) {
	w.markedFirst = w.store.handedOver
	return w.fakeSender.SendEmail(ctx, auth, m)
}

// A cancel that takes the lease between the provider's acceptance and the
// receipt write must find the marker, so it is set before the call.
func TestTheHandoverIsMarkedBeforeTheProviderCall(t *testing.T) {
	store := &fakeStore{delivery: liveDelivery()}
	sender := &handoverWitness{store: store}
	d := newTestDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}}, &stubConsent{})

	if outcome, _ := dispatch(context.Background(), d, store.delivery.ID); outcome != OutcomeSent {
		t.Fatalf("outcome=%s, want sent", outcome)
	}
	if !sender.markedFirst {
		t.Error("the provider was called before the handover marker was set")
	}
}

func TestAMailboxWithoutAPriorSendLookupIsMarkedBothWays(t *testing.T) {
	store := &fakeStore{delivery: liveDelivery()}
	sender := &noLookupSender{fakeSender: fakeSender{err: fmt.Errorf("imap: %w", connector.ErrUnreachable)}}
	d := newTestDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}}, &stubConsent{})

	if outcome, _ := dispatch(context.Background(), d, store.delivery.ID); outcome != OutcomeRetry {
		t.Fatalf("outcome=%s, want a retry", outcome)
	}
	if store.marked != 1 || !store.handedOver {
		t.Errorf("marked=%d handedOver=%v, want the in-flight and handover markers both set", store.marked, store.handedOver)
	}
}

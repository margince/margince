// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The seat gate runs before consent, attachment reads and pacing. A deactivation
// that commits after it must still stop the message, so the seat is asked once
// more right before the provider call.

// scriptedSeats answers each ActiveSeat call from a list, and repeats the last
// answer. Its first answer is the early gate's, its second the last check's.
type scriptedSeats struct {
	answers []stubSeats
	asked   *int
}

func (s scriptedSeats) ActiveSeat(context.Context, ids.UserID) (bool, string, error) {
	answer := s.answers[min(*s.asked, len(s.answers)-1)]
	*s.asked++
	return answer.active, answer.reason, answer.err
}

func seatedUntilTheWire(then stubSeats) scriptedSeats {
	return scriptedSeats{answers: []stubSeats{liveSeat(), then}, asked: new(int)}
}

const (
	deactivatedReason = "the sender's account is no longer active; a deactivated user's mailbox may not transmit staged messages"
	readOnlyReason    = "the sender holds a read-only seat; a read seat may not transmit staged messages"
)

func TestASeatDeactivatedAfterTheEarlyGateStopsAMailBeforeTheWire(t *testing.T) {
	for name, then := range map[string]stubSeats{
		"deactivated or departed": {active: false, reason: deactivatedReason},
		"downgraded to read":      {active: false, reason: readOnlyReason},
	} {
		t.Run(name, func(t *testing.T) {
			sender := &fakeSender{}
			store := &fakeStore{delivery: liveDelivery()}
			seats := seatedUntilTheWire(then)
			d := newSeatedDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}}, seats, &stubConsent{})

			got, err := dispatch(context.Background(), d, store.delivery.ID)
			if err != nil {
				t.Fatalf("Dispatch: %v", err)
			}
			if got != OutcomeParked || sender.calls != 0 {
				t.Errorf("outcome=%v calls=%d, want OutcomeParked/0", got, sender.calls)
			}
			if store.parked != then.reason {
				t.Errorf("parked reason = %q, want the seat authority's own %q", store.parked, then.reason)
			}
			if store.marked != 0 {
				t.Errorf("the at-most-once marker was set %d times for a message that never left", store.marked)
			}
			if *seats.asked != 2 {
				t.Errorf("the seat was asked %d times, want the early gate and the last check", *seats.asked)
			}
		})
	}
}

func TestASeatDeactivatedAfterTheEarlyGateStopsAChannelMessageBeforeTheWire(t *testing.T) {
	sender := &stubMessageSender{}
	store := &fakeStore{delivery: channelDelivery()}
	d := newSeatedDispatcher(store, fakeResolver{channel: sender}, seatedUntilTheWire(stubSeats{reason: deactivatedReason}), &stubConsent{})

	got, err := dispatch(context.Background(), d, store.delivery.ID)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if got != OutcomeParked || sender.calls != 0 {
		t.Errorf("outcome=%v calls=%d, want OutcomeParked/0", got, sender.calls)
	}
	if !strings.Contains(store.parked, "no longer active") {
		t.Errorf("parked reason = %q, want the deactivation reason", store.parked)
	}
}

func TestAFailedLastSeatCheckRetriesInsteadOfParking(t *testing.T) {
	sender := &fakeSender{}
	store := &fakeStore{delivery: liveDelivery()}
	d := newSeatedDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}},
		seatedUntilTheWire(stubSeats{err: errors.New("identity store timeout")}), &stubConsent{})

	got, _ := dispatch(context.Background(), d, store.delivery.ID)
	if got != OutcomeRetry || store.parked != "" || sender.calls != 0 {
		t.Errorf("outcome=%v parked=%q calls=%d, want an unsent retry", got, store.parked, sender.calls)
	}
}

func TestALiveSeatSendsAfterBothChecks(t *testing.T) {
	sender := &fakeSender{}
	store := &fakeStore{delivery: liveDelivery()}
	seats := seatedUntilTheWire(liveSeat())
	d := newSeatedDispatcher(store, fakeResolver{sender: sender, granted: []string{sendScope}}, seats, &stubConsent{})

	got, _ := dispatch(context.Background(), d, store.delivery.ID)
	if got != OutcomeSent || sender.calls != 1 || *seats.asked != 2 {
		t.Errorf("outcome=%v calls=%d asked=%d, want sent once after two seat checks", got, sender.calls, *seats.asked)
	}
}

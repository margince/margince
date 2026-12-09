// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package bounceresend_test

// "Send again" and "Discard" on a scheduled message whose delivery the send
// checks parked. The message is scheduled, fired and parked by the writers
// production runs.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const footerRefusal = "1 of 1 recipients are not authorized for this message (footer_incomplete)"

// noAlarm arms nothing: each case fires the message itself.
type noAlarm struct{}

func (noAlarm) ScheduleTx(context.Context, pgx.Tx, ids.UUID, time.Time) error { return nil }

// parkedFixture is a rep's scheduled message that fired and whose delivery
// the send checks parked.
type parkedFixture struct {
	bounceFixture
	scheduled ids.UUID
}

// Scheduling and the fire check the message under the sender's stored role,
// so the rep is given one.
func newParkedFixture(t *testing.T) parkedFixture {
	t.Helper()
	f, anchor := newSendFixture(t)
	f.e.WsExec(t, `INSERT INTO role_assignment (role_id, user_id) SELECT r.id, $1 FROM role r WHERE r.key = 'rep'`, f.e.Rep1)
	later := activities.SendSchedule{At: clocktest.Now(t).Add(2 * time.Hour), TZ: "Europe/Berlin"}
	out, err := f.svc.Sends.SendOrSchedule(f.rep, activities.FromActivity(anchor), retrofitQuote(), &later, f.svc.Gate, f.svc.Delivery, noAlarm{})
	if err != nil || out.Scheduled == nil {
		t.Fatalf("scheduling the message: %+v, %v", out, err)
	}
	p := parkedFixture{bounceFixture: f, scheduled: out.Scheduled.ID}
	f.e.WsExec(t, `UPDATE scheduled_send SET scheduled_at = now() - interval '1 minute' WHERE id = $1`, p.scheduled)
	if err := compose.DriveScheduledSendForTest(context.Background(), f.e.Pool, f.e.WS, p.scheduled,
		compose.SendOrigin{PublicBaseURL: "https://mail.example.test"}); err != nil {
		t.Fatalf("firing the message: %v", err)
	}
	p.park(t, p.deliveryOf(t), footerRefusal)
	return p
}

func (p parkedFixture) deliveryOf(t *testing.T) ids.UUID {
	t.Helper()
	return ids.MustParse(p.e.WsScalar(t, `SELECT delivery_id::text FROM scheduled_send WHERE id = $1`, p.scheduled))
}

// park gives a delivery up the way the dispatcher does when a check refuses it.
func (p parkedFixture) park(t *testing.T, delivery ids.UUID, reason string) {
	t.Helper()
	worker := compose.SendWorkerContext(context.Background(), p.e.WS)
	if err := compose.NewMailDeliveryStore(p.e.Pool, nil).Park(worker, delivery, reason); err != nil {
		t.Fatalf("parking the delivery: %v", err)
	}
}

func (p parkedFixture) read(t *testing.T) activities.ScheduledSend {
	t.Helper()
	row, err := p.svc.Sends.GetScheduledSend(p.rep, p.scheduled)
	if err != nil {
		t.Fatalf("reading the scheduled message: %v", err)
	}
	return row
}

func TestAParkedScheduledMessageIsSentAgainOnceAndReadsTheRepeat(t *testing.T) {
	t.Parallel()
	p := newParkedFixture(t)
	parked := p.read(t)
	if parked.DeliveryStatus != "parked" || parked.DeliveryOutcome != footerRefusal || !parked.CanSendAgain {
		t.Fatalf("parked row = %q %q can_send_again=%v, want parked with its reason and Send again offered",
			parked.DeliveryStatus, parked.DeliveryOutcome, parked.CanSendAgain)
	}

	again, err := p.svc.SendScheduledAgain(p.rep, p.scheduled)
	if err != nil {
		t.Fatalf("SendScheduledAgain: %v", err)
	}
	if again.Status != activities.ScheduledStatusReleased || again.DeliveryStatus != "in_progress" || again.CanSendAgain {
		t.Errorf("after Send again the row reads %q %q can_send_again=%v, want released and in progress, offered no more",
			again.Status, again.DeliveryStatus, again.CanSendAgain)
	}
	assertDelivered(t, p.e, 2, "the parked send and its repeat")
	repeat := ids.MustParse(p.e.WsScalar(t, `SELECT id::text FROM comms_outbound WHERE resent_from = $1`, p.deliveryOf(t)))
	if again.ActivityID.String() != p.e.WsScalar(t, `SELECT activity_id::text FROM comms_outbound WHERE id = $1`, repeat) {
		t.Errorf("the row opens activity %s, want the repeat's saved copy", again.ActivityID)
	}
	if _, err := p.svc.SendScheduledAgain(p.rep, p.scheduled); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a second Send again = %v, want not found", err)
	}

	// The checks refuse the repeat too: the row stays parked with the new
	// reason, and a repeat is not sent again.
	p.park(t, repeat, "the retry ladder is exhausted after 5 attempts")
	reparked := p.read(t)
	if reparked.DeliveryStatus != "parked" || reparked.DeliveryOutcome != "the retry ladder is exhausted after 5 attempts" || reparked.CanSendAgain {
		t.Errorf("a parked repeat reads %q %q can_send_again=%v, want parked with the new reason and no Send again",
			reparked.DeliveryStatus, reparked.DeliveryOutcome, reparked.CanSendAgain)
	}
	if _, err := p.svc.SendScheduledAgain(p.rep, p.scheduled); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("Send again on a parked repeat = %v, want not found", err)
	}
	assertDelivered(t, p.e, 2, "a refused repeat of a repeat")
}

func TestTwoPressesOfSendAgainOnAParkedMessageMakeOneDelivery(t *testing.T) {
	t.Parallel()
	p := newParkedFixture(t)
	results := make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			_, results[i] = p.svc.SendScheduledAgain(p.rep, p.scheduled)
		})
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("want exactly one press accepted, got %v", results)
	}
	assertDelivered(t, p.e, 2, "the parked send and exactly one repeat")
}

func TestDiscardingAParkedScheduledMessageClosesItAndKeepsTheDelivery(t *testing.T) {
	t.Parallel()
	p := newParkedFixture(t)
	if err := p.svc.Sends.CancelScheduledSend(p.rep, p.scheduled); err != nil {
		t.Fatalf("discarding: %v", err)
	}
	discarded := p.read(t)
	if discarded.Status != activities.ScheduledStatusCancelled || discarded.DeliveryStatus != "parked" {
		t.Errorf("a discarded message reads %q with delivery %q, want cancelled over its parked delivery",
			discarded.Status, discarded.DeliveryStatus)
	}
	if discarded.CanSendAgain {
		t.Error("a discarded message still offers Send again")
	}
	if _, err := p.svc.SendScheduledAgain(p.rep, p.scheduled); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("Send again after Discard = %v, want not found", err)
	}
	assertDelivered(t, p.e, 1, "a discard")
}

func TestASentMessageIsNotDiscarded(t *testing.T) {
	t.Parallel()
	p := newParkedFixture(t)
	if _, err := p.svc.SendScheduledAgain(p.rep, p.scheduled); err != nil {
		t.Fatalf("SendScheduledAgain: %v", err)
	}
	if err := p.svc.Sends.CancelScheduledSend(p.rep, p.scheduled); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Fatalf("discarding a message whose repeat is in flight = %v, want a conflict", err)
	}
}

func TestAnotherUsersParkedMessageIsNotFoundOnBothActions(t *testing.T) {
	t.Parallel()
	p := newParkedFixture(t)
	colleague := p.e.As(p.e.Rep2, []ids.UUID{p.e.Team1}, integration.SchedulerPerms)
	if _, err := p.svc.SendScheduledAgain(colleague, p.scheduled); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague's Send again = %v, want not found", err)
	}
	if err := p.svc.Sends.CancelScheduledSend(colleague, p.scheduled); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague's Discard = %v, want not found", err)
	}
	if row := p.read(t); row.Status != activities.ScheduledStatusReleased || row.DeliveryStatus != "parked" {
		t.Errorf("the rep's message reads %q %q after a colleague tried it, want it untouched", row.Status, row.DeliveryStatus)
	}
}

// The parked shape of the one rule: the sender's own parked message may be sent
// again, and one an agent wrote may not.
func TestOnlyAParkedMessageItsHumanSenderWroteIsASourceToSendAgain(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		as       func(bounceFixture) context.Context
		eligible bool
	}{
		{"the rep", func(f bounceFixture) context.Context { return f.rep }, true},
		{"an AI agent acting for the rep", func(f bounceFixture) context.Context {
			return f.e.AgentFor(t, f.e.Rep1, []ids.UUID{f.e.Team1}, integration.SchedulerPerms)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, anchor := newSendFixture(t)
			if _, err := f.svc.Sends.SendEmail(tc.as(f), activities.FromActivity(anchor), retrofitQuote(), f.svc.Gate, f.svc.Delivery); err != nil {
				t.Fatalf("the send: %v", err)
			}
			delivery := ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound`))
			parkedFixture{bounceFixture: f}.park(t, delivery, footerRefusal)
			_, err := f.svc.Bounces.ParkedResendSource(f.rep, delivery)
			if tc.eligible && err != nil {
				t.Fatalf("ParkedResendSource = %v, want the parked message", err)
			}
			if !tc.eligible && !errors.Is(err, apperrors.ErrNotFound) {
				t.Fatalf("ParkedResendSource = %v, want not found", err)
			}
		})
	}
}

func TestSendAgainAndDiscardAtOnceNeverBothWin(t *testing.T) {
	t.Parallel()
	p := newParkedFixture(t)
	var sendErr, discardErr error
	var wg sync.WaitGroup
	wg.Go(func() { _, sendErr = p.svc.SendScheduledAgain(p.rep, p.scheduled) })
	wg.Go(func() { discardErr = p.svc.Sends.CancelScheduledSend(p.rep, p.scheduled) })
	wg.Wait()
	switch {
	case sendErr == nil && discardErr == nil:
		t.Fatal("both Send again and Discard were accepted: a discarded message went out")
	case sendErr == nil:
		if !errors.Is(discardErr, apperrors.ErrVersionSkew) {
			t.Fatalf("Discard after the repeat = %v, want a conflict", discardErr)
		}
		assertDelivered(t, p.e, 2, "the parked send and its repeat")
	case discardErr == nil:
		if !errors.Is(sendErr, apperrors.ErrNotFound) {
			t.Fatalf("Send again after Discard = %v, want not found", sendErr)
		}
		assertDelivered(t, p.e, 1, "a discard that won")
	default:
		t.Fatalf("neither was accepted: send %v, discard %v", sendErr, discardErr)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// lanesUnderTest records each attempt it makes and holds those for slow.
func lanesUnderTest(slow ids.UUID, release chan struct{}, made chan<- attemptTarget) *firstAttempts {
	return newFirstAttempts(func(_ context.Context, t attemptTarget) {
		if t.subID == slow {
			<-release
		}
		made <- t
	}, slog.New(slog.DiscardHandler))
}

func TestASlowReceiverDelaysOnlyItsOwnFirstAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow, other := ids.NewV7(), ids.NewV7()
		release, made := make(chan struct{}), make(chan attemptTarget, 100)
		lanes := lanesUnderTest(slow, release, made)
		for n := range 20 {
			for _, sub := range []ids.UUID{slow, other} {
				if !lanes.submit(t.Context(), attemptTarget{subID: sub, priorAttempts: n}) {
					t.Fatal("an attempt within the bounds was turned away")
				}
			}
		}
		synctest.Wait()
		if len(made) != 20 {
			t.Fatalf("%d attempts were made beside the slow receiver, want the other subscription's 20", len(made))
		}
		close(release)
		synctest.Wait()
		next := map[ids.UUID]int{}
		for range len(made) {
			got := <-made
			if got.priorAttempts != next[got.subID] {
				t.Errorf("attempt %d of a subscription ran in place of %d", got.priorAttempts, next[got.subID])
			}
			next[got.subID]++
		}
		if next[slow] != 20 || next[other] != 20 || lanes.lanes != 0 {
			t.Errorf("made %d and %d attempts with %d lanes left, want 20, 20 and 0", next[slow], next[other], lanes.lanes)
		}
	})
}

func TestFirstAttemptsAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow := ids.NewV7()
		release, made := make(chan struct{}), make(chan attemptTarget, maxWaitingPerSubscription+1)
		lanes := lanesUnderTest(slow, release, made)
		lanes.submit(t.Context(), attemptTarget{subID: slow})
		synctest.Wait()
		for range maxWaitingPerSubscription {
			if !lanes.submit(t.Context(), attemptTarget{subID: slow}) {
				t.Fatal("an attempt within the bounds was turned away")
			}
		}
		held, heldTwice := time.After(slowAttempt), time.After(2*slowAttempt)
		for range 5 {
			if lanes.submit(t.Context(), attemptTarget{subID: slow}) {
				t.Error("a subscription may not queue without end")
			}
		}
		select {
		case <-held:
		default:
			t.Errorf("a full queue was not waited on for %s", slowAttempt)
		}
		select {
		case <-heldTwice:
			t.Error("a slow receiver held up the consumer more than once")
		default:
		}
		// What waited too long is left to the retry sweep, which claims the row.
		//craft:ignore test-sleep synctest's clock is virtual, so this moves it and waits for nothing
		time.Sleep(firstAttemptWait)
		close(release)
		synctest.Wait()
		if len(made) != 1 || len(lanes.waiting) != 0 {
			t.Errorf("%d attempts were made and %d still wait, want the running one only", len(made), len(lanes.waiting))
		}
	})
}

func TestOnlySoManyFirstAttemptsRunAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release, running := make(chan struct{}), make(chan struct{}, 100)
		lanes := newFirstAttempts(func(context.Context, attemptTarget) {
			running <- struct{}{}
			<-release
		}, slog.New(slog.DiscardHandler))
		for range firstAttemptLanes + 5 {
			lanes.submit(t.Context(), attemptTarget{subID: ids.NewV7()})
		}
		synctest.Wait()
		if len(running) != firstAttemptLanes {
			t.Errorf("%d attempts run at once, want %d", len(running), firstAttemptLanes)
		}
		close(release)
		synctest.Wait()
		if len(running) != firstAttemptLanes+5 {
			t.Errorf("%d attempts were made in the end, want %d", len(running), firstAttemptLanes+5)
		}
	})
}

func TestABurstForAReceiverThatKeepsUpIsSentInFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const burst = 10 * maxWaitingPerSubscription
		sub := ids.NewV7()
		var made atomic.Int32
		lanes := newFirstAttempts(func(context.Context, attemptTarget) {
			//craft:ignore test-sleep synctest's clock is virtual, so this is the receiver's answer time and waits for nothing
			time.Sleep(20 * time.Millisecond)
			made.Add(1)
		}, slog.New(slog.DiscardHandler))
		for n := range burst {
			if !lanes.submit(t.Context(), attemptTarget{subID: sub}) {
				t.Fatalf("attempt %d was left to the retry sweep", n)
			}
		}
		//craft:ignore test-sleep synctest's clock is virtual, so this moves it and waits for nothing
		time.Sleep(time.Minute)
		if made.Load() != burst {
			t.Errorf("%d attempts were made, want %d", made.Load(), burst)
		}
	})
}

func TestAReceiverJustUnderTheSlowLimitHoldsUpTheConsumerForABoundedTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sub := ids.NewV7()
		lanes := newFirstAttempts(func(context.Context, attemptTarget) {
			//craft:ignore test-sleep synctest's clock is virtual, so this is the receiver's answer time and waits for nothing
			time.Sleep(slowAttempt * 9 / 10)
		}, slog.New(slog.DiscardHandler))
		late := time.After(maxHeldUp + slowAttempt)
		turnedAway := false
		for range 2 * maxWaitingPerSubscription {
			turnedAway = !lanes.submit(t.Context(), attemptTarget{subID: sub}) || turnedAway
		}
		select {
		case <-late:
			t.Errorf("one subscription held up the consumer for more than %s", maxHeldUp)
		default:
		}
		if !turnedAway {
			t.Error("nothing was left to the retry sweep, so the limit was never met")
		}
		//craft:ignore test-sleep synctest's clock is virtual, so this moves it and waits for nothing
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(lanes.heldUp) != 0 || lanes.lanes != 0 {
			t.Errorf("%d subscriptions still count as holding up and %d lanes run, want none", len(lanes.heldUp), lanes.lanes)
		}
	})
}

func TestSlowReceiversLeaveLanesForTheOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fast, made := ids.NewV7(), 0
		lanes := newFirstAttempts(func(_ context.Context, target attemptTarget) {
			if target.subID == fast {
				made++
				return
			}
			//craft:ignore test-sleep synctest's clock is virtual, so this is the receiver's answer time and waits for nothing
			time.Sleep(2 * slowAttempt)
		}, slog.New(slog.DiscardHandler))
		slow := make([]ids.UUID, 2*firstAttemptLanes)
		for i := range slow {
			slow[i] = ids.NewV7()
			lanes.submit(t.Context(), attemptTarget{subID: slow[i]})
		}
		//craft:ignore test-sleep synctest's clock is virtual, so this moves it and waits for nothing
		time.Sleep(time.Minute)
		for _, sub := range slow {
			lanes.submit(t.Context(), attemptTarget{subID: sub})
		}
		synctest.Wait()
		if len(lanes.busy) != slowLanes {
			t.Errorf("%d lanes serve slow receivers, want %d", len(lanes.busy), slowLanes)
		}
		lanes.submit(t.Context(), attemptTarget{subID: fast})
		synctest.Wait()
		if made != 1 {
			t.Errorf("%d attempts were made for the receiver that answers at once, want 1", made)
		}
		//craft:ignore test-sleep synctest's clock is virtual, so this moves it and waits for nothing
		time.Sleep(time.Minute)
		synctest.Wait()
		if lanes.lanes != 0 || len(lanes.waiting) != 0 {
			t.Errorf("%d lanes and %d attempts are left, want none", lanes.lanes, len(lanes.waiting))
		}
	})
}

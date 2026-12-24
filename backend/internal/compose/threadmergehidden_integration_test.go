// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The two threads of these tests: angebotThread's, and the one a later reply
// opened because the message it answers was not stored yet.
const (
	joinOpener = "opener@counterparty.example"
	joinAnswer = "answer@counterparty.example"
	joinBridge = "bridge@counterparty.example"
	joinLater  = "later@counterparty.example"
)

func hiddenMail(t *testing.T, e *integration.Env, messageID string) bool {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM activity WHERE source_id = $1 AND hidden_at IS NOT NULL`, messageID) == 1
}

func wantHidden(t *testing.T, e *integration.Env, want map[string]bool) {
	t.Helper()
	for messageID, hidden := range want {
		if got := hiddenMail(t, e, messageID); got != hidden {
			t.Errorf("%s hidden = %v, want %v", messageID, got, hidden)
		}
	}
}

func hiderCtx(e *integration.Env, seat ids.UUID) context.Context {
	return integration.OnSeat(e.As(seat, nil, integration.SchedulerPerms), principal.SeatFull)
}

func hideThreadOf(t *testing.T, e *integration.Env, seat ids.UUID, messageID string) {
	t.Helper()
	if _, err := activities.NewStore(e.DB()).HideMailThread(hiderCtx(e, seat), threadKeyOfMessage(t, e, messageID), "not relevant"); err != nil {
		t.Fatalf("hiding the thread of %s: %v", messageID, err)
	}
}

func restoreThreadOf(t *testing.T, e *integration.Env, seat ids.UUID, messageID string) {
	t.Helper()
	if _, err := activities.NewStore(e.DB()).RestoreMailThread(hiderCtx(e, seat), threadKeyOfMessage(t, e, messageID)); err != nil {
		t.Fatalf("restoring the thread of %s: %v", messageID, err)
	}
}

func laterMail(to string) []byte {
	return subjectMail("Re: Angebot", to, joinLater, "Thu, 04 Jun 2026 08:00:00 +0000", joinBridge, joinBridge)
}

func bridgeMail(to string) []byte {
	return subjectMail("Re: Angebot", to, joinBridge, "Wed, 03 Jun 2026 08:00:00 +0000", joinAnswer, joinAnswer)
}

func wantOneThread(t *testing.T, e *integration.Env, messageIDs ...string) {
	t.Helper()
	for _, messageID := range messageIDs {
		if got := threadKeyOfMessage(t, e, messageID); got != joinOpener {
			t.Fatalf("%s is in thread %s, want %s", messageID, got, joinOpener)
		}
	}
}

func TestAMergeHidesStoredMailOnTheVisibleSide(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		hiddenThread, joined, auditedAs string
		messages                        int
	}{
		"the hidden thread keeps its key":   {joinOpener, joinLater, joinBridge, 1},
		"the hidden thread takes the other": {joinLater, joinOpener, joinOpener, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			addr := angebotThread(t, e)
			captureThreadMail(t, e, e.Rep1, laterMail(addr))
			hideThreadOf(t, e, e.Rep1, c.hiddenThread)

			captureThreadMail(t, e, e.Rep1, bridgeMail(addr))

			wantOneThread(t, e, joinAnswer, joinBridge, joinLater)
			wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: true, joinBridge: true, joinLater: true})
			if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE source_id = $1 AND hidden_by IS NOT NULL`, c.joined); n != 0 {
				t.Error("mail hidden by a merge names a hider")
			}
			if n := e.WsCount(t, `SELECT count(*) FROM audit_log r JOIN activity a ON a.id = r.entity_id
				WHERE r.action = 'update' AND r.actor_type = 'connector' AND r.after->>'hidden' = 'true'
				  AND r.evidence->>'thread_key' = $1 AND r.evidence->>'merged_into' = $2
				  AND (r.evidence->>'messages')::int = $3`, c.auditedAs, joinOpener, c.messages); n != 1 {
				t.Errorf("%d audit rows name the hidden thread %s, want 1", n, c.auditedAs)
			}

			restoreThreadOf(t, e, e.Rep1, joinOpener)
			wantHidden(t, e, map[string]bool{joinOpener: false, joinAnswer: false, joinBridge: false, joinLater: false})
		})
	}
}

func TestAMergeOfThreeThreadsHidesBothVisibleOnes(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	addr := angebotThread(t, e)
	captureThreadMail(t, e, e.Rep1, laterMail(addr))
	const third = "third@counterparty.example"
	captureThreadMail(t, e, e.Rep1, subjectMail("Re: Angebot", addr, third, "Fri, 05 Jun 2026 08:00:00 +0000",
		joinBridge, "unseen@counterparty.example", joinBridge))
	if a, b := threadKeyOfMessage(t, e, joinLater), threadKeyOfMessage(t, e, third); a == b || a == joinOpener || b == joinOpener {
		t.Fatalf("the fixture needs three threads, got %s and %s beside %s", a, b, joinOpener)
	}
	hideThreadOf(t, e, e.Rep1, joinOpener)

	captureThreadMail(t, e, e.Rep1, bridgeMail(addr))

	wantOneThread(t, e, joinBridge, joinLater, third)
	wantHidden(t, e, map[string]bool{joinOpener: true, joinBridge: true, joinLater: true, third: true})
}

func TestAReplayWhoseThreadKeySurvivesTheMergeIsHidden(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	addr := angebotThread(t, e)
	e.WsExec(t, `UPDATE activity SET thread_key = source_id WHERE source_id = $1`, joinAnswer)
	hideThreadOf(t, e, e.Rep1, joinAnswer)

	captureThreadMail(t, e, e.Rep1, subjectMail("Angebot", addr, joinOpener, "Mon, 01 Jun 2026 08:00:00 +0000", ""))

	wantOneThread(t, e, joinAnswer)
	wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: true})
}

func TestAReplayThatMergesKeepsARestoredMessageVisible(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	addr := angebotThread(t, e)
	e.WsExec(t, `UPDATE activity SET thread_key = source_id WHERE source_id = $1`, joinAnswer)
	hideThreadOf(t, e, e.Rep1, joinAnswer)
	hideThreadOf(t, e, e.Rep1, joinOpener)
	restoreThreadOf(t, e, e.Rep1, joinOpener)

	captureThreadMail(t, e, e.Rep1, subjectMail("Angebot", addr, joinOpener, "Mon, 01 Jun 2026 08:00:00 +0000", ""))

	wantOneThread(t, e, joinAnswer)
	wantHidden(t, e, map[string]bool{joinOpener: false, joinAnswer: true})
}

func TestAMergeKeepsAThreadAColleagueRestored(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	addr := angebotThread(t, e)
	both := addr + ", " + seatAddress(t, e, e.Rep2)
	for _, seat := range []ids.UUID{e.Rep1, e.Rep2} {
		captureThreadMail(t, e, seat, laterMail(both))
	}
	hideThreadOf(t, e, e.Rep1, joinLater)
	restoreThreadOf(t, e, e.Rep2, joinLater)
	const after = "after@counterparty.example"
	captureThreadMail(t, e, e.Rep1, subjectMail("Re: Angebot", addr, after, "Fri, 05 Jun 2026 08:00:00 +0000", joinLater, joinBridge, joinLater))
	hideThreadOf(t, e, e.Rep1, joinOpener)

	captureThreadMail(t, e, e.Rep1, bridgeMail(addr))

	wantOneThread(t, e, joinBridge, joinLater, after)
	wantHidden(t, e, map[string]bool{joinOpener: true, joinBridge: true, joinLater: false, after: true})
}

func TestAMergeKeepsAMessageAColleagueRestoredOnTheHiddenSide(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mine := seatAddress(t, e, e.Rep1)
	both := mine + ", " + seatAddress(t, e, e.Rep2)
	captureThreadMail(t, e, e.Rep1, subjectMail("Angebot", mine, joinOpener, "Mon, 01 Jun 2026 08:00:00 +0000", ""))
	answer := subjectMail("Re: Angebot", both, joinAnswer, "Tue, 02 Jun 2026 08:00:00 +0000", joinOpener, joinOpener)
	captureThreadMail(t, e, e.Rep1, answer)
	captureThreadMail(t, e, e.Rep2, answer)
	captureThreadMail(t, e, e.Rep1, laterMail(mine))
	hideThreadOf(t, e, e.Rep1, joinOpener)
	hideThreadOf(t, e, e.Rep1, joinLater)
	restoreThreadOf(t, e, e.Rep2, joinAnswer)
	wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: false, joinLater: true})

	captureThreadMail(t, e, e.Rep1, bridgeMail(mine))

	wantOneThread(t, e, joinAnswer, joinBridge, joinLater)
	wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: false, joinBridge: true, joinLater: true})
}

func TestAMergeThatCannotHideStoredMailFailsTheCapture(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	addr := angebotThread(t, e)
	captureThreadMail(t, e, e.Rep1, laterMail(addr))
	raw := bridgeMail(addr)
	parsed, err := mailmap.Parse(raw, addr)
	if err != nil {
		t.Fatal(err)
	}
	refused := errors.New("the hide was refused")
	joiner := threadJoiner()
	joiner.HideJoined = func(context.Context, pgx.Tx, ids.UUID, []string, string) error { return refused }

	_, err = newCaptureSink(e.Pool, CaptureConfig{}).WithThreadJoin(joiner).Upsert(
		threadConnectorCtx(e, e.Rep1), parsed.ToRecord("gmail", raw))

	if !errors.Is(err, refused) {
		t.Errorf("the capture answered %v, want the refused hide", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE source_id = $1`, joinBridge); n != 0 {
		t.Error("the message was stored although the hide failed")
	}
	if got := threadKeyOfMessage(t, e, joinLater); got != joinBridge {
		t.Errorf("the threads merged into %s although the hide failed", got)
	}
}

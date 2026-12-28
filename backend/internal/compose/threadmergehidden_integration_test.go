// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/modules/contacts"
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

func TestAMergeWaitsForAnOpenHideAndHidesTheMailThatJoinsIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	addr := angebotThread(t, e)
	captureThreadMail(t, e, e.Rep1, laterMail(addr))
	raw := bridgeMail(addr)
	parsed, err := mailmap.Parse(raw, addr)
	if err != nil {
		t.Fatal(err)
	}
	// The hide holds its thread and then waits for this row, so it stays open.
	row, err := e.Pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	freeRow := sync.OnceFunc(func() {
		if err := row.Rollback(context.Background()); err != nil {
			t.Errorf("letting the hide finish: %v", err)
		}
	})
	t.Cleanup(freeRow)
	if _, err := row.Exec(context.Background(), `SELECT 1 FROM activity WHERE source_id = $1 FOR UPDATE`, joinOpener); err != nil {
		t.Fatal(err)
	}
	race := func(run func() error) (<-chan struct{}, *error) {
		done, answer := make(chan struct{}), new(error)
		go func() {
			defer close(done)
			*answer = run()
		}()
		t.Cleanup(func() { freeRow(); <-done })
		return done, answer
	}
	hidden, hideErr := race(func() error {
		_, err := activities.NewStore(e.DB()).HideMailThread(hiderCtx(e, e.Rep1), joinOpener, "")
		return err
	})
	waitForLockWaiter(t, hidden, "'transactionid'", "the hide finished before its row was free")
	merged, mergeErr := race(func() error {
		_, err := newCaptureSink(e.Pool, CaptureConfig{}).Upsert(threadConnectorCtx(e, e.Rep1), parsed.ToRecord("gmail", raw))
		return err
	})
	waitForLockWaiter(t, merged, "'advisory'", "the merge did not wait for the open hide")

	freeRow()
	<-hidden
	<-merged

	if *hideErr != nil || *mergeErr != nil {
		t.Fatalf("hide = %v, merge = %v", *hideErr, *mergeErr)
	}
	wantOneThread(t, e, joinAnswer, joinBridge, joinLater)
	wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: true, joinBridge: true, joinLater: true})
}

func fileMail(t *testing.T, e *integration.Env, messageID string) {
	t.Helper()
	fileMailAs(t, e, e.Rep1, messageID)
}

func fileMailAs(t *testing.T, e *integration.Env, seat ids.UUID, messageID string) {
	t.Helper()
	ctx := hiderCtx(e, seat)
	contact, err := e.Contacts.CreateContact(ctx, contacts.CreateContactInput{FullName: "Filed Contact", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Activities.RelinkActivity(ctx, ids.From[ids.ActivityKind](activityOfMessage(t, e, messageID)),
		activities.RelinkActivityInput{EntityType: "contact", EntityID: ids.UUID(contact.Id)}); err != nil {
		t.Fatalf("filing %s: %v", messageID, err)
	}
}

func TestAMergeWithVisibleProtectedMailHidesNothing(t *testing.T) {
	t.Parallel()
	const boss, after = "boss@counterparty.example", "after@counterparty.example"
	for name, protect := range map[string]func(*testing.T, *integration.Env){
		"filed by a colleague": func(t *testing.T, e *integration.Env) { fileMail(t, e, joinLater) },
		"from a business sender": func(t *testing.T, e *integration.Env) {
			setDecision(t, e, e.Rep1, boss, capture.OverrideBusiness)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			addr := angebotThread(t, e)
			captureThreadMail(t, e, e.Rep1, mailFrom(boss, addr, joinLater, "Thu, 04 Jun 2026 08:00:00 +0000", joinBridge, joinBridge))
			protect(t, e)
			hideThreadOf(t, e, e.Rep1, joinOpener)

			for range 2 {
				captureThreadMail(t, e, e.Rep1, bridgeMail(addr))
			}
			captureThreadMail(t, e, e.Rep1, subjectMail("Re: Angebot", addr, after, "Fri, 05 Jun 2026 08:00:00 +0000",
				joinLater, joinBridge, joinLater))

			wantOneThread(t, e, joinAnswer, joinBridge, joinLater, after)
			wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: true, joinBridge: false, joinLater: false, after: false})
		})
	}
}

func TestMailAStandingRuleHidLeavesTheRepliesBesideFiledMailShown(t *testing.T) {
	t.Parallel()
	const boss, after = "boss@counterparty.example", "after@counterparty.example"
	e := integration.Setup(t)
	addr := seatAddress(t, e, e.Rep1)
	if _, err := capture.NewHideRuleStore(e.DB()).Add(hiderCtx(e, e.Rep1), capture.HideRuleSender, holdCustomer); err != nil {
		t.Fatal(err)
	}
	captureThreadMail(t, e, e.Rep1, mailFrom(boss, addr, joinOpener, "Mon, 01 Jun 2026 08:00:00 +0000", ""))
	captureThreadMail(t, e, e.Rep1, subjectMail("Re: Angebot", addr, joinAnswer, "Tue, 02 Jun 2026 08:00:00 +0000", joinOpener, joinOpener))
	fileMail(t, e, joinOpener)
	wantHidden(t, e, map[string]bool{joinOpener: false, joinAnswer: true})

	captureThreadMail(t, e, e.Rep1, mailFrom(boss, addr, after, "Wed, 03 Jun 2026 08:00:00 +0000", joinAnswer, joinOpener, joinAnswer))

	wantOneThread(t, e, joinAnswer, after)
	wantHidden(t, e, map[string]bool{joinOpener: false, joinAnswer: true, after: false})
}

func TestAReplyToAThreadHiddenByHandIsHiddenAlthoughItsMailIsProtected(t *testing.T) {
	t.Parallel()
	for name, steps := range map[string][]func(*testing.T, *integration.Env){
		"filed, then hidden": {
			func(t *testing.T, e *integration.Env) { fileMail(t, e, joinOpener) },
			func(t *testing.T, e *integration.Env) { hideThreadOf(t, e, e.Rep1, joinOpener) },
		},
		"hidden, then its sender marked as business": {
			func(t *testing.T, e *integration.Env) { hideThreadOf(t, e, e.Rep1, joinOpener) },
			func(t *testing.T, e *integration.Env) {
				setDecision(t, e, e.Rep1, holdCustomer, capture.OverrideBusiness)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			addr := angebotThread(t, e)
			for _, step := range steps {
				step(t, e)
			}

			captureThreadMail(t, e, e.Rep1, bridgeMail(addr))

			wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: true, joinBridge: true})
		})
	}
}

func TestAReplyAColleaguesMailboxStoredFirstProtectsItselfOnlyWhenFiled(t *testing.T) {
	t.Parallel()
	const next = "next@counterparty.example"
	for name, filed := range map[string]bool{"its sender is marked as business": false, "a colleague filed it": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			both := angebotThread(t, e) + ", " + seatAddress(t, e, e.Rep2)
			hideThreadOf(t, e, e.Rep1, joinOpener)
			setDecision(t, e, e.Rep1, holdCustomer, capture.OverrideBusiness)
			captureThreadMail(t, e, e.Rep2, bridgeMail(both))
			if filed {
				fileMailAs(t, e, e.Rep2, joinBridge)
			}

			captureThreadMail(t, e, e.Rep1, bridgeMail(both))
			captureThreadMail(t, e, e.Rep1, subjectMail("Re: Angebot", both, next, "Thu, 04 Jun 2026 08:00:00 +0000", joinBridge, joinBridge))

			wantOneThread(t, e, joinAnswer, joinBridge, next)
			wantHidden(t, e, map[string]bool{joinOpener: true, joinAnswer: true, joinBridge: !filed, next: !filed})
		})
	}
}

func TestTwoHiddenThreadsMergeAlthoughOneWasFiled(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	addr := angebotThread(t, e)
	captureThreadMail(t, e, e.Rep1, laterMail(addr))
	fileMail(t, e, joinLater)
	hideThreadOf(t, e, e.Rep1, joinLater)
	hideThreadOf(t, e, e.Rep1, joinOpener)

	captureThreadMail(t, e, e.Rep1, bridgeMail(addr))

	wantOneThread(t, e, joinAnswer, joinBridge, joinLater)
	wantHidden(t, e, map[string]bool{joinOpener: true, joinBridge: true, joinLater: true})
}

func decideThreadOf(t *testing.T, e *integration.Env, messageID string, share bool) {
	t.Helper()
	if _, err := NewThreadAudienceSetter(e.Pool).Decide(hiderCtx(e, e.Rep1), threadKeyOfMessage(t, e, messageID), share); err != nil {
		t.Fatalf("deciding the thread of %s: %v", messageID, err)
	}
}

func heldVerdict(t *testing.T, e *integration.Env, messageID string) bool {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM capture_thread_verdict WHERE thread_key = $1 AND user_id = $2 AND status = 'held_by_owner'`,
		threadKeyOfMessage(t, e, messageID), e.Rep1) == 1
}

func TestAShareOfTheMergedConversationStandsForTheNextReply(t *testing.T) {
	t.Parallel()
	for _, posture := range []string{"shared", "classified"} {
		t.Run(posture, func(t *testing.T) {
			t.Parallel()
			e := linkMailbox(t)
			e.WsExec(t, `UPDATE capture_connection SET mail_posture = $2 WHERE user_id = $1`, e.Rep1, posture)
			c := newLinkCase(t, e, []string{linkHidden, linkFiled}, linkOwnThread)
			c.capture(t, true)
			if threadReadableBy(t, e, e.Rep2, c.threads[1]) {
				t.Fatal("a colleague reads the conversation its owner holds")
			}
			decideThreadOf(t, e, c.mail, true)

			next := c.reply(t)

			if heldVerdict(t, e, next) {
				t.Error("the shared conversation is held again")
			}
			open := []string{c.threads[1], c.mail}
			if posture == "shared" {
				open = append(open, next) // A classified mailbox asks about the reply first.
			}
			for _, messageID := range open {
				if !threadReadableBy(t, e, e.Rep2, messageID) {
					t.Errorf("a colleague cannot read %s of the shared conversation", messageID)
				}
			}
		})
	}
}

const (
	linkHidden, linkFiled, linkPlain = "hidden", "filed", "plain"

	// Where the linking mail is filed: beside the threads, or in the first of them.
	linkOwnThread, linkFirstThread = "own thread", "first thread"
)

// linkCase is one thread per kind, the first of them held, and a mail that
// answers every one.
type linkCase struct {
	e       *integration.Env
	mail    string
	place   string
	threads []string
}

func linkMailbox(t *testing.T) *integration.Env {
	t.Helper()
	e := integration.Setup(t)
	seatAddress(t, e, e.Rep1)
	e.WsExec(t, `UPDATE capture_connection SET mail_posture = 'shared' WHERE user_id = $1`, e.Rep1)
	seedContactWithEmail(t, e, "Pat Counterparty", holdCustomer)
	return e
}

func newLinkCase(t *testing.T, e *integration.Env, kinds []string, place string) linkCase {
	t.Helper()
	name := strings.Join(kinds, "-")
	c := linkCase{e: e, mail: name + "-link@counterparty.example", place: place}
	for i, kind := range kinds {
		id := fmt.Sprintf("%s-%d@counterparty.example", name, i)
		c.threads = append(c.threads, id)
		captureThreadMail(t, e, e.Rep1, subjectMail("Angebot", seatAddress(t, e, e.Rep1), id, fmt.Sprintf("0%d Jun 2026 08:00:00 +0000", i+1), ""))
		switch kind {
		case linkHidden:
			hideThreadOf(t, e, e.Rep1, id)
		case linkFiled:
			fileMail(t, e, id)
		}
	}
	decideThreadOf(t, e, c.threads[0], false)
	return c
}

// capture reads the linking mail, with its links or as a copy that lost them.
func (c linkCase) capture(t *testing.T, links bool) {
	t.Helper()
	parent, references := "", []string(nil)
	switch {
	case !links:
	case c.place == linkFirstThread:
		parent, references = c.threads[0], c.threads
	default:
		unseen := "unseen-" + c.mail
		parent, references = unseen, append([]string{unseen}, c.threads...)
	}
	captureThreadMail(t, c.e, c.e.Rep1, subjectMail("Re: Angebot", seatAddress(t, c.e, c.e.Rep1), c.mail,
		"09 Jun 2026 08:00:00 +0000", parent, references...))
}

func (c linkCase) reply(t *testing.T) string {
	t.Helper()
	next := "next-" + c.mail
	captureThreadMail(t, c.e, c.e.Rep1, subjectMail("Re: Angebot", seatAddress(t, c.e, c.e.Rep1), next, "10 Jun 2026 08:00:00 +0000",
		c.mail, append(slices.Clone(c.threads), c.mail)...))
	return next
}

func kindCombinations(threads int) [][]string {
	if threads == 0 {
		return [][]string{nil}
	}
	var out [][]string
	for _, rest := range kindCombinations(threads - 1) {
		for _, kind := range []string{linkHidden, linkFiled, linkPlain} {
			out = append(out, append(slices.Clone(rest), kind))
		}
	}
	return out
}

func TestALinkingMailHidesNothingBesideProtectedMailAndKeepsAHold(t *testing.T) {
	t.Parallel()
	// A stored mail keeps the thread it was filed under, so it has no first-thread case.
	for _, link := range []struct {
		stored bool
		place  string
	}{{false, linkOwnThread}, {false, linkFirstThread}, {true, linkOwnThread}} {
		t.Run(fmt.Sprintf("stored %v, %s", link.stored, link.place), func(t *testing.T) {
			t.Parallel()
			e := linkMailbox(t)
			for _, kinds := range slices.Concat(kindCombinations(2), kindCombinations(3)) {
				t.Run(strings.Join(kinds, "+"), func(t *testing.T) {
					c := newLinkCase(t, e, kinds, link.place)
					if link.stored {
						c.capture(t, false)
					}

					c.capture(t, true)

					c.wantOneConversation(t, kinds, c.reply(t))
				})
			}
		})
	}
}

// wantOneConversation checks what every combination owes: one held thread, and
// hidden mail that spreads only where no protected mail is visible.
func (c linkCase) wantOneConversation(t *testing.T, kinds []string, next string) {
	t.Helper()
	spreads := slices.Contains(kinds, linkHidden) && !slices.Contains(kinds, linkFiled)
	want := map[string]bool{c.mail: spreads, next: spreads}
	for i, id := range c.threads {
		want[id] = kinds[i] == linkHidden || spreads
	}
	wantHidden(t, c.e, want)
	for id := range want {
		if a, b := threadKeyOfMessage(t, c.e, id), threadKeyOfMessage(t, c.e, c.mail); a != b {
			t.Errorf("%s is in thread %s, apart from %s", id, a, b)
		}
	}
	if !heldVerdict(t, c.e, c.mail) || c.e.WsCount(t, `SELECT count(*) FROM activity WHERE source_id = ANY($1) AND audience = 'participants'`, []string{c.mail, next}) != 2 {
		t.Error("the conversation is more open than the held thread that joined it")
	}
}

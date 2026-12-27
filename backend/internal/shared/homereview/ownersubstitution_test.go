// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

func TestTaskHandoffInEveryLanguage(t *testing.T) {
	langcopytest.Census(t, handoffWords)
}

// Not parallel: it reads the process-wide default logger.
func TestAReplacedTaskReasonIsRecorded(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	task := Fact{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the confirmation"}
	review := taskReview(t, Input{Members: []string{"Sara Lindqvist"}, Facts: []Fact{task}})
	got, err := review.Accept(taskAnswer("Sara Lindqvist owns this quote, so chase her."))
	if err != nil || len(got.Decisions) != 1 || got.Decisions[0].Why != task.Summary {
		t.Fatalf("the reason was not replaced: %+v, %v", got.Decisions, err)
	}
	if logged.Len() == 0 {
		t.Error("the replaced reason left no log line, and Result carries no count of it")
	}
}

func TestJoinedNamesDoNotEstablishAnotherOwner(t *testing.T) {
	if !containsWord("xana ana ana", "ana ana") || containsWord("annaanna", "anna") || containsWord("tú5", "tú") || !containsWord("annaanna, anna.", "anna") {
		t.Fatal("name boundaries changed after a partial match")
	}
}

func TestATitleIsNoPartOfAColleaguesName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		owner, why string
		members    []string
		replaced   bool
	}{
		{"me", "Ask for it today; Sofia has the slot.", []string{"Dr. Sofia Meier"}, true},
		{"me", "Sofia Meier owns this quote.", []string{"Dr. Sofia Meier"}, true},
		{"me", "Dr. Sofia Meier owns this quote.", []string{"Dr. Sofia Meier"}, true},
		{"me", "C. Weber owns this quote.", []string{"Dr. C. Weber"}, true},
		{"me", "Send the quote that Mrs Weiss asked for.", []string{"Mrs Sofia Meier"}, false},
		{"me", "Ask for it today; Sofia has the slot.", []string{"Dr. Sofia Meier", "Sofia Berg"}, false},
		{"me", "Dr. Winter owns this quote.", []string{"Dr. Winter"}, true},
		{"me", "Send the quote before the Winter break.", []string{"Dr. Winter"}, false},
		{"me", "The quote is with van Dijk already.", []string{"Dr. van Dijk"}, true},
		{"me", "Dr. van Dijk owns this quote.", []string{"Dr. van Dijk"}, true},
		{"colleague Dr. van Dijk", "The quote is with van Dijk already.", []string{"Dr. van Dijk"}, false},
		{"me", "The quote is with Della already.", []string{"Dr. Della Porta"}, false},
		{"me", "Send the quote that Dr. Weiss asked for.", []string{"Dr."}, false},
		{"colleague Dr. Sofia Meier", "Ask for it today; Sofia has the slot.", []string{"Dr. Sofia Meier"}, false},
		{"colleague Dr. Sofia Meier", "Sofia Meier has the slot.", []string{"Dr. Sofia Meier"}, false},
	} {
		task := Fact{ID: "task", Kind: "task", Owner: tc.owner, Obligation: true, Summary: "Send the confirmation"}
		got, err := taskReview(t, Input{Members: tc.members, Facts: []Fact{task}}).Accept(taskAnswer(tc.why))
		want := tc.why
		if tc.replaced {
			want = task.Summary
		}
		if err != nil || len(got.Decisions) != 1 || got.Decisions[0].Why != want {
			t.Errorf("%q held by %q beside %q: want %q, got %+v, %v", tc.why, tc.owner, tc.members, want, got.Decisions, err)
		}
	}
}

func TestUnverifiedHandoffKeepsTheLinkedTaskWithoutCreatingAPrivateCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		source, pause, reason string
		positionOnly          bool
	}{
		{"mail", "", "Ask Sara Lindqvist for the delivery date.", true},
		{"mail", "", "Check the agreed terms first.", false},
		{"", "", "Ask Sara Lindqvist for the delivery date.", false},
		{"mail", "2026-06-20", "Ask Sara Lindqvist for the delivery date.", false},
	} {
		task := Fact{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Call about delivery", Due: "2026-06-17", SourceActivity: tc.source, WaitingUntil: tc.pause}
		r := taskReview(t, Input{Members: []string{"Sara Lindqvist"}, TaskTitles: map[string]string{task.ID: task.Summary}, Facts: []Fact{task}})
		got, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"` + tc.reason + `"}]}`))
		if err != nil || len(got.Decisions) != 1 || got.Decisions[0].PriorityOnly != tc.positionOnly {
			t.Errorf("%+v: got %+v, %v", tc, got.Decisions, err)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"bytes"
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

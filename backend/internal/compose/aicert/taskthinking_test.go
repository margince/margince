// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// levelSpy is a candidate transport that keeps the level each request carried.
type levelSpy struct {
	*ai.FakeClient
	mu     sync.Mutex
	levels []string
}

func (s *levelSpy) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	s.mu.Lock()
	s.levels = append(s.levels, req.ThinkingLevel)
	s.mu.Unlock()
	return s.FakeClient.Complete(ctx, req)
}

func certifyAnthropicAtTaskLevel(t *testing.T, level string) (Record, []string) {
	t.Helper()
	spy := &levelSpy{FakeClient: ai.NewFakeClient().Script("the widget is blue", "the widget is blue", "the widget is blue")}
	judgeFake := ai.NewFakeClient().Script(scoreJSON(90), scoreJSON(90), scoreJSON(90))
	candidate := ai.ProviderConfig{Provider: "anthropic", Model: "claude-sonnet-5-5"}
	rec, err := certifyTask(t.Context(), ai.TaskSummarize, []Scenario{testScenario("basic", wideBands)}, testCensus(t),
		candidate, ai.ProviderConfig{Provider: ai.ProviderFake, Model: "judge"}, ai.ProfileCloudFrontier, 3, quietLogger(),
		&certifyHooks{
			candidateOpts: []ai.LocalOption{ai.WithHarnessClient("anthropic", spy)},
			judgeOpts:     []ai.LocalOption{ai.WithFakeClient(judgeFake)},
			taskThinking:  level,
		})
	if err != nil {
		t.Fatalf("certifyTask: %v", err)
	}
	return rec, spy.levels
}

func TestATaskThinkingRunSendsEveryCandidateCallAtThatLevel(t *testing.T) {
	rec, levels := certifyAnthropicAtTaskLevel(t, "low")
	if len(levels) == 0 {
		t.Fatal("the candidate was never called")
	}
	for i, got := range levels {
		if got != "low" {
			t.Errorf("call %d went at %q, want low: the run would measure the model's default", i, got)
		}
	}
	if rec.TaskThinking != "low" {
		t.Errorf("task_thinking = %q, want low: the record would read as a run at the default", rec.TaskThinking)
	}
}

func TestARunWithoutATaskLevelSendsNoneAndStampsNone(t *testing.T) {
	rec, levels := certifyAnthropicAtTaskLevel(t, "")
	for i, got := range levels {
		if got != "" {
			t.Errorf("call %d went at %q with no level asked", i, got)
		}
	}
	if rec.TaskThinking != "" {
		t.Errorf("task_thinking = %q on a run that asked none", rec.TaskThinking)
	}
}

func TestATaskThinkingRunIsRefusedWhereItCouldPassForAnotherSetting(t *testing.T) {
	explore := RunnerConfig{TaskThinking: "low", RecordDir: t.TempDir()}
	cases := map[string]struct {
		mutate func(*RunnerConfig)
		want   string
	}{
		"a level no adapter maps":  {func(c *RunnerConfig) { c.TaskThinking = "max" }, "not one of"},
		"the committed records":    {func(c *RunnerConfig) { c.RecordDir = "records/" }, "records/"},
		"them by absolute path":    {func(c *RunnerConfig) { c.RecordDir = absRecords(t) }, "records/"},
		"them through a link":      {func(c *RunnerConfig) { c.RecordDir = linkToRecords(t) }, "records/"},
		"the resume journal":       {func(c *RunnerConfig) { c.ResumeDir = t.TempDir() }, "RESUME="},
		"skipping current records": {func(c *RunnerConfig) { c.StaleOnly = true }, "STALE_ONLY=0"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := explore
			tc.mutate(&cfg)
			err := validateTaskThinking(cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validateTaskThinking = %v, want a refusal naming %q", err, tc.want)
			}
		})
	}
	if err := validateTaskThinking(explore); err != nil {
		t.Errorf("an exploration into its own directory was refused: %v", err)
	}
	if err := validateTaskThinking(RunnerConfig{RecordDir: committedRecordDir, StaleOnly: true}); err != nil {
		t.Errorf("a certification run was refused: %v", err)
	}
}

func absRecords(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(committedRecordDir)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func linkToRecords(t *testing.T) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "records-link")
	if err := os.Symlink(absRecords(t), link); err != nil {
		t.Skipf("this file system makes no links: %v", err)
	}
	return link
}

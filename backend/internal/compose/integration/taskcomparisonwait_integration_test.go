// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/jobtest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// verdictLane answers every fenced item of a prompt by what the item says.
type verdictLane struct {
	idAttr  string
	verdict func(item string) string
	calls   atomic.Int32
}

func (l *verdictLane) Complete(_ context.Context, req model.Request) (model.Response, error) {
	l.calls.Add(1)
	var results []map[string]any
	for _, fenced := range strings.Split(req.Messages[0].Content, l.idAttr+`="`)[1:] {
		id, item, _ := strings.Cut(fenced, `"`)
		results = append(results, map[string]any{"id": id, "verdict": l.verdict(item), "remaining": "", "due_at": "", "confidence": 0.95})
	}
	reply, err := json.Marshal(map[string]any{"results": results})
	return model.Response{Text: string(reply)}, err
}

func settlesTheQuote(item string) string {
	if strings.Contains(item, "Send a quote") {
		return activities.RequestSettled
	}
	return activities.RequestUnsure
}

// judgeThread runs the confidentiality pass over the send's thread.
func (s tiedSend) judgeThread(t *testing.T, kind string) {
	t.Helper()
	lane := &verdictLane{idAttr: "id", verdict: func(string) string { return kind }}
	if err := compose.NewConfidentialityVerdictEngine(s.Pool, lane, slog.New(slog.DiscardHandler)).RunWorkspace(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if lane.calls.Load() == 0 {
		t.Fatal("no thread was waiting for its verdict")
	}
}

// comparisonDue ends the wait of the queued comparison, which is then age old.
func (s tiedSend) comparisonDue(t *testing.T, age time.Duration) {
	t.Helper()
	s.inWorkspace(t, `UPDATE river_job SET scheduled_at=now()-interval '1 minute', created_at=now()-make_interval(secs => @age)
 WHERE kind=@kind AND state='scheduled'`, pgx.StrictNamedArgs{"age": age.Seconds(), "kind": compose.TaskComparisonArgs{}.Kind()})
}

func awaitComparison(t *testing.T, completed, snoozed <-chan *river.Event) river.EventKind {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	for {
		var ev *river.Event
		select {
		case <-ctx.Done():
			t.Fatal("the comparison neither completed nor waited")
		case ev = <-completed:
		case ev = <-snoozed:
		}
		if ev != nil && ev.Job != nil && ev.Job.Kind == (compose.TaskComparisonArgs{}).Kind() {
			return ev.Kind
		}
	}
}

func TestAComparisonWaitsForItsMailsThreadVerdict(t *testing.T) {
	t.Parallel()
	for name, landed := range map[string]struct {
		kind       string
		privateOff bool
		age        time.Duration
		calls      int32
		done       string
	}{
		"the thread is cleared":                       {kind: "ordinary", calls: 1, done: "true"},
		"the thread is cleared with private mail off": {kind: "ordinary", privateOff: true, calls: 1, done: "true"},
		"the thread is held":                          {kind: "legal", done: "false"},
		"no verdict lands in time":                    {age: 25 * time.Hour, done: "false"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setupTiedSend(t)
			if err := s.rekey(t)(); err != nil {
				t.Fatal(err)
			}
			if landed.privateOff {
				s.inWorkspace(t, `INSERT INTO setting (key, value) VALUES (@key, 'false')
 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, pgx.StrictNamedArgs{"key": activities.PrivateMailRequests.Key()})
			}
			lane := &verdictLane{idAttr: "source_id", verdict: settlesTheQuote}
			runner, completed, _ := jobtest.StartTestJobRunner(t, s.Pool, compose.JobRunnerConfig{SettlementBrain: lane})
			snoozed, stop := runner.SubscribeSnoozed()
			t.Cleanup(stop)
			if err := s.settlement(t)(); err != nil {
				t.Fatal(err)
			}
			if got := awaitComparison(t, completed, snoozed); got != river.EventKindJobSnoozed {
				t.Fatalf("with the thread's verdict pending the comparison reported %s, want a wait", got)
			}
			s.assertTasks(t, "false")
			if calls := lane.calls.Load(); calls != 0 {
				t.Fatalf("the model was asked %d times about a thread under review", calls)
			}

			if landed.kind != "" {
				s.judgeThread(t, landed.kind)
			}
			s.comparisonDue(t, landed.age)
			if got := awaitComparison(t, completed, snoozed); got != river.EventKindJobCompleted {
				t.Fatalf("the comparison reported %s, want its end", got)
			}
			s.assertTasks(t, landed.done)
			if calls := lane.calls.Load(); calls != landed.calls {
				t.Errorf("the model was asked %d times, want %d", calls, landed.calls)
			}
		})
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/jobtest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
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

// runComparisons starts a worker and answers how the next comparison to run reports.
// Queue nothing before it returns, or that report can be missed.
func (s tiedSend) runComparisons(t *testing.T, lane *verdictLane) func() river.EventKind {
	t.Helper()
	// The reconcile pass settles sends too, so it must not run at the worker's start.
	book := compose.DefaultSchedules()
	book.CatchUpFrom(map[string]time.Time{compose.LinkReconcileArgs{}.Kind(): clocktest.Now(t)})
	runner, completed, _ := jobtest.StartTestJobRunner(t, s.Pool, compose.JobRunnerConfig{SettlementBrain: lane, Schedules: book})
	snoozed, stop := runner.SubscribeSnoozed()
	t.Cleanup(stop)
	return func() river.EventKind {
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
}

// threadUnderReview captures the buyer's earlier mail, which opens the thread's question.
func (s tiedSend) threadUnderReview(t *testing.T) {
	t.Helper()
	at := clocktest.Now(t).Add(-time.Hour)
	if s.theyWrite(t, inbound{dated: at, arrived: at, authenticated: true}).IsZero() {
		t.Fatal("the buyer's mail was not stored")
	}
}

func (s tiedSend) threadHeld(t *testing.T) {
	t.Helper()
	s.threadUnderReview(t)
	thread := s.scalar(t, `SELECT thread_key FROM activity WHERE id=$1`, s.activity)
	if status := s.Call(t, "POST", "/v1/activities/threads/"+thread+"/audience", AnyMap{"share": false}, nil, nil); status != http.StatusOK {
		t.Fatalf("holding the thread → %d, want 200", status)
	}
}

func (s tiedSend) restrictContact(t *testing.T) {
	t.Helper()
	if status := s.Call(t, "POST", "/v1/contacts/"+s.contactID+"/consent/suppress", AnyMap{"kind": "processing_restriction"}, nil, nil); status != http.StatusNoContent {
		t.Fatalf("restricting the contact → %d, want 204", status)
	}
}

func (s tiedSend) settle(t *testing.T) {
	t.Helper()
	if err := s.settlement(t)(); err != nil {
		t.Fatal(err)
	}
}

func TestAComparisonWaitsForItsMailsThreadVerdict(t *testing.T) {
	t.Parallel()
	for name, landed := range map[string]struct {
		kind       string
		uncaptured bool
		privateOff bool
		age        time.Duration
		calls      int32
		done       string
	}{
		"the thread is cleared":                             {kind: "ordinary", calls: 1, done: "true"},
		"the thread is cleared with private mail off":       {kind: "ordinary", privateOff: true, calls: 1, done: "true"},
		"the thread is cleared before the copy is captured": {kind: "ordinary", uncaptured: true, calls: 1, done: "true"},
		"the thread is held":                                {kind: "legal", done: "false"},
		"no verdict lands in time":                          {age: 25 * time.Hour, done: "false"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setupTiedSend(t)
			if landed.privateOff {
				s.inWorkspace(t, `INSERT INTO setting (key, value) VALUES (@key, 'false')
 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, pgx.StrictNamedArgs{"key": activities.PrivateMailRequests.Key()})
			}
			lane := &verdictLane{idAttr: "source_id", verdict: settlesTheQuote}
			reported := s.runComparisons(t, lane)
			if landed.uncaptured {
				s.threadUnderReview(t)
				s.settle(t)
			} else if err := s.rekey(t)(); err != nil {
				t.Fatal(err)
			}
			if got := reported(); got != river.EventKindJobSnoozed {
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
			if got := reported(); got != river.EventKindJobCompleted {
				t.Fatalf("the comparison reported %s, want its end", got)
			}
			s.assertTasks(t, landed.done)
			if calls := lane.calls.Load(); calls != landed.calls {
				t.Errorf("the model was asked %d times, want %d", calls, landed.calls)
			}
		})
	}
}

func TestAComparisonOfMailNoModelMayReadEndsAtOnce(t *testing.T) {
	t.Parallel()
	for name, refuse := range map[string]func(tiedSend, *testing.T){
		"a seat holds the thread before the copy is captured": tiedSend.threadHeld,
		"the contact is restricted":                           tiedSend.restrictContact,
		"the contact is restricted on a thread under review": func(s tiedSend, t *testing.T) {
			s.threadUnderReview(t)
			s.restrictContact(t)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setupTiedSend(t)
			lane := &verdictLane{idAttr: "source_id", verdict: settlesTheQuote}
			reported := s.runComparisons(t, lane)
			refuse(s, t)
			s.settle(t)
			if got := reported(); got != river.EventKindJobCompleted {
				t.Errorf("the comparison reported %s, want its end", got)
			}
			s.assertTasks(t, "false")
			if calls := lane.calls.Load(); calls != 0 {
				t.Errorf("the model was asked %d times, want 0", calls)
			}
		})
	}
}

func TestAContactRestrictedDuringTheModelCallKeepsTheTasksOpen(t *testing.T) {
	t.Parallel()
	s := setupTiedSend(t)
	compare := s.comparison(t, func() error {
		s.restrictContact(t)
		return nil
	})
	if err := compare(); err != nil {
		t.Fatal(err)
	}
	if calls := s.modelCalls.Load(); calls != 1 {
		t.Errorf("the model was asked %d times, want 1", calls)
	}
	s.assertTasks(t, "false")
}

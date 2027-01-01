// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/pkg/extension"
)

func TestMailControlsRespectTheReadersOwnChoice(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := queuedReview(t)
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	s := MailControls{DB: e.DB()}
	preview, err := s.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: false})
	if err != nil || preview.After.Assessment.Allowed || preview.After.Suggestions.Allowed {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if _, err := s.Confirm(reader, preview); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Confirm(reader, preview); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale confirmation: %v", err)
	}
	client := instructionScript("no", "yes", "none", "none")
	if saved := passOver(reader, t, e, id, client); saved.Decision.Fresh || client.calls != 0 {
		t.Fatalf("assessment after opt-out: %d calls", client.calls)
	}
	off, err := s.Preview(reader, MailChange{Step: PrivateSuggestions, Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Confirm(reader, off); err != nil {
		t.Fatal(err)
	}
	on, err := s.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: true})
	if err != nil || !on.After.Assessment.Allowed || on.After.Suggestions.Allowed {
		t.Fatalf("resume: %+v %v", on, err)
	}
	if _, err := s.Confirm(reader, on); err != nil {
		t.Fatal(err)
	}
	e.GrantRole(t, e.AdminUser, "admin")
	confirmed := &ownerFixture{id: id}
	saved := passOver(reader, t, e, id, confirmed)
	if !saved.Decision.Fresh || confirmed.calls == 0 || saved.Decision.Suggestions.Requests != 0 {
		t.Fatalf("resumed assessment: %+v, calls %d", saved.Decision, confirmed.calls)
	}
	var end time.Time
	if err := e.Pool.QueryRow(reader, "SELECT statement_timestamp()").Scan(&end); err != nil {
		t.Fatal(err)
	}
	ops, err := s.Operations(e.Admin(), nil, end.Add(-time.Hour), end)
	if err != nil || len(ops.Declared) != len(coreProcessors()) || len(ops.Observed) == 0 {
		t.Fatalf("declared and observed mail: %+v %v", ops, err)
	}
	var decisions int64
	for _, outcome := range ops.Observed {
		decisions += outcome.Decisions
	}
	if decisions != 1 {
		t.Fatalf("private work %+v", ops.Observed)
	}
	if other, err := s.Preview(config.WithBound(e.Admin(), config.Bound(revisionContext(t))), MailChange{Step: PrivateAssessment, Enabled: false}); err != nil || !other.Before.Assessment.Allowed || !other.Before.Suggestions.Allowed {
		t.Fatalf("other reader: %+v %v", other, err)
	}
}

type pauseDuringAssessment struct {
	*ownerFixture
	after int
	pause func()
}

func (client pauseDuringAssessment) DecideMail(ctx context.Context, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error) {
	answer, err := client.ownerFixture.DecideMail(ctx, site, q, subjects)
	if client.calls == client.after {
		client.pause()
	}
	return answer, err
}

func TestMailControlsFenceInFlightResults(t *testing.T) {
	t.Parallel()
	t.Run("first", func(t *testing.T) { checkPausedAssessment(t, 1) })
	t.Run("last", func(t *testing.T) { checkPausedAssessment(t, 2) })
}

func checkPausedAssessment(t *testing.T, after int) {
	t.Helper()
	e, reader, ctx, address, at := serviceMailbox(t)
	e.GrantRole(t, e.Rep1, "rep")
	deliver := func(message string) ids.UUID {
		raw := []byte("Message-ID: <" + message + "@example.test>\r\nFrom: editor@example.test\r\nTo: " + address + "\r\nDate: " + at.Format(time.RFC1123Z) + "\r\nSubject: Scheduling\r\n\r\nPlease approve the " + message + " schedule.")
		return deliverReview(ctx, t, e, at, raw, address, "example.test", false)
	}
	id := deliver("first")
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	controls := MailControls{DB: e.DB()}
	client := pauseDuringAssessment{after: after, ownerFixture: &ownerFixture{id: id}, pause: func() {
		preview, err := controls.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: false})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := controls.Confirm(reader, preview); err != nil {
			t.Fatal(err)
		}
	}}
	saved := passOver(reader, t, e, id, client)
	if client.calls != after || saved.Decision.Fresh {
		t.Fatalf("late assessment: %d calls, %+v", client.calls, saved.Decision)
	}
	resume, err := controls.Preview(reader, MailChange{Step: PrivateAssessment, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controls.Confirm(reader, resume); err != nil {
		t.Fatal(err)
	}
	again := &ownerFixture{id: id}
	if retry := passOver(reader, t, e, id, again); !retry.Decision.Fresh || again.calls == 0 {
		t.Fatalf("unchanged message did not get a fresh assessment: %+v calls %d", retry.Decision, again.calls)
	}
	next := deliver("revised")
	again = &ownerFixture{id: next}
	if retry := passOver(reader, t, e, next, again); !retry.Decision.Fresh || again.calls == 0 {
		t.Fatalf("assessment failed to resume: %+v calls %d", retry.Decision, again.calls)
	}
}

func TestMailControlsHideExistingSuggestionsWithoutReassessing(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := savedAssignment(t)
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	saved := reviewSnapshot(reader, t, e, id)
	if saved.Decision.Suggestions.Requests != 1 {
		t.Fatalf("missing initial request: %+v", saved.Decision)
	}
	controls := MailControls{DB: e.DB()}
	for _, step := range []MailStep{PrivateAssessment, PrivateSuggestions} {
		for _, enabled := range []bool{false, true} {
			preview, err := controls.Preview(reader, MailChange{Step: step, Enabled: enabled})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := controls.Confirm(reader, preview); err != nil {
				t.Fatal(err)
			}
			got := reviewSnapshot(reader, t, e, id)
			if (got.Decision.Suggestions.Requests == 1) != enabled || got.Version != saved.Version {
				t.Fatalf("after %+v: %+v", preview.Change, got.Decision)
			}
		}
	}
}

func TestProcessorCountsSeparateRetriesAndPartialWork(t *testing.T) {
	t.Parallel()
	e, _, _, _ := queuedReview(t)
	ctx := e.Admin()
	interrupted := errors.New("interrupted import")
	fail := false
	x := registeredImporter(t, unitWithJob("refresh", func(_ context.Context, rt extension.Runtime) error {
		reporter, ok := rt.(extension.HomeReporter)
		if !ok {
			return extension.ErrNotDeclared
		}
		if err := reporter.ReportHome(extension.HomeOutcome{Code: "imported", Port: "mail"}, 920); err != nil {
			return err
		}
		if fail {
			return interrupted
		}
		return reporter.ReportHome(extension.HomeOutcome{Code: "replayed", Port: "mail"}, 60)
	}))
	x.BindRuntime(e.Pool, nil)
	job := x.jobs[0]
	worker := extJobWorkspaceWorker{composed: x, decl: job.decl, handle: job.handle, log: slog.Default()}
	if err := worker.tick(ctx, 1); err != nil {
		t.Fatal(err)
	}
	fail = true
	if err := worker.tick(ctx, 2); !errors.Is(err, interrupted) {
		t.Fatal(err)
	}
	var end time.Time
	if err := e.Pool.QueryRow(ctx, "SELECT statement_timestamp()").Scan(&end); err != nil {
		t.Fatal(err)
	}
	controls := MailControls{DB: e.DB()}
	hidden, err := controls.Operations(ctx, x, end.Add(-time.Hour), end)
	if err != nil || len(hidden.Observed) != 0 {
		t.Fatalf("unauthorized component: %+v %v", hidden, err)
	}
	caller, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("missing admin")
	}
	caller.Permissions.Objects = maps.Clone(caller.Permissions.Objects)
	caller.Permissions.Objects[noteObject] = principal.ObjectGrant{Read: true}
	ops, err := controls.Operations(principal.WithActor(ctx, caller), x, end.Add(-time.Hour), end)
	if err != nil {
		t.Fatal(err)
	}
	observed := map[string]ProcessorOutcome{}
	for _, o := range ops.Observed {
		if o.Component == "demo.import" {
			observed[o.Status] = o
		}
	}
	done, partial := observed[processorCompleted], observed[processorFailed]
	if done.Attempts != 1 || done.Retries != 0 || done.Counts["imported"] != 920 || done.Counts["replayed"] != 60 ||
		partial.Attempts != 1 || partial.Retries != 1 || partial.Counts["imported"] != 920 || partial.Counts["replayed"] != 0 {
		t.Fatalf("lost outcomes or counted an attempt per outcome: %+v", ops)
	}
}

func TestProcessorReportNeedsTheReadRightOfEachJob(t *testing.T) {
	t.Parallel()
	e, _, _, _ := queuedReview(t)
	var start time.Time
	if err := e.Pool.QueryRow(e.Admin(), "SELECT statement_timestamp()").Scan(&start); err != nil {
		t.Fatal(err)
	}
	for _, job := range coreProcessors() {
		recordProcessorAttempt(principal.WithCorrelationID(e.Admin(), ids.NewV7()), e.DB(), job.ID, job.Definition.Binding.Name, processorReport{status: processorCompleted}, 0, start)
	}
	for _, missing := range []string{panelActivityObject, panelDealObject} {
		grants := map[string]principal.ObjectGrant{healthReadObject: {Read: true}, panelActivityObject: {Read: true}, panelDealObject: {Read: true}}
		delete(grants, missing)
		want := map[string]bool{}
		for _, job := range coreProcessors() {
			if job.Definition.Object != missing {
				want[job.ID] = true
			}
		}
		ops, err := (MailControls{DB: e.DB()}).Operations(e.As(e.Rep1, nil, principal.Permissions{Objects: grants}), nil, start, start.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		declared, observed := map[string]bool{}, map[string]bool{}
		for _, job := range ops.Declared {
			declared[job.ID] = true
		}
		for _, row := range ops.Observed {
			observed[row.Component] = true
		}
		if !maps.Equal(declared, want) || !maps.Equal(observed, want) {
			t.Errorf("without %s read: declared %v, observed %v, want %v", missing, declared, observed, want)
		}
	}
}

func TestProcessorCountsOnlyItsOwnProviderAttempts(t *testing.T) {
	t.Parallel()
	e, _, _, _ := queuedReview(t)
	ctx := e.Admin()
	trace, unrelated := ids.NewV7(), ids.NewV7()
	meter := ai.NewCallMeter(e.DB())
	var start time.Time
	if err := e.Pool.QueryRow(ctx, "SELECT statement_timestamp()").Scan(&start); err != nil {
		t.Fatal(err)
	}
	call := ai.Call{LogicalCallID: ids.NewV7(), Attempt: 1, IsTerminal: true, Kind: "completion", Task: ai.TaskSummarize, Tier: ai.TierCheapCloud, Provider: ai.ProviderFake, ModelID: "unpriced", TokensIn: 12, TokensOut: 4, CorrelationID: &trace}
	other := call
	other.LogicalCallID, other.CorrelationID = ids.NewV7(), &unrelated
	cached := call
	cached.LogicalCallID, cached.CacheHit = ids.NewV7(), true
	if err := meter.Record(ctx, []ai.Call{call, other, cached}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		recordMailAttempt(principal.WithCorrelationID(ctx, trace), e.DB(), string(PrivateAssessment), mailAccepted, 1, start)
	}
	ops, err := (MailControls{DB: e.DB()}).Operations(ctx, nil, start, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range ops.Observed {
		if row.Component != string(PrivateAssessment) {
			continue
		}
		if row.Usage == nil || row.Usage.Requests != 1 || row.Usage.Unknown != 1 || row.Usage.TokensIn != 12 || row.Usage.TokensOut != 4 || row.Unlinked == nil || *row.Unlinked != 0 {
			t.Fatalf("wrong provider usage: %+v", row.Usage)
		}
		recordMailAttempt(principal.WithCorrelationID(ctx, trace), e.DB(), string(PrivateAssessment), mailFailed, 1, start)
		expanded, err := (MailControls{DB: e.DB()}).Operations(ctx, nil, start, start.Add(time.Hour))
		if err != nil || expanded.SharedUsage == nil || expanded.SharedUsage.Requests != 1 {
			t.Fatalf("shared charge: %+v %v", expanded, err)
		}
		for _, item := range expanded.Observed {
			if item.Usage != nil || item.Unlinked == nil || *item.Unlinked != 0 {
				t.Fatalf("shared cost attributed to one status: %+v", item)
			}
		}
		return
	}
	t.Fatal("missing private assessment")
}

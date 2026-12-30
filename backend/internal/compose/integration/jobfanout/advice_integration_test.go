// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type adviceDay struct {
	*runnerEnv
	ctx      context.Context
	proposal sellerday.AdviceProposal
	now      time.Time
}

func setupAdvice(t *testing.T) adviceDay {
	t.Helper()
	return setupAdviceWith(t, integration.AnyMap{"granted": true})
}

func setupAdviceWith(t *testing.T, grant integration.AnyMap) adviceDay {
	t.Helper()
	re := setupRunner(t)
	id := ids.MustParse(apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv)))
	re.answerHome(t, grant)
	ctx := re.homeReader(t)
	now := clocktest.Now(t).UTC().Truncate(time.Microsecond)
	line := sellerday.AdviceLine{Widget: "deals", SubjectType: "deal", Subject: id, Purpose: "follow-up", Source: id}
	proposal := sellerday.AdviceProposal{
		ReaderZone: "UTC", Line: line, Generation: 1, Rules: "r1", Facts: "f1", Judged: now, GoodUntil: now.Add(time.Hour), MaxAge: time.Hour,
		Evidence: []sellerday.AdviceSource{{Kind: "deal", ID: id, Version: 1}},
		Summary:  sellerday.AdviceSummary{ActionSources: []ids.UUID{id}, ReasonSources: []ids.UUID{id}, Action: "Send a quote", Reason: "The buyer requested pricing."},
	}
	d := adviceDay{re, ctx, proposal, now}
	d.proposal.Access = d.prepare(t).Access
	return d
}

func (re *runnerEnv) answerHome(t *testing.T, answer integration.AnyMap) {
	t.Helper()
	if status := re.Call(t, http.MethodPut, homeGrantPath, answer, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
}

// homeReader signs in with the passport the Home grant names now.
func (re *runnerEnv) homeReader(t *testing.T) context.Context {
	t.Helper()
	var passport ids.UUID
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review' AND user_id=@reader`, pgx.StrictNamedArgs{"reader": re.sessionUser(t)}).Scan(&passport); err != nil {
		t.Fatal(err)
	}
	reader, err := compose.IdentityService(re.pool).AuthenticateAgentByID(re.wsCtx, ids.From[ids.PassportKind](passport))
	if err != nil {
		t.Fatal(err)
	}
	return principal.WithActor(re.wsCtx, reader.Principal())
}

func (d adviceDay) prepare(t *testing.T) sellerday.AdviceAttempt {
	t.Helper()
	var next sellerday.AdviceAttempt
	if err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
		var err error
		next, err = sellerday.PrepareAdvice(d.ctx, tx, d.proposal.Line, d.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return next
}

func (d adviceDay) publish(proposal sellerday.AdviceProposal) error {
	ctx := principal.WithCorrelationID(d.ctx, ids.NewV7())
	return database.WithTx(ctx, d.pool, func(tx pgx.Tx) error {
		_, err := sellerday.PublishAdvice(ctx, tx, proposal, d.now)
		return err
	})
}

func TestAdviceFirstWritersSerialize(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	ready := make(chan struct{})
	done := make(chan error, 2)
	for generation := range 2 {
		p := d.proposal
		p.Generation = int64(generation + 1)
		go func() { <-ready; done <- d.publish(p) }()
	}
	close(ready)
	first, second := <-done, <-done
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, apperrors.ErrConflict) {
		t.Fatalf("first writers: %v, %v", first, second)
	}
}

func (d adviceDay) history(t *testing.T, line sellerday.AdviceLine) []sellerday.AdviceVersion {
	t.Helper()
	var history []sellerday.AdviceVersion
	if err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
		var err error
		history, err = sellerday.AdviceHistory(d.ctx, tx, line, d.readAt())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return history
}

func TestAdviceHistoryNeverRevivesAnOlderAnswer(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	p := d.proposal
	for n := int64(1); n <= 11; n++ {
		p.Expected, p.Generation = n-1, n
		p.Summary.Action = fmt.Sprintf("Send quote %d", n)
		if err := d.publish(p); err != nil {
			t.Fatalf("publish %d: %v", n, err)
		}
		if err := d.publish(p); err != nil {
			t.Fatalf("replay %d: %v", n, err)
		}
	}
	history := d.history(t, p.Line)
	if len(history) != 10 || history[0].Revision != 11 || history[9].Revision != 2 {
		t.Fatalf("history: %+v", history)
	}
	var published int
	err := d.Owner.QueryRow(d.wsCtx, `SELECT count(*) FROM audit_log a
 JOIN event_outbox o ON o.envelope->'trace'->>'audit_log_id'=a.id::text
 WHERE a.entity_type='user' AND a.entity_id=@reader AND a.after->>'action'='home_advice_published'
 AND a.before IS NULL AND a.after->>'advice_id' IS NOT NULL AND a.after::text NOT LIKE '%Send quote%'`,
		pgx.NamedArgs{"reader": d.sessionUser(t)}).Scan(&published)
	if err != nil || published != 11 {
		t.Fatalf("expected one private publication per revision, got %d: %v", published, err)
	}
	replay := d.proposal
	replay.Expected = 11
	if err := d.publish(replay); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("pruned generation returned %v", err)
	}
	if err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error { return sellerday.WithdrawAdvice(d.ctx, tx, p.Line, 11, d.now) }); err != nil {
		t.Fatal(err)
	}
	if len(d.history(t, p.Line)) != 0 {
		t.Fatal("an older revision resurfaced")
	}
}

func TestAdviceIncompleteResultKeepsOnlyItsOwnPreviousVersion(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	for i := range 20 {
		p := d.proposal
		p.Line.Purpose = fmt.Sprintf("question-%d", i)
		if err := d.publish(p); err != nil {
			t.Fatal(err)
		}
		p.Generation, p.Expected = 2, 1
		p.Summary.Action = "Confirm delivery"
		if i == 3 {
			p.Summary.Action = ""
		}
		err := d.publish(p)
		if i == 3 && !errors.Is(err, apperrors.ErrInvalidArgument) || i != 3 && err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
	}
	for i := range 20 {
		line := d.proposal.Line
		line.Purpose = fmt.Sprintf("question-%d", i)
		history := d.history(t, line)
		want := 2
		if i == 3 {
			want = 1
		}
		if len(history) != want || history[0].Revision != int64(want) {
			t.Fatalf("line %d: %+v", i, history)
		}
	}
}

func TestAdviceLosesItsSource(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	if err := d.publish(d.proposal); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(d.wsCtx, `UPDATE deal SET archived_at=now() WHERE id=@id`, pgx.StrictNamedArgs{"id": d.proposal.Line.Subject}); err != nil {
		t.Fatal(err)
	}
	if len(d.history(t, d.proposal.Line)) != 0 {
		t.Fatal("an archived deal remained visible")
	}
	if err := d.publish(d.proposal); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("replay exposed an archived deal: %v", err)
	}
}

func TestAdviceErasureAndGrantWithdrawal(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	p := d.proposal
	if err := d.publish(p); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
		return sellerday.EraseAdviceCopiesTx(d.ctx, tx, "deal", []ids.UUID{p.Line.Subject})
	}); err != nil {
		t.Fatal(err)
	}
	if len(d.history(t, p.Line)) != 0 {
		t.Fatal("the erased price remains visible")
	}
	var cleared bool
	if err := d.Owner.QueryRow(d.wsCtx, `SELECT payload='{}' AND evidence='[]' AND withdrawn_at IS NOT NULL FROM home_advice_revision WHERE subject_id=@id`, pgx.StrictNamedArgs{"id": p.Line.Subject}).Scan(&cleared); err != nil || !cleared {
		t.Fatalf("source bytes retained: %v", err)
	}
	if err := d.publish(p); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale callback: %v", err)
	}
	if status := d.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": false}, nil, nil); status != http.StatusOK {
		t.Fatalf("revoke: %d", status)
	}
	err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
		_, err := sellerday.AdviceHistory(d.ctx, tx, p.Line, d.readAt())
		return err
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("withdrawn grant: %v", err)
	}
}

func TestAdviceQuotaProtectsExistingHeads(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	p := d.proposal
	capacity := func() error {
		return database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error { _, err := sellerday.PrepareAdvice(d.ctx, tx, p.Line, d.now); return err })
	}
	if err := capacity(); err != nil {
		t.Fatal(err)
	}
	for i := range 257 {
		p.Line.Purpose = fmt.Sprintf("quote-%d", i)
		err := d.publish(p)
		if i == 256 {
			if !errors.Is(err, apperrors.ErrBudgetExceeded) || !errors.Is(capacity(), apperrors.ErrBudgetExceeded) {
				t.Fatalf("new line when full: %v", err)
			}
			break
		}
		if err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
	}
	p.Line.Purpose = "quote-0"
	if err := capacity(); err != nil {
		t.Fatal(err)
	}
	p.Expected, p.Generation = 1, 2
	if err := d.publish(p); err != nil {
		t.Fatal(err)
	}
	if len(d.history(t, p.Line)) != 2 {
		t.Fatal("an existing line was evicted")
	}
}

func TestAdviceScrubKeepsAnUnrelatedDeal(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	secondReviewDeal(t, d.runnerEnv, apptest.DiscoverSeededPipeline(t, d.AppEnv))
	var other ids.UUID
	if err := d.Owner.QueryRow(d.wsCtx, `SELECT id FROM deal WHERE name='Birch renewal'`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	p := d.proposal
	p.Line.Source, p.Line.Subject = other, other
	p.Summary.ActionSources, p.Summary.ReasonSources = []ids.UUID{other}, []ids.UUID{other}
	p.Evidence = []sellerday.AdviceSource{{Kind: "deal", ID: other, Version: 1}}
	for _, proposal := range []sellerday.AdviceProposal{p, d.proposal} {
		if err := d.publish(proposal); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
		_, err := storekit.AuditEvent(d.ctx, tx, "erase", "deal", other, map[string]bool{"erased": true})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(d.history(t, p.Line)) != 0 || len(d.history(t, d.proposal.Line)) != 1 {
		t.Fatal("the scrub missed its subject or cleared an unrelated deal")
	}
}

func TestAdviceCanReplaceExpiredAndWithdrawnHeads(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	p := d.proposal
	for n := range int64(3) {
		next := d.prepare(t)
		if next.Expected != n || next.Retired != (n == 2) {
			t.Fatalf("head before %d: %+v", n+1, next)
		}
		p.Generation, p.Expected = next.Generation, next.Expected
		p.Judged, p.GoodUntil = d.now, d.now.Add(time.Hour)
		if err := d.publish(p); err != nil {
			t.Fatal(err)
		}
		switch n {
		case 0:
			d.now = p.GoodUntil
			if history := d.history(t, p.Line); len(history) != 1 || history[0].Validity.AllowAction {
				t.Fatal("expired answer must be historical")
			}
		case 1:
			if err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error { return sellerday.WithdrawAdvice(d.ctx, tx, p.Line, 2, d.now) }); err != nil {
				t.Fatal(err)
			}
		case 2:
			if history := d.history(t, p.Line); len(history) != 1 || !history[0].Validity.AllowAction || history[0].Revision != 3 {
				t.Fatal("a fresh answer did not replace the withdrawal")
			}
		}
	}
}

func (d adviceDay) readAt() sellerday.AdviceRead {
	return sellerday.AdviceRead{Now: d.now, Zone: "UTC", Rules: d.proposal.Rules, Facts: d.proposal.Facts}
}

func TestAdviceOnlyKeepsVerifiedClaimsAfterAging(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	p := d.proposal
	p.Summary.When.DueOn = d.now.AddDate(0, 0, -1).Format(time.DateOnly)
	if err := d.publish(p); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("uncited date: %v", err)
	}
	p.Summary.WhenSources = []ids.UUID{p.Line.Subject}
	if err := d.publish(p); err != nil {
		t.Fatal(err)
	}
	read := func(at sellerday.AdviceRead) sellerday.AdviceVersion {
		t.Helper()
		var got sellerday.AdviceVersion
		if err := database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
			var err error
			got, err = sellerday.CurrentAdvice(d.ctx, tx, p.Line, at)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	at := d.readAt()
	at.When = p.Summary.When
	if current := read(at); current.Summary.Action != p.Summary.Action {
		t.Fatalf("fresh advice: %+v", current)
	}
	at.Now = d.now.Add(time.Hour)
	if old := read(at); old.Summary.Reason != "" || old.Summary.Action != "" {
		t.Fatal("unverified claims survived")
	}
	at.VerifyReason = func(revision ids.UUID, facts string, sources []ids.UUID) string {
		if revision == ids.Nil || facts == "" || len(sources) != 1 || sources[0] != p.Line.Subject {
			t.Fatal("missing proof")
		}
		return p.Summary.Reason
	}
	if old := read(at); old.Summary.Action != "" || old.Summary.Reason != p.Summary.Reason || !old.Judged.Equal(d.now) || old.Summary.When.DueOn != p.Summary.When.DueOn {
		t.Fatal("expected only the dated reason")
	}
	at.Completed = true
	if old := read(at); old.Summary.Action != "" || old.Summary.Reason != "" {
		t.Fatal("completed action remained")
	}
	at.Completed = false
	at.Rules = "new-policy"
	if old := read(at); old.Summary.Reason != "" {
		t.Fatal("an earlier policy remained in force")
	}
}

func TestAdviceRejectsUncitedAndExpiredProposals(t *testing.T) {
	t.Parallel()
	d := setupAdvice(t)
	p := d.proposal
	p.Summary.ActionSources = []ids.UUID{ids.NewV7()}
	if err := d.publish(p); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("unrelated evidence: %v", err)
	}
	d.now = d.proposal.GoodUntil
	if err := d.publish(d.proposal); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("expired during review: %v", err)
	}
	if len(d.history(t, p.Line)) != 0 {
		t.Fatal("an unsupported answer was published")
	}
}

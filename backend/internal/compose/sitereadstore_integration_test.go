// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The deep-read dossier: a human's start creates the queued row, a second
// start while one is in flight JOINS it (uq_site_read_inflight), the
// worker advances it queued → running → deferred or terminal through guarded CAS
// updates, and every read of it is scoped to the company the caller
// can see.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// siteReadCompany types a harness-seeded untyped company id for the store calls.
func siteReadCompany(u ids.UUID) ids.CompanyID { return ids.From[ids.CompanyKind](u) }

// siteReadWorkerCtx is the worker's context shape before a claim: the job binds
// the workspace, and the worker principal names no human — exactly what
// Begin/Finish run under. Built through the worker's own binding rather than
// restated, because every transition announces itself to the AI-activity
// projection and the announcement needs the actor and correlation that binding
// stamps.
func siteReadWorkerCtx(e *integration.Env) context.Context {
	return withClaimedRequester(context.Background(), "", ids.Nil)
}

func TestSiteReadStartCreatesAQueuedDossierAndAReClickJoinsIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	ctx := e.As(e.Rep1, nil, integration.AdminPerms)
	company := siteReadCompany(e.SeedCompany(t, "Acme", &e.Rep1))

	first, joined, err := store.StartSiteRead(ctx, company, "https://acme.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatalf("StartSiteRead: %v", err)
	}
	if joined {
		t.Fatal("the first start reports joined — there was nothing to join")
	}
	if first.Status != "queued" || first.SeedURL != "https://acme.example" {
		t.Fatalf("started read = %+v, want a queued dossier for the seed url", first)
	}

	// The SPA's poll sees the queued row.
	got, err := store.GetSiteRead(ctx, company, first.ID)
	if err != nil {
		t.Fatalf("GetSiteRead: %v", err)
	}
	if got.ID != first.ID || got.Status != "queued" || got.StartedAt != nil || got.FinishedAt != nil {
		t.Fatalf("polled read = %+v, want the queued dossier untouched by any worker", got)
	}

	// Re-clicking while the read is in flight joins it: same id, no rival row.
	second, joined, err := store.StartSiteRead(ctx, company, "https://acme.example", "human:"+e.Rep2.String())
	if err != nil {
		t.Fatalf("second StartSiteRead: %v", err)
	}
	if !joined || second.ID != first.ID {
		t.Fatalf("second start = (id %s, joined %t), want to join %s", second.ID, joined, first.ID)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM site_read WHERE company_id = $1`, company); n != 1 {
		t.Fatalf("re-clicking created %d dossiers, want the one in flight", n)
	}
}

func TestSiteReadWorkerAdvancesTheDossierThroughGuardedTransitions(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	human := e.As(e.Rep1, nil, integration.AdminPerms)
	worker := siteReadWorkerCtx(e)
	company := siteReadCompany(e.SeedCompany(t, "Acme", &e.Rep1))

	read, _, err := store.StartSiteRead(human, company, "https://acme.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatalf("StartSiteRead: %v", err)
	}

	// The pickup is a CAS: the first Begin flips queued → running and hands
	// back the claimed row's own identity; a second worker claiming the same
	// read is told there is nothing to begin.
	claim, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute)
	if err != nil {
		t.Fatalf("BeginSiteRead: %v", err)
	}
	if claim.CompanyID == nil || claim.SeedURL != read.SeedURL || *claim.CompanyID != company.UUID {
		t.Fatalf("the claim reports %q/%s, want the dossier's own seed and company", claim.SeedURL, claim.CompanyID)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("second BeginSiteRead → %v, want ErrNotFound (the read is no longer queued)", err)
	}
	running, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if running.Status != "running" || running.StartedAt == nil {
		t.Fatalf("after Begin the read is %+v, want running with started_at stamped", running)
	}

	// Finish records the whole crawl report in one terminal write.
	stopped := "page_cap"
	proposal, other := stageApprovalForTask(t, e).UUID, stageApprovalForTask(t, e).UUID
	err = store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{
		Status: "partial",
		Pages: []contacts.SiteReadPage{
			{URL: "https://acme.example/", Kind: "home"},
			{URL: "https://acme.example/impressum", Kind: "impressum"},
		},
		Skipped:       []contacts.SiteReadSkip{{URL: "https://acme.example/blog", Reason: "robots"}},
		StoppedReason: &stopped,
		FactCount:     7,
		ProposalIDs:   []ids.UUID{proposal, other, proposal},
	})
	if err != nil {
		t.Fatalf("FinishSiteRead: %v", err)
	}
	done, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "partial" || done.FinishedAt == nil || done.FactCount != 7 {
		t.Fatalf("finished read = %+v, want partial with fact_count 7 and finished_at stamped", done)
	}
	if len(done.Pages) != 2 || done.Pages[1].Kind != "impressum" ||
		len(done.Skipped) != 1 || done.Skipped[0].Reason != "robots" {
		t.Fatalf("crawl report did not round-trip: pages %+v skipped %+v", done.Pages, done.Skipped)
	}
	if done.StoppedReason == nil || *done.StoppedReason != "page_cap" {
		t.Fatalf("stopped_reason = %v, want page_cap", done.StoppedReason)
	}
	if len(done.ProposalIDs) != 2 || done.ProposalIDs[0] != proposal || done.ProposalIDs[1] != other ||
		e.WsCount(t, `SELECT count(*) WHERE ARRAY(SELECT approval_id FROM site_read_proposal WHERE site_read_id = $1 ORDER BY position) = ARRAY[$2::uuid, $3::uuid]`, read.ID, proposal, other) != 1 {
		t.Fatalf("proposal_ids = %v, want [%s %s] with keyed rows in that order: staging order, a repeat kept once", done.ProposalIDs, proposal, other)
	}

	// The terminal write is a CAS too: a finished read cannot finish again.
	if err := store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{Status: "done"}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("second FinishSiteRead → %v, want ErrNotFound (the read is no longer running)", err)
	}

	// The in-flight uniqueness covers only queued/running: with the read
	// finished, a fresh start mints a NEW dossier instead of joining a done one.
	again, joined, err := store.StartSiteRead(human, company, "https://acme.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatalf("StartSiteRead after finish: %v", err)
	}
	if joined || again.ID == read.ID {
		t.Fatalf("a start after the read finished joined the finished dossier (id %s, joined %t)", again.ID, joined)
	}
}

func TestSiteReadBudgetDeferralKeepsProgressAndJoinsUntilDue(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	human := e.As(e.Rep1, nil, integration.AdminPerms)
	worker := siteReadWorkerCtx(e)
	company := siteReadCompany(e.SeedCompany(t, "Acme", &e.Rep1))
	read, _, err := store.StartSiteRead(human, company, "https://acme.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatal(err)
	}
	claim, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	progressPages := []contacts.SiteReadPage{{URL: "https://acme.example", Kind: "home"}, {URL: "https://acme.example/imprint", Kind: "impressum"}}
	if err := store.UpdateSiteReadProgress(worker, read.ID, claim.ClaimedAt, "extracting", progressPages, time.Hour); err != nil {
		t.Fatal(err)
	}
	next := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	if err := store.DeferSiteRead(worker, read.ID, next, contacts.SiteReadBudgetDetail); err != nil {
		t.Fatal(err)
	}

	deferred, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if deferred.Status != "deferred" || deferred.StatusCode == nil || *deferred.StatusCode != "budget_deferred" ||
		deferred.StatusDetail == nil || deferred.NextAttemptAt == nil || !deferred.NextAttemptAt.Equal(next) {
		t.Fatalf("deferred dossier = %+v", deferred)
	}
	if deferred.PagesRead != 2 || len(deferred.Pages) != 2 || deferred.Pages[1].URL != "https://acme.example/imprint" || deferred.FinishedAt != nil {
		t.Fatalf("deferral discarded progress or became terminal: %+v", deferred)
	}
	joined, didJoin, err := store.StartSiteRead(human, company, read.SeedURL, "human:"+e.Rep2.String())
	if err != nil {
		t.Fatal(err)
	}
	if !didJoin || joined.ID != read.ID {
		t.Fatalf("start during deferral = (%s, %t), want join %s", joined.ID, didJoin, read.ID)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("claim before next_attempt_at: %v, want ErrNotFound", err)
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE site_read SET next_attempt_at = now() - interval '1 second' WHERE id = $1`, read.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); err != nil {
		t.Fatalf("claim due deferred read: %v", err)
	}
	resumed, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != "running" || resumed.StatusCode != nil || resumed.StatusDetail != nil || resumed.NextAttemptAt != nil || resumed.PagesRead != 2 {
		t.Fatalf("resumed dossier = %+v", resumed)
	}
}

func TestSiteReadWorkerReclaimsAStaleRunningDossier(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	human := e.As(e.Rep1, nil, integration.AdminPerms)
	worker := siteReadWorkerCtx(e)
	company := siteReadCompany(e.SeedCompany(t, "Acme", &e.Rep1))
	read, _, err := store.StartSiteRead(human, company, "https://acme.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 20*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE site_read
			SET started_at = now() - interval '11 minutes' WHERE id = $1`, read.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 20*time.Minute); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("reclaim before configured timeout: %v, want ErrNotFound", err)
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE site_read
			SET started_at = now() - interval '21 minutes' WHERE id = $1`, read.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	claim, err := store.BeginSiteRead(worker, read.ID, 20*time.Minute)
	if err != nil {
		t.Fatalf("reclaim stale running dossier: %v", err)
	}
	if claim.CompanyID == nil || *claim.CompanyID != company.UUID {
		t.Fatalf("reclaimed target = %v, want %s", claim.CompanyID, company)
	}
}

func TestSiteReadIsScopedToTheCompanyTheCallerCanSee(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	admin := e.As(e.Rep1, nil, integration.AdminPerms)
	companyA := siteReadCompany(e.SeedCompany(t, "Company A", &e.Rep1))
	companyB := siteReadCompany(e.SeedCompany(t, "Company B", &e.Rep1))

	read, _, err := store.StartSiteRead(admin, companyA, "https://a.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatalf("StartSiteRead: %v", err)
	}

	// A read id fetched under the WRONG company is a 404: the dossier
	// is addressed through its company, never as a free-floating id.
	if _, err := store.GetSiteRead(admin, companyB, read.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("GetSiteRead under another company → %v, want ErrNotFound", err)
	}

	// A company capture-private to another rep is invisible (a company is
	// otherwise readable by every seat): starting a read on it is the
	// existence-hiding 404, not a permission error.
	foreignID := e.SeedCompany(t, "Rep3's Company", &e.Rep3)
	e.MakeCapturePrivate(t, "company", foreignID, e.Rep3)
	foreign := siteReadCompany(foreignID)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"company": {Create: true, Read: true, Update: true},
		},
		RowScope: principal.RowScopeTeam,
	})
	if _, _, err := store.StartSiteRead(rep, foreign, "https://foreign.example", "human:"+e.Rep1.String()); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("StartSiteRead on an invisible company → %v, want ErrNotFound", err)
	}
	if _, err := store.GetSiteRead(rep, foreign, read.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("GetSiteRead on an invisible company → %v, want ErrNotFound", err)
	}
}

func TestATransientlyFailedReadIsClaimedAgainWhenItsRetryFallsDue(t *testing.T) {
	t.Parallel()
	// A 403 from an edge's bot protection is not the site's final answer, so the
	// failure names a time to try again. Without the claim honoring it the retry
	// time would be state nothing reads, and one bad minute would settle a live
	// company's site for ever.
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	human := e.As(e.Rep1, nil, integration.AdminPerms)
	worker := siteReadWorkerCtx(e)
	company := siteReadCompany(e.SeedCompany(t, "Surfe", &e.Rep1))
	read, _, err := store.StartSiteRead(human, company, "https://surfe.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	next := time.Now().UTC().Add(6 * time.Hour).Truncate(time.Second)
	if err := store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{
		Status:        "failed",
		StatusCode:    "bot_blocked",
		StatusDetail:  "The site answered 403 — bot protection refused the read.",
		NextAttemptAt: &next,
	}); err != nil {
		t.Fatalf("finish as bot_blocked: %v", err)
	}

	failed, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.StatusCode == nil || *failed.StatusCode != "bot_blocked" || failed.StatusDetail == nil {
		t.Fatalf("failed dossier lost its diagnosis: %+v", failed)
	}
	if failed.NextAttemptAt == nil || !failed.NextAttemptAt.Equal(next) {
		t.Fatalf("failed dossier did not keep its retry time: %+v", failed)
	}

	// Not yet due: the failure stands.
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("claim before next_attempt_at: %v, want ErrNotFound", err)
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`UPDATE site_read SET next_attempt_at = now() - interval '1 second' WHERE id = $1`, read.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); err != nil {
		t.Fatalf("claim due failed read: %v", err)
	}
	retried, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retried.Status != "running" || retried.StatusCode != nil || retried.NextAttemptAt != nil {
		t.Fatalf("retried dossier = %+v, want a clean running claim", retried)
	}
}

func TestAPermanentlyFailedReadIsNeverClaimedAgain(t *testing.T) {
	t.Parallel()
	// A domain that does not resolve will not resolve tomorrow either. It sets
	// no retry time, and nothing may re-claim it — re-crawling those is the
	// noise the retry arm must not create.
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	human := e.As(e.Rep1, nil, integration.AdminPerms)
	worker := siteReadWorkerCtx(e)
	company := siteReadCompany(e.SeedCompany(t, "Nowhere", &e.Rep1))
	read, _, err := store.StartSiteRead(human, company, "https://nowhere.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{
		Status:       "failed",
		StatusCode:   "dns",
		StatusDetail: "The domain name does not resolve to a server.",
	}); err != nil {
		t.Fatalf("finish as dns: %v", err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("claim of a terminal failure: %v, want ErrNotFound", err)
	}
}

func TestASucceededReadCarriesNoDiagnosis(t *testing.T) {
	t.Parallel()
	// The columns say what went wrong. A read that worked has nothing to say
	// there, and the store refuses the contradiction rather than storing it.
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	human := e.As(e.Rep1, nil, integration.AdminPerms)
	worker := siteReadWorkerCtx(e)
	company := siteReadCompany(e.SeedCompany(t, "Fine", &e.Rep1))
	read, _, err := store.StartSiteRead(human, company, "https://fine.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginSiteRead(worker, read.ID, 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	err = store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{
		Status: "done", StatusCode: "tls", StatusDetail: "not a failure",
	})
	if err == nil {
		t.Fatal("a done read accepted a failure diagnosis")
	}
	if err := store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{
		Status: "failed", StatusCode: "bot_blocked",
	}); err == nil {
		t.Fatal("a failure was accepted with no sentence a human can act on")
	}
}

// A reclaim hands the read to a new attempt, and the abandoned one may still
// be running. Its terminal write must not land: the pages, facts and legal
// entities it carries are the ones IT crawled, and the dossier now belongs to
// somebody else. Running alone never told the two apart, because a reclaim
// puts a running row back into running.
func TestAReclaimedReadRefusesTheAbandonedAttemptsTerminalWrite(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	store := contacts.NewStore(e.DB())
	human := e.As(e.Rep1, nil, integration.AdminPerms)
	worker := siteReadWorkerCtx(e)
	company := siteReadCompany(e.SeedCompany(t, "Acme", &e.Rep1))
	read, _, err := store.StartSiteRead(human, company, "https://acme.example", "human:"+e.Rep1.String())
	if err != nil {
		t.Fatal(err)
	}
	stale, err := store.BeginSiteRead(worker, read.ID, 20*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// Age the lease past its own interval so the next Begin reclaims it.
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE site_read
			SET started_at = now() - interval '21 minutes' WHERE id = $1`, read.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	live, err := store.BeginSiteRead(worker, read.ID, 20*time.Minute)
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if live.ClaimedAt.Equal(stale.ClaimedAt) {
		t.Fatalf("the reclaim stamped the same lease %v, so the two attempts are indistinguishable", live.ClaimedAt)
	}

	// The abandoned attempt comes back with a full report. It is refused.
	if err := store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{
		Status: "done", FactCount: 99, ClaimedAt: &stale.ClaimedAt,
	}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("the abandoned attempt finished the read → %v, want ErrNotFound", err)
	}
	running, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if running.Status != "running" || running.FactCount == 99 {
		t.Fatalf("after the refused write the read is %+v, want still running with none of the abandoned attempt's findings", running)
	}

	// The attempt that holds it still finishes.
	if err := store.FinishSiteRead(worker, read.ID, contacts.FinishSiteReadInput{
		Status: "done", FactCount: 3, ClaimedAt: &live.ClaimedAt,
	}); err != nil {
		t.Fatalf("the holding attempt finished → %v, want it recorded", err)
	}
	done, err := store.GetSiteRead(human, company, read.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "done" || done.FactCount != 3 {
		t.Fatalf("finished read = %+v, want done with the holding attempt's three facts", done)
	}
}

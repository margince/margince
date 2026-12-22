// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package readproposals

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/migrations"
)

// arraysDropped is the core migration that drops both proposal_ids arrays once
// this package's task has finished.
const arraysDropped = "the_read_lists_drop_their_arrays"

// upgrade is an installation's migrator over this package's database, judging
// the gated migration by the worker's ledger of this package's task.
type upgrade struct {
	owner *pgx.Conn
	core  dbmigrate.Namespace
}

// withArrays puts the test's database where an upgraded installation stands
// until its task finishes. Both arrays are there, and the migration dropping
// them is pending.
func withArrays(t *testing.T) upgrade {
	t.Helper()
	core, err := migrations.Core()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(core.Migrations, func(m dbmigrate.Migration) bool { return m.Name == arraysDropped })
	if at < 0 {
		t.Fatalf("no core migration is named %s", arraysDropped)
	}
	u := upgrade{owner: testworkspace.FreshOwnerConn(t), core: core}
	ctx := context.Background()
	if err := pgx.BeginFunc(ctx, u.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, core.Migrations[at].DownSQL); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM schema_migrations_core WHERE version = $1`, core.Migrations[at].Version)
		return err
	}); err != nil {
		t.Fatalf("reverting %s: %v", arraysDropped, err)
	}
	u.core.DataTaskDone = datatask.Ledger([]datatask.Task{DataTask()})
	return u
}

// up runs the migrator and reports whether it left the drop pending.
func (u upgrade) up(t *testing.T) (deferred bool) {
	t.Helper()
	report, err := dbmigrate.UpWithReport(context.Background(), u.owner, u.core)
	if err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	for _, d := range report.Deferred {
		if d.Name == arraysDropped && d.Task == DataTask().ID {
			deferred = true
		}
	}
	return deferred
}

func (u upgrade) arraysPresent(t *testing.T) int {
	t.Helper()
	var n int
	if err := u.owner.QueryRow(context.Background(), `SELECT count(*) FROM pg_attribute
		WHERE attrelid IN ('site_read'::regclass, 'transcript_read'::regclass)
		  AND attname = 'proposal_ids' AND NOT attisdropped`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// readLists reads both reads' proposal lists through the module readers.
func readLists(t *testing.T, e *testworkspace.Fixture, site, transcript ids.UUID) (siteList, transcriptList []ids.UUID) {
	t.Helper()
	ctx := e.Admin()
	read, err := contacts.NewStore(e.DB()).GetOnboardingSiteRead(ctx, site)
	if err != nil {
		t.Fatalf("reading the site read: %v", err)
	}
	var activity ids.ActivityID
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT activity_id FROM transcript_read WHERE id = $1`, transcript).Scan(&activity)
	}); err != nil {
		t.Fatal(err)
	}
	reading, err := activities.NewStore(e.DB()).GetTranscriptRead(ctx, activity, transcript)
	if err != nil {
		t.Fatalf("reading the transcript read: %v", err)
	}
	return read.ProposalIDs, reading.ProposalIDs
}

// finishRunning starts a site read and a transcript read and finishes each
// through its module writer, staging list.
func finishRunning(t *testing.T, e *testworkspace.Fixture, list []ids.UUID) (site, transcript ids.UUID) {
	t.Helper()
	ctx := e.Admin()
	site = ids.NewV7()
	e.WsExec(t, `INSERT INTO site_read (id, target_kind, seed_url, requested_by, status, started_at)
		VALUES ($1, 'onboarding', 'https://acme.example', 'human:x', 'running', now())`, site)
	if err := contacts.NewStore(e.DB()).FinishSiteRead(ctx, site, contacts.FinishSiteReadInput{
		Status: "done", ProposalIDs: list,
	}); err != nil {
		t.Fatalf("finishing the site read: %v", err)
	}
	activity := ids.NewV7()
	transcript = ids.NewV7()
	e.WsExec(t, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Fleet renewal', now(), 'manual', 'human:x')`, activity)
	e.WsExec(t, `INSERT INTO transcript_read (id, activity_id, requested_by, status, started_at)
		VALUES ($1, $2, 'human:x', 'running', now())`, transcript, activity)
	if err := activities.NewStore(e.DB()).FinishTranscriptRead(ctx, transcript, activities.TranscriptReadOutcome{
		Status: activities.TranscriptReadDone, ProposalIDs: list,
	}); err != nil {
		t.Fatalf("finishing the transcript read: %v", err)
	}
	return site, transcript
}

// An upgraded installation keeps the arrays until the task has finished, and
// drops them on the next run. While an array exists the writers keep it equal
// to its keyed rows. The readers read it, so a list not yet copied is whole.
// Once the arrays are gone the keyed rows serve, and the copy still runs.
func TestTheArraysGoOnlyAfterTheTaskAndTheCodeRunsOnBothSchemas(t *testing.T) {
	t.Parallel()
	e := testworkspace.Setup(t)
	u := withArrays(t)
	first, second := approval(t, e), approval(t, e)
	olderSite, olderTranscript := u.olderSiteRead(t, e, first, second), u.olderTranscriptRead(t, e, second, first)

	if !u.up(t) || u.arraysPresent(t) != 2 {
		t.Fatal("the arrays went, or their drop was not deferred, before the task ran")
	}
	if siteList, transcriptList := readLists(t, e, olderSite, olderTranscript); !slices.Equal(siteList, []ids.UUID{first, second}) ||
		!slices.Equal(transcriptList, []ids.UUID{second, first}) {
		t.Fatalf("before the copy the readers read %v and %v, want the lists the arrays hold", siteList, transcriptList)
	}
	newSite, newTranscript := finishRunning(t, e, []ids.UUID{second})
	if n := e.WsCount(t, `SELECT (SELECT count(*) FROM site_read WHERE id = $1 AND proposal_ids = ARRAY[$3::uuid])
		+ (SELECT count(*) FROM transcript_read WHERE id = $2 AND proposal_ids = ARRAY[$3::uuid])`,
		newSite, newTranscript, second); n != 2 {
		t.Fatal("a writer left an array unequal to the keyed rows it wrote, so the copy would merge a stale list")
	}

	e.RunDataTask(systemCtx(e), t, DataTask())
	if siteList, transcriptList := readLists(t, e, olderSite, olderTranscript); !slices.Equal(siteList, []ids.UUID{first, second}) ||
		!slices.Equal(transcriptList, []ids.UUID{second, first}) {
		t.Fatalf("with the arrays present the readers read %v and %v, want the copied lists", siteList, transcriptList)
	}

	if u.up(t) || u.arraysPresent(t) != 0 {
		t.Fatal("the run after the task did not drop both arrays")
	}
	if siteList, transcriptList := readLists(t, e, olderSite, olderTranscript); !slices.Equal(siteList, []ids.UUID{first, second}) ||
		!slices.Equal(transcriptList, []ids.UUID{second, first}) {
		t.Fatalf("with the arrays gone the readers read %v and %v, want the keyed lists", siteList, transcriptList)
	}
	laterSite, laterTranscript := finishRunning(t, e, []ids.UUID{first, second})
	if siteList, transcriptList := readLists(t, e, laterSite, laterTranscript); !slices.Equal(siteList, []ids.UUID{first, second}) ||
		!slices.Equal(transcriptList, []ids.UUID{first, second}) {
		t.Fatalf("a read finished without the arrays reads %v and %v, want its staged list", siteList, transcriptList)
	}
	ctx := systemCtx(e)
	for _, step := range DataTask().Steps {
		if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
			out, err := step.Batch(ctx, tx, datatask.BatchIn{Limit: 100})
			if err == nil && (out.Changed != 0 || !out.Done) {
				t.Errorf("%s without the arrays changed %d read(s), done %v, want none and done", step.Name, out.Changed, out.Done)
			}
			return err
		}); err != nil {
			t.Fatalf("%s without the arrays: %v", step.Name, err)
		}
	}
}

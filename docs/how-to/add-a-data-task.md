# Add a background data task

Use a data task for a correction whose cost grows with stored records. Keep schema changes in
migrations. Read [Background data corrections](../explanation/data-tasks.md) for execution and
upgrade rules.

1. Add the schema prerequisites as additive migrations. A step that needs the correction's result,
   such as a `VALIDATE`, waits for the task in a migration of its own. See
   [Finish the schema after the task](#finish-the-schema-after-the-task).
2. Add a stable `core/<unix-second>_<name>` task to `dataTaskCatalog` in
   `backend/internal/compose/datataskengine.go`. Declare its version, title, prerequisites and
   ordered steps. Existing task IDs stay registered.
3. Give each step a starting batch limit, a minimum limit, a bounded estimate and its audit policy.
   An unaudited derived-column write must name the runtime writer that follows the same policy.
4. Implement domain writes in the owning module's exported transaction function. The adapter takes
   the executor's `pgx.Tx`; it must not call a store that starts another transaction or make outward product calls. A batch may
   read its immutable provider original through the bounded object-store reader. Preserve the module's
   audit and event policy.
5. Page over an indexed key and advance over every inspected row. A batch that changes nothing may
   still have more rows to inspect. Exclude already corrected rows from writes so a nil-cursor
   replay changes nothing. The estimate must inspect at most its supplied cap plus one row.
6. Test rollback after domain writes, body replay, malformed input and bounded paging through the
   real executor. Add the owning module's real-path regressions. Run the database integration lanes
   as well as `make check`.

The executor supplies a system actor and durable run ID for audit attribution. Keep the run ID.
A reviewed task rebuilds its operator from current authority before using ordinary domain writers.
Keep raw causes and record content out of progress, job arguments, metrics and notices.

A record the step cannot finish without a human is not a failure. Return it in `BatchOut.Action`
with a reason code and a record reference, and add the reason's sentence and remedy as
`datatask.action.<reason>.sentence` and `.remedy` in `backend/internal/shared/kernel/systemtext/operatorcopy.go`.

## Check failures

| Failure | What to change |
|---|---|
| Invalid registration | Supply a unique core ID, positive version, named steps, finite limits and callbacks. |
| Missing audit policy | Choose per-record auditing or explain the existing derived-column exception. |
| No cursor progress | Advance over inspected rows even when none changed. |
| Missing prerequisite | Declare the core migration that supplies the schema the writer reads. |
| Changed ledger version | Refresh progress before controlling the step; do not retry a stale overwrite. |
| Unbounded migration rewrite | Use a data task, or document a finite small-table exception. |
| Removed task ID | Keep the released task in the worker catalog. |
| Table ownership | Put the write in the owning module and inject it through compose. |

## Observe a correction

Read Settings → System health, or use the same catalog from the command line:

```sh
margince-migrate data-tasks status --dsn "$DSN"
margince-migrate data-tasks estimate --dsn "$DSN"
margince-migrate data-tasks run --wait --dsn "$DSN"
```

`run` queues reconciliation and waits for the worker when requested. It never runs a batch in the
CLI process. The database credentials confer operator authority; the HTTP controls require a human
session and the `data_task` read or update grant. A wait stops with an error on a paused or failed
step. Use System health to review the cause before resuming or retrying.

## Run corrections without the worker

On a restored copy whose worker must not start, run the corrections in the CLI process instead:

```sh
margince-migrate data-tasks execute --dsn "$DSN"
```

`execute` uses the same engine and catalog as the worker. It starts no job queue and no event lane,
so no correction reaches a mailbox, a model or an enrichment vendor. The events the corrections
write wait in the outbox for the next worker. It stops at a step waiting longer than 30 seconds to
retry, after 60 attempts in a row that commit nothing, and after `--max-batches` committed batches
(100000 by default).

It prints a verdict before the steps:

- `release`: the release this binary was built as.
- `finished`: true when every step finished at the version this binary runs.
- `done`: how many steps finished.
- `required_versions`: the version of each task this binary runs. A step stored at an older
  version is unfinished, even when it finished at that version, and is named with both numbers.
- `awaiting_review`, `blocked`, `failed` and `unfinished`: each step that did not finish.
- `left_in_scope`: each finished step marked `EmptyWhenDone` whose own estimate still counts rows,
  with the count. These are rows the step saw and left as they were, such as mail whose body was
  erased. Mark a step `EmptyWhenDone` only when its estimate counts rows still to correct; an
  estimate that counts input the step keeps would name it on every run.
- `nothing_inspected`: each finished step that inspected no rows. Such a step proves nothing about
  rows it never saw.
- `needs_action`: each finished step that left records for someone to act on, with their count.

The command fails unless every step finished, none left rows in its scope and none needs action.

## Require a reviewed scope

Set `Manual`, `ReviewVersion` and `Review` on a task that needs an operator’s decision. The callback
must recheck the supplied identities, versions, permissions and dispositions on its transaction.
A digest identifies the plan; current domain checks decide whether the plan is still valid.

Use `Engine.Activate` from a human-only handler with the observed ledger version. Keep the scope
bounded and free of source content. The worker receives the scope and operator in `BatchIn`.
Rebuild that operator’s current authority before each batch. A revoked object grant must stop work.
A changed record can be skipped with a reason and run ID after any partial write has rolled back.

Unreviewed tasks and reviews invalidated by a rule change do not hold up automatic corrections.
The progress report names the need for review. A new activation preserves the previous run and
starts a new cursor. A worker restart under the same rules retains the current cursor and scope.

## Keep startup bounded

Core migrations after the rewrite gate's pinned baseline cannot update or delete existing rows,
merge records, or copy rows with `INSERT … SELECT` without a reviewed exception. A table created in
that migration has no exemption: filling it still scans the source. Anonymous `DO` blocks, procedure calls, queries, bulk copy, materialized-view refresh and `TRUNCATE` need an
exception too: they can change records without a visible row writer. The gate strips procedural
bodies because creating a function does not execute it. A statement after trigger creation also
needs review: even a small insert or schema change may then call a trigger that rewrites many rows.
A file that holds only `SELECT 1`, with or without a `SET LOCAL lock_timeout` before it, needs no exception.

Use a data task for an unbounded correction. For a small, finite catalog such as built-in role
permissions, add one line to `backend/migrationrewrites.txt`:

```text
<version>_role_permissions.up.sql | role | exactly six built-in role documents
```

The first field is the complete migration filename. The second lists the written tables, separated
by commas; use `*` for a procedural call, top-level query or bulk removal. The last field explains the finite bound.
Unused exceptions and exceptions naming a different set of tables fail. This is a large-rewrite
guard, not proof that a migration is schema-only.

The task registry gate compares released task IDs on `origin/main` with the worker's current
catalog. Keep IDs as static literals so the source census can read them. Removing a registration
fails even if its constant remains in the code. A migration may wait for a task, so a released
task stays in the catalog.

## Finish the schema after the task

Some schema steps are safe only once the task has corrected the old rows: a `VALIDATE` of a
`NOT VALID` constraint, or the drop of a column whose data the task copied. Put such a step in a
migration of its own, and name the task on a line of its own at the top of the up file:

```sql
-- pgmigrate:after-data-task core/<unix-second>_<name>
SET LOCAL lock_timeout = '3s';
ALTER TABLE <table> VALIDATE CONSTRAINT <constraint>;
```

`migrate up` skips this migration while the task is not done on the installation, applies every
other migration, and prints a `deferred` line that names the task. The worker then starts and runs
the task. The first `migrate up` after the task is done applies the migration; the API's container
runs `migrate up` each time it starts. A task is done when each of its steps is `done` at the task
version this binary runs, the same rule the worker uses
([`datatask.Finished`](../../backend/internal/platform/datatask/order.go)). A new installation
applies the migration in its first run, because its rows were all written under the rules the
migrations add. So the earlier migrations must not write a row the step would refuse.

The migration may apply after migrations with higher versions, so nothing may depend on it. Such a
file may say only `ALTER TABLE … VALIDATE CONSTRAINT`, `ALTER TABLE … DROP COLUMN` or
`DROP CONSTRAINT`, `DROP INDEX`, `DROP TABLE` (none with `CASCADE`) and `SET LOCAL lock_timeout`.
It may also build a unique index that only the task's cleanup makes possible:
`CREATE UNIQUE INDEX CONCURRENTLY` in a file that also says `-- pgmigrate:no-transaction`, under a
name no other migration says, so no later file can build on it. As in every unwrapped file,
`DROP INDEX CONCURRENTLY IF EXISTS` of the same name goes right before the build.
`TestEveryGatedMigrationSaysOnlyTerminalStatements` (`backend/migrations/afterdatataskshape_test.go`)
refuses any other statement. `TestEveryGatedMigrationNamesATaskTheWorkerRuns`
(`backend/gates/migrationdatatask_test.go`) refuses a task the worker's catalog does not hold. The
down file of a `VALIDATE` reverts nothing; it holds a comment and the lock wait.

A finished task proves only what its steps cover. If a step must leave some rows as they are, such
as a restricted activity, a `VALIDATE` can still fail. Name those rows on a second line, as one
`SELECT`:

```sql
-- pgmigrate:after-no-row SELECT 1 FROM <table> WHERE <the rows the task leaves>
```

Once the task is done, `migrate up` runs that query at each start, and defers the migration while
it finds a row. Give the query a partial index that holds only those rows, so the wait stays cheap.
`1797591709_the_activity_duration_floor_is_validated.up.sql` is the worked example. Use this line
only for rows that leave in time. On an installation that keeps such a row, the migration stays
deferred and the constraint stays `NOT VALID`, while a new installation validates it.

If the rows can never leave, write no validating migration. Leave the constraint `NOT VALID`, and
declare it in `backend/gates/unvalidatedconstraints_test.go` with what a `VALIDATE` would cost. That
gate reads the committed catalog. A constraint that a gated migration validates reads as valid
there, so a waiver for it fails as unused.

## Keep each transaction under the lock budget

A row written to `activity`, `activity_participant`, `activity_link` or `contact_email` fires the
`settlement_evidence_share` trigger. The trigger takes one shared advisory lock for each
conversation the row belongs to: its thread, its correspondent's address or its contact. The lock
is held until commit, so a settlement verdict and a new answer cannot interleave.

Each lock uses a slot in the server's shared lock table. The table holds
`max_locks_per_transaction × (max_connections + max_prepared_transactions)` locks for all sessions
together. A transaction that touches more distinct conversations than that fails with
`out of shared memory` (SQLSTATE 53200). While it runs, every other session has fewer slots left.

So no single transaction writes more than a few thousand rows to these four tables. A data task
stays under that through its step's `Limit`; keep it at a few hundred records. An import commits
each source record on its own. A correction that must touch more rows is a data task, never one
migration statement.

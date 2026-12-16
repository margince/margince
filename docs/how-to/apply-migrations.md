<!-- prose:plain -->
# Apply migrations

Schema changes ship as SQL migrations built into the binary, in two folders. `backend/migrations/core/` is
owned by the main project. `backend/migrations/custom/` is owned by a fork, and the main project never
writes there. `cmd/migrate` applies both, in order, with the **owner role** DSN.
The role the app runs as never owns the schema.

## The main path

```sh
make db-up    # once: start the dev Postgres and create the app role
make migrate  # apply everything pending
```

`make migrate` runs:

```sh
MARGINCE_OWNER_DSN="<the owner DSN>" go run ./cmd/migrate up
```

The DSN reaches the command through the environment instead of the command line. It holds a password, and
any user on the machine can read a command line. The `make` target names its target database with the
password removed (`postgres://***@localhost:15432/margince`), so `migrate-down` says which database it is about to roll back.

## Retire the old Home sentence workers

Before applying [the Home sentence migration](../../backend/migrations/core/1797414031_retire_home_sentences.up.sql),
stop the older workers and let running jobs finish. The migration empties the sentence cache and
removes unfinished jobs for the retired writers. It keeps the table for pending language conversions.
Rolling back cannot restore the generated text. Deals and source messages stay intact.

Once all older workers have stopped, remove their Redis consumer group with
`XGROUP DESTROY <stream> cg:home-advice` on each of `gw:events:crm:activity`,
`gw:events:crm:company` and `gw:events:crm:deal` where the group exists.
Other consumers still need the streams.

## Run the command by hand

```sh
MARGINCE_OWNER_DSN=<owner-dsn> migrate up
MARGINCE_OWNER_DSN=<owner-dsn> migrate down --steps 1
```

`--dsn <owner-dsn>` still works and comes before the environment. Use the environment, so the password stays out of the process list.

- `up` applies every pending core and custom migration.
- `down` rolls back the newest `--steps` migrations (default 1).
  Migrations can roll back, but use `down` only as a dev tool.
  Shipped core migrations only add, and no one edits them.

With no `--dsn`, the DSN comes from `MARGINCE_OWNER_DSN`, else from `MARGINCE_DSN`. The owner value comes first
because every command here runs DDL, and only the owner may run `CREATE TABLE`, `CREATE ROLE` and `CREATE TRIGGER`.
In the rest of the product, `MARGINCE_DSN` is the app role (`NOSUPERUSER NOBYPASSRLS`, no DDL rights).
`MARGINCE_DSN` stays the last option, for an installation that runs everything under one account with enough rights.

An empty `--dsn ""` is refused, so it does not go back to the environment. A script that passes an empty
value then stops. It does not run `down` or `drop-db` against any DSN the environment names.

## Write a migration

Follow this checklist. Fitness tests check several of these rules, so a missed one fails `make check` or `make test-integration`.

1. **Create the pair.** `make migrate-create NAME=<name>` writes two files in `backend/migrations/core/`.
   They are `<unix-seconds>_<name>.up.sql` **and** `.down.sql`.
   You need both files; the runner refuses a missing `.down.sql`.
   The version is that time in seconds, so two branches cannot pick the same number.

   **Never edit a shipped core migration.** Migrations only add.
   To add a value to a `CHECK` list, write a new migration; do not change the old one.

   A migration must still sort after everything on `origin/main`. Another migration may merge while your
   branch waits. Then run `make migrate-create` again and move your SQL across. `make check` reports this
   case (`scripts/check-migration-versions.sh`).
2. **No table carries row-level security.**
   An installation holds one company, so a tenant filter separates nothing.
   A schema test reads the live schema and fails a table that declares a policy.
3. **Keep each enum in step.** A Go enum may mirror a new `CHECK (col IN (...))`.
   Then add the value to that Go `const` set too, or `enumsync_test.go` fails.
4. **`SET LOCAL lock_timeout` limits the wait, never the hold.**
   It limits how long a statement waits for a lock before it gives up.
   Once the statement has the lock, it holds it until the transaction ends.

   The runner normally puts each migration in one transaction. An index built with
   `CREATE INDEX CONCURRENTLY` runs outside it, as the section below shows. Take an `ALTER TABLE ... ADD COLUMN`, then an
   `UPDATE` of every row and a `CHECK`. The migration keeps `ACCESS EXCLUSIVE` while it fills every row.
   Every reader of that table waits that whole time. `lock_timeout` does not keep readers safe while you fill rows.

   On a table with real rows, you cannot fill the rows over many transactions here. One transaction per
   migration is the contract of the runner. So add the column with a `DEFAULT`, so no row is written again. Then fill the rows from app
   code or a job. Then add the `CHECK` as `NOT VALID` and `VALIDATE` it in a **migration of its own**.

   The two steps work only as two files. `NOT VALID` records the rule without a scan, and `VALIDATE` takes
   only `SHARE UPDATE EXCLUSIVE` for itself.

   In the same file, it asks for that lighter lock while the
   `ALTER` still holds `ACCESS EXCLUSIVE` until the commit. Readers and writers then wait as long as a
   plain `ADD CONSTRAINT` would have made them wait. `backend/gates/migrationvalidatesplit_test.go`
   refuses the same-file form. The applied migrations that have it are registered there, because no one edits an applied migration.

   `1787968162_a_brief_names_the_currency_it_normalized_against.up.sql` and
   `1787968163_the_brief_currency_check_is_validated.up.sql` are the worked pair. The second one explains
   why it is a file of its own.

   A `CHECK` that older rows may break needs a `VALIDATE` that runs only when no row breaks it.
   PostgreSQL checks a `NOT VALID` rule again on every update of a row. So a row that breaks it can no longer change.

   That file counts the rows that break each rule. It runs `VALIDATE` on the ones with none.
   For the others it drops the rule and prints a notice with its name and the count. It touches no data.

   On such an installation the code holds the list until the rows are fixed. The approval staging,
   the notice insert and the edition write each refuse a value outside it.
   `1795363398_an_approval_with_an_old_type_stays_updatable.up.sql` is the worked example.
5. **Reach the erase and SAR paths** if the table holds personal data (`piicoverage_test.go`).
   A column that stores the hash of a token is `token_hash bytea` with `CHECK (octet_length(token_hash) = 32)`.
   Its writers and readers hash through `storekit.TokenHashBytes` (`backend/gates/tokenhashformat_test.go`).
6. **Record the schema the migrations build.** Run `make db-up`, then run this from the repository root:

   ```sh
   make test-it DIR=backend/migrations RUN=TestMigrationsBuildTheCommittedSchema IT_ARGS=-update-catalog
   ```

   It writes `backend/migrations/testdata/head_catalog.txt` again. Commit that file with the migration.
   The test runs on its own copy of the migrated template, which `make test-it` builds first.
7. **Give each new table its owner** in `tableOwners` (`backend/gates/tableownerregistry_test.go`).
   Each entry is one line, such as `"my_table": "internal/modules/<name>",`.
8. **Rebuild the [table list](../reference/entity-model/README.md).** It reads `head_catalog.txt` and
   `tableOwners`, so it comes last: `cd backend && go test ./gates -run EntityModel -update-entity-model`.
   A module that owned no table before now needs the line
   `// Tables owned: docs/reference/entity-model/<name>.md.` in its `doc.go`. `<name>` is the name of the module's directory.
9. **Apply and check.** Run `make migrate`, then `make check` or `make test-integration`.

Schema that only a fork needs goes in `backend/migrations/custom/`. It has its own tracking table and
applies after core. Its files are named `YYYYMMDDHHMMSS` and its columns start with `x_`. It stays as it is
when the fork merges from the main project.

## Change a limited text column of activity

`activity` carries two triggers that hold its text limits, `text_bound_insert` and `text_bound_update`.
On this one table both name the limited columns. So Postgres refuses to drop one of those columns, or to
change its type, while the triggers stand. The reasons are in
[Why text has a shared limit](../explanation/text-length-limits.md).

To drop such a column or change its type:

1. In your migration, drop both triggers before you change the column:
   `DROP TRIGGER text_bound_insert ON activity; DROP TRIGGER text_bound_update ON activity;`
2. In its rollback, create both triggers again after the column is back. Copy the two
   `CREATE TRIGGER` statements for `activity` from `backend/migrations/testdata/head_catalog.txt`.
   Take them from the file as it was before your change.
3. Remove or change the column's line in `backend/internal/platform/database/textbounds/columns.txt`.
4. Record the schema, as in step 6 above.
5. From `backend/`, write the migration that puts the triggers back for the columns that are left:
   `go run ./tools/gen-textbounds -tables activity -version <unix second> -name <name>`.
   Give it a version after your first migration, then record the schema again.

A rename needs only steps 3 to 5, because Postgres follows the new name in the triggers by itself.
The written migration then corrects the list of columns that the refusal reports.

## Migrations that lock a busy table

Some migrations take a lock on a whole table, and every other user of that table waits on it. Such a
migration sets a short `lock_timeout`, so on a busy installation it fails, and does not wait without end.
Run it when the app is not busy, and run `migrate up` again if it timed out.

- `1790401426_bookings_reserve_their_exact_interval` builds the rule that stops two booking holds sharing time. It locks the whole activity table, and waits at most three seconds for that lock.

## A rollback that changes what an older binary shows

`1796645517_the_read_lists_drop_their_arrays` drops `proposal_ids` from `site_read` and `transcript_read`, after the data task `core/1795796173_read_proposals_keyed` copied each list to `site_read_proposal` and `transcript_read_proposal`. Its down file adds both columns back empty. Rolling back this one migration keeps every proposal that existed before it, because the keyed tables hold every list. Until you run `migrate up` again, every binary shows each website and transcript read with no proposals. A binary reads the columns while they exist.

A binary from before `1795796173_a_read_keys_the_approvals_it_staged` writes new proposals only to the columns. `migrate up` then drops the columns at once, because the data task is recorded as complete and never runs again, so those proposals are lost. A later binary also writes the keyed rows, so nothing it writes is lost. Start the newer binary before you run `migrate up` again. An older binary names the columns, so its reads and writes fail once the columns are dropped.

Rolling back `1795796173_a_read_keys_the_approvals_it_staged` too drops both keyed tables, and the columns are empty by then, so every proposal list is lost. Save a copy of the current database before you roll back either migration.

## Build an index while the app still writes

A plain `CREATE INDEX` blocks writes until it has read every row, so an index on a table an earlier migration made is built `CONCURRENTLY`.
`TestAnIndexOnAPreExistingTableIsBuiltConcurrently` fails one built plainly. Put `-- pgmigrate:no-transaction` on a line by itself in the up file of such a migration.
The [runner](../../backend/internal/platform/dbmigrate/notransaction.go) records the version after
all statements finish, so each statement must be safe to run again.

An index build can wait for older transactions and snapshots. Its `lock_timeout` bounds those
waits too; a timeout needs a retry after the older transaction ends.

A failed build can leave behind an index Postgres never uses. The
[indexes that let a delete find its child rows](../../backend/migrations/core/1794471014_parent_deletes_find_their_children.up.sql)
put `DROP INDEX CONCURRENTLY IF EXISTS` before each build, so a second try builds it again.
The down file drops its indexes with `DROP INDEX CONCURRENTLY` too.

A trigger made on many tables may use the same mode. In one transaction, every table it touches stays
closed to writers until the last trigger is made. With the marker, each statement commits on its own.
Such a file says `CREATE OR REPLACE TRIGGER` and `DROP TRIGGER IF EXISTS`, so a second run does no harm.

The file opens with `SET lock_timeout`, because `SET LOCAL` does nothing outside a transaction, and ends
with `RESET lock_timeout`. The text-limit guards
(`1794600201_each_table_checks_its_text_limits.up.sql`, written by `backend/tools/gen-textbounds`) are
the worked example. `TestEveryUnwrappedMigrationOnlySaysRerunnableStatements` refuses any other
statement in a file with the marker.

## Change a unique index that an `ON CONFLICT` names

An `ON CONFLICT (...)` names its index by columns. With no matching unique index, Postgres refuses
the statement with `42P10`. During an update the old and the new binary run side by side. A swap in one
step breaks the writes of the binary that expects the other index. Mail capture is one such writer.

Change such an index in two releases:

1. Release 1 adds the new index and keeps the old one
   ([build it while the app writes](#build-an-index-while-the-app-still-writes)). The code uses the new
   form in its `ON CONFLICT`. Old binaries still find the old index.
2. Release 2 drops the old index in a new migration and updates `migrations/testdata/head_catalog.txt`.

If the old index keys off a `COALESCE(col, 'literal')`, `TestNoUniqueKeyFakesANullWithASentinel`
reports it in release 1. Declare it as `<schema>.<table>.<index>` in `sentinelIndexesBeingRetired`
(`backend/gates/nullsentinelindex_test.go`), with a reason that names the release that drops it. The test
then requires another unique `NULLS NOT DISTINCT` index on the same table, with the same key columns and
the same `WHERE`. It fails once the declared index no longer exists, so remove the declaration in release 2.

## Why no one edits a shipped migration

On the `up` path an applied version never runs again. Only `migrate down` runs a version again, by
hand. So an edit to an applied migration changes what a new installation gets, while every database already
in use keeps working the old way. Nothing shows this. An installation can end up without a row fill, with no sign that it is missing.

Two edits to applied migrations exist, and each one was safe for a stated reason:

1. **The tenant scope work** edited applied migrations.
   It shipped with repair migrations that only add, so it reached every database in use.
2. **The first baseline merge** put one baseline file each in place of the history of core and custom.
   It has no repair half, because no installation then held data that could not be built again.
   It stops an old database instead.
   The baseline uses version `0001` again, and on such a database that row names a migration that no longer exists.
   So `dbmigrate.assertLedgerMatches` refuses and tells the operator to run `make dev-fresh`.

Neither case sets a rule for others. The second needed every database to be one that could be built again.
`scripts/migration-baseline.sh verify` also needed to prove that the baseline builds the same schema as the
history, byte for byte. Without both, never edit a shipped migration.

## A new installation starts from a baseline

`backend/migrations/baseline/core/` holds one file that builds what core's migrations through a release
build. Its `replaces.txt` names each version the file stands for, with the version's name and checksum. It
also names the release a database part-way through those versions must reach first. `migrate up` reads the core ledger before it applies anything:

- **The ledger is empty.** It runs the baseline. In the same transaction it records the baseline and
  every replaced version, each under its own file's name and checksum. Data tasks that require an old
  version, and repairs that read its `applied_at`, find the row they look for.
- **The ledger holds every replaced version.** It records the baseline and does not run it.
- **The ledger holds only some.** It stops before it changes anything and names the release to upgrade
  with first. Run that release's `migrate up`, then this one. The first release ships the first
  baseline, so its `replaces.txt` says `release none`. No release has part of that history. A
  database built from a commit between releases is built again (`make dev-fresh`).

In the first two cases, migrations after the baseline then apply one by one. The replaced files stay in
`backend/migrations/core/`, so an installation that applied them upgrades as it always did. `migrate down`
rolls them back one by one and never rolls back the baseline. After a full `down`, `up` replays the
history, because the baseline's row stays.

`migrations.Core()` is core with the baseline. `migrations.CoreHistory()` leaves it out, for a
test that migrates to a version part-way through the history.

Loading core fails when a file below the baseline is missing from `replaces.txt`, or when a listed file's
name or checksum no longer matches. So a replaced migration that someone edits stops every binary,
the same as an edit to an applied migration does.

### Prove the baseline

```sh
make db-up
scripts/migration-baseline.sh verify
```

`verify` builds one database by the full history and one by the baseline, both with the code `migrate up` runs.
It then compares their schemas, reference rows and ledgers, and prints `OK` only when they match byte
for byte. Run it on a change to the baseline, to `replaces.txt` or to the baseline code in
`backend/internal/platform/dbmigrate/baseline.go`.

### Write a new baseline

```sh
RELEASE=<tag or none> THROUGH=<last version in the tag> VERSION=<new version> NAME=<name> \
  scripts/migration-baseline.sh generate
scripts/migration-baseline.sh verify
```

`VERSION` sorts above `THROUGH` and below the first migration after it. Without arguments, `generate`
writes the current baseline again.

The script builds core's history through `THROUGH` and writes the baseline from that database's
`pg_dump` output (`backend/tools/gen-baseline`). The tool changes what `pg_dump` output cannot carry:

- It grants to `margince_app` only where that role exists.
- It copies the migration that makes the `ext_runtime` role.
- A reference row's generated key becomes `uuidv7()`, and its build time `now()`.
- A check that `pg_dump` prints in a form that builds a different tree goes back to the words its
  migration used.

### When the replaced files may go

Delete the replaced files only after every supported installation runs the release with the baseline,
or a later one. Then every ledger records the baseline. That is a change of its own. Keep
`replaces.txt`: a new installation still records the replaced versions from it. Then the
`renumbered.txt` lines and the `equivalentContent` entries for those versions can go too.

## A migration that moved to a new version

A sync can give a develop migration a new version above what main carries. A database that applied the
old version has already run that SQL. If the new version counted as not applied, `migrate up` would run
the SQL again and fail.

So every such move is declared in `backend/migrations/renumbered.txt`, one line per move:
`core old_version new_version name old_checksum`. The checksum is the `content_digest` a database
records for the old version. Declare a move only when the SQL did not change at all.
A database may hold an earlier text of the moved SQL that builds the same schema. Then add that text's
checksum under the old version to `equivalentContent` in `backend/internal/platform/dbmigrate/equivalence.go`,
keyed by the new version.

`migrate up` moves the ledger row of a declared old version to the new version. It does this first, under
the migration lock, in one transaction for each folder. It moves a row only if its checksum proves
the database ran the SQL that now ships, or the text such an entry names.

Otherwise it stops, names the move and applies nothing. That happens when the row has no checksum,
when the checksum differs, or when the ledger already holds the new version with other SQL. It prints how many rows it moved.

`scripts/check-migration-versions.sh` fails a move that `renumbered.txt` does not declare. It matches by
name, so a move fails even when the SQL stayed the same. It also fails a declared move whose SQL
changed, unless an `equivalentContent` entry accepts the old text at the new version. It asks
`backend/tools/check-equivalentmove`, which reads that list the way `migrate up` does.

An older binary started after this move runs the moved migrations again and stops with an error. To go
back to an older binary, restore the database from a copy taken before the upgrade. A change made after the upgrade is not in that copy and is lost, so save a copy of the current database first.

## Data tasks

Move work whose cost grows with records into a
[background data task](add-a-data-task.md). The worker runs small transactions and saves its place;
API startup only applies schema changes. Never ship a migration that requires a background task to
have completed. Reads must be correct before the task has finished.


## Email date index

The index uses `activity_participant`. Apply the schema before starting the new worker.
Run the background corrections described in [Background corrections](add-a-data-task.md#observe-a-correction).
The reader uses the exact history query until this task finishes.

Wait for the task to finish before starting a history import. The worker also repairs missing
date fields after the task ends. Database triggers keep each row's date and visibility equal to its activity.

The index reads `address_domain_folded`. It finds both a domain and names under it.
Erasure clears that field, so the row leaves the index.

## Move an extension's migration version

An extension can declare a version move in `migrations/renumbered.txt`, embedded with its SQL files.
Use the same five-column format as `backend/migrations/renumbered.txt`.
Its first column is the unit's `ext_<name>` value, from `dbmigrate.NamespaceFor`.
The loader checks the old content before moving the recorded version.
The migration-version gate checks extension folders too.
Without that file, the extension declares no moves.

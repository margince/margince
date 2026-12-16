// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command migrate is the schema-migration process role (ADR-0054,
// amended §2): applies the embedded core + custom namespaces (ADR-0017)
// and the composed extension set's namespaces (ADR-0120) with the
// owner-role DSN. Thin main, a testable run().
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	// The composed extension set: build/composition/ in a composed build,
	// the committed vanilla stub otherwise. This role must wire it —
	// extension tables exist only if this process creates them, and a
	// migrate resolving the vanilla stub would report "schema is at head"
	// over a database missing every extension's schema.
	"github.com/jackc/pgx/v5"
	"github.com/margince/margince/composition"
	"golang.org/x/term"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/buildinfo"
	"github.com/margince/margince/backend/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := start(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, config.RoleMigrate.Refusal(err))
		os.Exit(1)
	}
}

// start is --version when args ask for it, and a migrate command otherwise.
func start(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if buildinfo.AsksForVersion(args) {
		_, err := fmt.Fprintln(stdout, buildinfo.VersionLine("margince-migrate"))
		return err
	}
	return run(ctx, args, stdout, stderr)
}

func runMigration(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	direction := args[0]

	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	// The usage text goes where the caller says, so a test can assert what it
	// contains. flag writes to os.Stderr otherwise, out of reach of any assertion.
	fs.SetOutput(stderr)
	dsn, err := addDSNFlags(fs)
	if err != nil {
		return err
	}
	steps := fs.Int("steps", 1, "migrations to revert (down only)")
	email := fs.String("email", "", "user email (reset-password only)")
	name := fs.String("name", "", "database name (recreate-db, drop-db, db-exists only)")
	template := fs.String("template", "", "template database to copy (recreate-db only)")
	testCopies := fs.Bool("test-copies", false, "also drop the per-test copies testdb named after --name (drop-db only)")
	var drill drillFlags
	addDrillFlags(fs, &drill)
	// Bounds how long a single migration statement may HOLD its lock. Every
	// migration file already bounds ACQUISITION with `SET LOCAL lock_timeout`
	// (migrations/locktimeout_test.go requires it), and that is a different
	// question: lock_timeout decides how long to queue, this decides how long the
	// queue behind us may grow. Without it an ADD CONSTRAINT scanning a mature
	// table holds ACCESS EXCLUSIVE for as long as the scan takes, and every write
	// to that table waits — the stall this product cannot see coming.
	//
	// A flag rather than a constant because the right ceiling is a property of the
	// installation, not of the code: a database large enough that a legitimate
	// backfill needs longer should raise it for that run rather than have the
	// default picked for it. Finite by default is the protection; the number is a
	// starting point.
	//
	// It also bounds the WAIT for the cluster-wide migration lock, which dbmigrate
	// takes with pg_advisory_lock on this connection outside any transaction —
	// Postgres counts lock-wait against statement_timeout. So two deploys racing no
	// longer have the second one queue indefinitely behind the first: it fails and
	// is retried, which is the same trade this ceiling makes everywhere else. An
	// installation whose migrations legitimately run longer than one deploy window
	// should raise this rather than discover it as a failed deploy.
	statementTimeout := fs.Duration("statement-timeout", defaultStatementCeiling,
		"ceiling on a single migration statement, and on the wait for the migration lock; 0 removes it")
	if err := fs.Parse(args[1:]); err != nil {
		return config.FlagFault(fs, err)
	}
	resolved, err := dsn.resolve(config.Environ())
	if err != nil {
		return err
	}

	conn, err := pgx.Connect(ctx, resolved)
	if err != nil {
		return fmt.Errorf("migrate: connecting: %w", err)
	}
	//craft:ignore swallowed-errors close at process exit after the migration outcome is decided — a failed close cannot un-apply schema changes
	defer func() { _ = conn.Close(ctx) }()

	core, err := migrations.Core()
	if err != nil {
		return err
	}
	taskDone := datatask.Ledger(compose.DataTasks())
	core.DataTaskDone = taskDone
	custom, err := migrations.Custom()
	if err != nil {
		return err
	}
	custom.DataTaskDone = taskDone

	commands := map[string]func() error{
		"up": func() error {
			if err := boundStatementHold(ctx, conn, *statementTimeout); err != nil {
				return err
			}
			exts, err := dbmigrate.ExtensionNamespaces(composition.Extensions())
			if err != nil {
				return err
			}
			for i := range exts {
				exts[i].DataTaskDone = taskDone
			}
			return up(ctx, conn, resolved, core, custom, exts, *statementTimeout, stdout)
		},
		"down": func() error {
			if err := boundStatementHold(ctx, conn, *statementTimeout); err != nil {
				return err
			}
			return down(ctx, conn, core, custom, *steps, stdout)
		},
		"reset-password":   func() error { return resetPassword(ctx, conn, *email, os.Stdin, stdout) },
		"recreate-db":      func() error { return recreateDB(ctx, conn, *name, *template, stdout) },
		"drop-db":          func() error { return dropDB(ctx, conn, *name, *testCopies, stdout) },
		"db-exists":        func() error { return dbExists(ctx, conn, *name, stdout) },
		"workspace-exists": func() error { return workspaceExists(ctx, conn, stdout) },
		"setup-token":      func() error { return rotateSetupToken(ctx, resolved, stdout) },
		"drill-start":      func() error { return drillStart(ctx, resolved, drill, stdout) },
		"drill-finish":     func() error { return drillFinish(ctx, resolved, drill, stdout) },
	}
	command, ok := commands[direction]
	if !ok {
		return fmt.Errorf("migrate: unknown direction %q (want up, down, reset-password, setup-token, recreate-db, drop-db, db-exists, workspace-exists, drill-start or drill-finish)", direction)
	}
	return command()
}

// up applies the embedded SQL namespaces and the composed extension set's,
// then River's schema. River owns its schema through its own migrator,
// applied last (ADR-0017 order puts core, then custom, then the further
// namespaces); its migrator wants a pool, not the single conn the SQL
// runner uses, so one is opened on the same owner DSN.
//
// The extension namespaces go in the SAME dbmigrate.Up call as core and
// custom, not a second one: Up holds a cluster-wide advisory lock for the
// length of one call, and splitting the lanes would open a window between
// them in which a second migrator could interleave.
// down reverts the SQL namespaces, custom first, --steps at a time. It mirrors up
// above; the reasoning for what it deliberately leaves alone is in the body.
func down(ctx context.Context, conn *pgx.Conn, core, custom dbmigrate.Namespace, steps int, stdout io.Writer) error {
	// Down reverts the SQL namespaces only — custom first (it sits on top
	// of core), --steps at a time. River's schema is infrastructure with
	// its own migrator; rolling it back is a separate deliberate step, not
	// folded into this counter (a plain `down` must never surprise the
	// operator by dropping a River migration). An extension's namespace is
	// excluded for the same reason and one more: its down-migration DROPs
	// the unit's tables, so a `--steps 1` aimed at the fork's last change
	// must never reach a tenant's extension data.
	reverted, err := dbmigrate.Down(ctx, conn, custom, steps)
	if err != nil {
		return err
	}
	if reverted < steps {
		more, err := dbmigrate.Down(ctx, conn, core, steps-reverted)
		if err != nil {
			return err
		}
		reverted += more
	}
	if _, err := fmt.Fprintf(stdout, "reverted %d migration(s)\n", reverted); err != nil {
		return fmt.Errorf("migrate down: writing the confirmation: %w", err)
	}
	return nil
}

func up(ctx context.Context, conn *pgx.Conn, dsn string, core, custom dbmigrate.Namespace, exts []dbmigrate.Namespace, ceiling time.Duration, stdout io.Writer) error {
	if err := reportExtensionNamespaces(exts, stdout); err != nil {
		return err
	}
	report, err := dbmigrate.UpWithReport(ctx, conn, append([]dbmigrate.Namespace{core, custom}, exts...)...)
	if err != nil {
		return err
	}
	if err := reportDeferred(report.Deferred, stdout); err != nil {
		return err
	}
	if report.Reconciled > 0 {
		if _, err := fmt.Fprintf(stdout, "moved %d renumbered migration(s) to their current version in the ledger\n", report.Reconciled); err != nil {
			return fmt.Errorf("migrate up: writing the reconcile count: %w", err)
		}
	}
	// No request ceiling: River's migrator and the index drop are DDL, and this
	// role runs them. The migration ceiling still applies. River's migrator
	// takes the same locks as the files above, so an unbounded pool would leave
	// this half of the deploy without a bound.
	riverPool, err := database.NewPool(ctx, riverMigrationDSN(dsn, ceiling))
	if err != nil {
		return fmt.Errorf("migrate: opening river pool: %w", err)
	}
	defer riverPool.Close()
	riverApplied, err := jobs.Migrate(ctx, riverPool)
	if err != nil {
		return err
	}
	if _, err := riverPool.Exec(ctx, dropRiverWorkspaceArgIndex); err != nil {
		return fmt.Errorf("migrate: dropping the retired river workspace-arg index: %w", err)
	}
	if _, err := fmt.Fprintf(stdout, upSummaryFormat, report.Applied, riverApplied); err != nil {
		return fmt.Errorf("migrate up: writing the confirmation: %w", err)
	}
	return nil
}

// reportDeferred names each migration left waiting for its data task or its
// rows. The summary line still says the schema is at head: a binary has all it
// needs to serve. These lines say what a later run applies.
func reportDeferred(deferred []dbmigrate.Deferral, stdout io.Writer) error {
	for _, d := range deferred {
		line := fmt.Sprintf("deferred %s %s_%s: it waits for data task %s, which has not finished here. "+
			"The worker runs it (margince-migrate data-tasks status); the next migrate up after it finishes applies this migration\n",
			d.Namespace, d.Version, d.Name, d.Task)
		if d.Rows != "" {
			line = fmt.Sprintf("deferred %s %s_%s: data task %s finished, and rows it may not write still match %q. "+
				"The migration file says when they leave; the first migrate up after the last one does applies this migration\n",
				d.Namespace, d.Version, d.Name, d.Task, d.Rows)
		}
		if _, err := io.WriteString(stdout, line); err != nil {
			return fmt.Errorf("migrate up: writing a deferred migration: %w", err)
		}
	}
	return nil
}

// upSummaryFormat is the LAST line `migrate up` prints, and it is a wire
// contract rather than cosmetics: scripts/lib-testdb.sh's migrate_template
// string-matches its zero-applied form to decide whether the integration
// template was stale, and reports "was behind" when it does not match. Drift
// on either side makes that check cry wolf on every single run, which is
// worse than not having it — and build_template discards the output, so
// nobody would notice. TestUpSummaryMatchesTheShellMatcher reads both sides
// and fails on drift.
//
// The extension count is folded into the same total as core+custom
// deliberately: that is what makes a template missing an extension's
// migration read as "behind" instead of passing on the core lane alone.
const upSummaryFormat = "applied %d core+custom+extension + %d river migration(s); schema is at head\n"

// dropRiverWorkspaceArgIndex removes the index an earlier release built over
// the job args' workspace key. Nothing reads that key now.
//
// It lives here and not in a migration file. river_job does not exist while
// the core lane runs, and dbmigrate wraps every migration in a transaction.
const dropRiverWorkspaceArgIndex = `DROP INDEX IF EXISTS river_job_workspace_arg`

// reportExtensionNamespaces names the extension lanes BEFORE they are
// applied, and says so explicitly when there are none.
//
// Printing nothing for the empty set would be the failure this whole wiring
// exists to prevent: a migrate built against the vanilla stub, or run
// without the composed workspace, applies zero extension migrations and is
// otherwise indistinguishable from a correct run over a composition with no
// schema. One line either way makes the difference visible in a log.
func reportExtensionNamespaces(exts []dbmigrate.Namespace, stdout io.Writer) error {
	if len(exts) == 0 {
		_, err := fmt.Fprintln(stdout, "extension migration namespaces: none in the composed set")
		if err != nil {
			return fmt.Errorf("migrate up: writing the extension namespaces: %w", err)
		}
		return nil
	}
	named := make([]string, 0, len(exts))
	for _, ns := range exts {
		named = append(named, fmt.Sprintf("%s (%d declared)", ns.Name, len(ns.Migrations)))
	}
	if _, err := fmt.Fprintf(stdout, "extension migration namespaces: %s\n", strings.Join(named, ", ")); err != nil {
		return fmt.Errorf("migrate up: writing the extension namespaces: %w", err)
	}
	return nil
}

// The database-lifecycle verbs below serve the integration lane's
// clone-per-package shape (scripts/lib-testdb.sh): they run over the same
// owner DSN the migrations and tests use, so the lane needs no psql — and an
// overridden MARGINCE_TEST_DSN targets ONE cluster for clone, migrate, and
// test alike. The --dsn must name a maintenance database (`postgres`):
// CREATE/DROP DATABASE cannot run inside the database being dropped.

// fitsIdentifier rejects a value longer than the server's identifier limit
// (63 bytes on stock builds). Postgres silently TRUNCATES longer identifiers
// — quoted or not, with only a NOTICE a script never sees — so an unchecked
// long name would make recreate-db/drop-db act on a database the caller
// never named, while db-exists (an exact datname compare, and datname can
// never hold a longer name) answers for one that cannot exist. Rejecting up
// front, before any destructive statement, keeps the three verbs consistent.
func fitsIdentifier(ctx context.Context, conn *pgx.Conn, what, value string) error {
	var limit int
	if err := conn.QueryRow(ctx, "SELECT current_setting('max_identifier_length')::int").Scan(&limit); err != nil {
		return fmt.Errorf("%s: reading the server's identifier limit: %w", what, err)
	}
	if len(value) > limit {
		return fmt.Errorf("%s: %q is %d bytes, over the server's %d-byte identifier limit — Postgres would silently truncate it and act on a different database; pick a shorter name", what, value, len(value), limit)
	}
	return nil
}

// recreateDB drops the named database if present and creates it fresh —
// from --template when given (CREATE DATABASE ... TEMPLATE, a fast file
// copy that needs no session connected to the template). The drop is WITH
// (FORCE): a stale clone left by a crashed run may still hold sessions, and
// starting over is exactly the caller's intent.
func recreateDB(ctx context.Context, conn *pgx.Conn, name, template string, stdout io.Writer) error {
	if name == "" {
		return errors.New("migrate recreate-db: --name is required")
	}
	if err := fitsIdentifier(ctx, conn, "migrate recreate-db: --name", name); err != nil {
		return err
	}
	if template != "" {
		if err := fitsIdentifier(ctx, conn, "migrate recreate-db: --template", template); err != nil {
			return err
		}
		// The drop runs before the create: recreating a database from itself
		// would destroy the template first and then copy from nothing. The
		// compare uses the sanitized forms — the same normalization the DDL
		// below splices — so two spellings of one datname cannot slip past.
		if (pgx.Identifier{template}).Sanitize() == (pgx.Identifier{name}).Sanitize() {
			return fmt.Errorf("migrate recreate-db: --template %q is the database being recreated — the drop would destroy the template before the create can copy it; pass a distinct template", template)
		}
	}
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
		return fmt.Errorf("migrate recreate-db: dropping %q: %w", name, err)
	}
	if template != "" {
		if err := dbmigrate.CopyDatabase(ctx, conn, name, template); err != nil {
			return fmt.Errorf("migrate recreate-db: %w", err)
		}
	} else if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		return fmt.Errorf("migrate recreate-db: creating %q: %w", name, err)
	}
	if _, err := fmt.Fprintf(stdout, "recreated %s\n", name); err != nil {
		return fmt.Errorf("migrate recreate-db: writing the confirmation: %w", err)
	}
	return nil
}

// dropDB drops the named database if present — WITH (FORCE), terminating
// lingering sessions: the verb tears down throwaway clones right after a
// test process exits, when its backends may not have noticed yet, and a
// teardown that can lose that race would fail flakily. Dropping an absent
// database succeeds (IF EXISTS), so teardown paths need no pre-check. With
// testCopies it also drops the copies a killed test process left (testCopiesOf).
// Only a caller that made name for tests asks, because a name pattern cannot
// prove which databases testdb made.
func dropDB(ctx context.Context, conn *pgx.Conn, name string, testCopies bool, stdout io.Writer) error {
	if name == "" {
		return errors.New("migrate drop-db: --name is required")
	}
	if err := fitsIdentifier(ctx, conn, "migrate drop-db: --name", name); err != nil {
		return err
	}
	var leaked []string
	if testCopies {
		var err error
		if leaked, err = testCopiesOf(ctx, conn, name); err != nil {
			return err
		}
	}
	for _, copied := range append(leaked, name) {
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{copied}.Sanitize()+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("migrate drop-db: dropping %q: %w", copied, err)
		}
	}
	for _, copied := range leaked {
		if _, err := fmt.Fprintf(stdout, "dropped leaked test copy %s\n", copied); err != nil {
			return fmt.Errorf("migrate drop-db: writing the confirmation: %w", err)
		}
	}
	if _, err := fmt.Fprintf(stdout, "dropped %s\n", name); err != nil {
		return fmt.Errorf("migrate drop-db: writing the confirmation: %w", err)
	}
	return nil
}

// resetPassword is the operator-only recovery path (A107/ADR-0061 §9.1):
// reset a named user's password directly against the database — the
// fallback when outbound email is not configured, and the way back in
// when the administrator is locked out. The new password arrives on
// stdin, never argv (the process table is world-readable). This binary
// is the operator surface: the schema role that runs migrations is the
// authority the recovery path requires, and no HTTP route exists for it.
func resetPassword(ctx context.Context, conn *pgx.Conn, email string, stdin io.Reader, stdout io.Writer) error {
	if email == "" {
		return errors.New("migrate reset-password: --email is required")
	}
	if _, err := fmt.Fprint(stdout, "new password (min 12 chars): "); err != nil {
		return fmt.Errorf("migrate reset-password: writing the prompt: %w", err)
	}
	newPassword, err := readPassword(stdin, stdout)
	if err != nil {
		return err
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	//craft:ignore swallowed-errors error-path safety net only — the Commit below is checked, after which this rollback is a designed no-op
	defer func() { _ = tx.Rollback(ctx) }()

	// No company is the same refusal every process role gives.
	if err := singletonWorkspace(ctx, tx); err != nil {
		return err
	}
	if err := identity.OperatorResetPassword(ctx, tx, email, newPassword); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "password reset for %s; all their sessions are revoked\n", email); err != nil {
		return fmt.Errorf("migrate reset-password: writing the confirmation: %w", err)
	}
	return nil
}

// singletonWorkspace refuses unless the installation has a company, the same
// answer every process role applies.
// The lookup is database.InstallationWorkspaceTx; only the CLI wording is here.
func singletonWorkspace(ctx context.Context, tx pgx.Tx) error {
	_, err := database.InstallationWorkspaceTx(ctx, tx)
	if errors.Is(err, database.ErrNotBootstrapped) {
		return errors.New("migrate reset-password: no active company — bootstrap the installation first")
	}
	return err
}

// readPassword takes the new password from stdin — hidden (no echo, no
// terminal recording) when stdin is a real terminal, plain reads for
// pipes and tests.
func readPassword(stdin io.Reader, stdout io.Writer) (string, error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		raw, err := term.ReadPassword(int(f.Fd()))
		if err != nil {
			return "", fmt.Errorf("migrate reset-password: reading the new password: %w", err)
		}
		if _, err := fmt.Fprintln(stdout); err != nil {
			return "", fmt.Errorf("migrate reset-password: writing the prompt newline: %w", err)
		}
		return string(raw), nil
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("migrate reset-password: reading the new password: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func writeExtensionManifest(args []string, stdout io.Writer) error {
	if len(args) != 0 {
		return errors.New("extension-manifest takes no arguments")
	}
	namespaces, err := dbmigrate.ExtensionNamespaces(composition.Extensions())
	if err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(namespaces)
}

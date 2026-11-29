// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package forecasting

// The snapshot's constraints live in SQL, so a unit test over this package's Go
// cannot see them at all.
//
// Three of them are the kind that only fail on a row a real population
// produces: an amount and its currency travel together, a converted amount
// names the rate it was converted at, and a weighted amount exists exactly when
// there is a base amount to weight. The writer builds every one of those pairs
// itself, so a change to it can start producing rows the table refuses — and
// the nightly run is where that would first be noticed.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

type snapshotEnv struct {
	owner *pgx.Conn
	pool  *pgxpool.Pool
	store *Store
	// Both spellings of one workspace: the plain id the principal carries, and
	// the typed one the pool binder takes.
	ws      ids.UUID
	wsTyped ids.WorkspaceID
	rep     ids.UUID
}

// setupSnapshot hands out the package's SHARED pool.
//
// A test that takes it may run parallel: testdb.AssertPoolsQuiesced counts its
// holders and asks the pool only once the last of them has finished, so a
// sibling still mid-query is no longer read as this test's leak.
func setupSnapshot(t *testing.T) *snapshotEnv {
	t.Helper()
	ownerDSN := os.Getenv("MARGINCE_TEST_DSN")
	appDSN := os.Getenv("MARGINCE_TEST_APP_DSN")
	if ownerDSN == "" || appDSN == "" {
		t.Fatal("MARGINCE_TEST_DSN / MARGINCE_TEST_APP_DSN not set — run `make db-up` " +
			"(integration tests fail loudly, they never skip)")
	}
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}
	typed := ids.New[ids.WorkspaceKind]()
	e := &snapshotEnv{owner: owner, ws: typed.UUID, wsTyped: typed, rep: ids.NewV7()}
	if _, err := owner.Exec(ctx, `INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, e.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx,
		`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Manager')`,
		e.rep, "mgr-"+e.rep.String()+"@snapshot.test"); err != nil {
		t.Fatal(err)
	}
	pool, err := testdb.Pool(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	testdb.AssertPoolsQuiesced(t)
	e.pool = pool
	// The module's own tests exercise the classifier and the window rule; the
	// caller-visibility lens is held where it is implemented, in compose.
	e.store = NewStore(database.BindTo(pool, e.wsTyped)).WithSnapshotLens(
		func(_ context.Context, _ pgx.Tx, _ Scope, _ *ids.UUID, rows []Contribution) ([]Contribution, error) {
			return rows, nil
		})
	return e
}

func (e *snapshotEnv) as() context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"manager"},
			Objects: map[string]principal.ObjectGrant{
				"forecast": {Read: true, Create: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}

// assertForecastWriteReadsBack reads the row a forecast write made, the audit
// row filed against it and the event naming that audit row. All three must share one transaction.
func (e *snapshotEnv) assertForecastWriteReadsBack(t *testing.T, table string, row ids.UUID, eventType string, subject ids.UUID) {
	t.Helper()
	var rowXact, auditXact, eventXact, action, eventSubject string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT (SELECT xmin::text FROM `+pgx.Identifier{table}.Sanitize()+` WHERE id = $1),
		       a.xmin::text, a.action, o.xmin::text, o.envelope #>> '{entity,id}'
		  FROM audit_log a
		  JOIN event_outbox o ON o.envelope #>> '{trace,audit_log_id}' = a.id::text
		 WHERE a.entity_type = $2 AND a.entity_id = $1 AND o.envelope->>'type' = $3`,
		row, table, eventType).Scan(&rowXact, &auditXact, &action, &eventXact, &eventSubject); err != nil {
		t.Fatalf("reading back the %s row %s with its audit row and its %s event: %v", table, row, eventType, err)
	}
	if action != "create" || eventSubject != subject.String() {
		t.Errorf("the %s write is audited as %q with an event on %s, want create with an event on %s",
			table, action, eventSubject, subject)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("%s: the row, audit and event were written by transactions %s, %s and %s; they must be one",
			eventType, rowXact, auditXact, eventXact)
	}
}

// A population carrying every shape the writer has to build a row for: priced
// and converted, unpriced, and priced but unconvertible. Each pairs its columns
// differently, and each is a row the table can refuse.
func mixedPopulation(t *testing.T) Readings {
	t.Helper()
	priced := open(ids.NewV7().String(), 100_000)

	unpriced := open(ids.NewV7().String(), 0)
	unpriced.AmountMinor, unpriced.BaseMinor, unpriced.Currency = nil, nil, ""
	unpriced.WeightedMinor = 0
	unpriced.ExclusionReason = ExcludedUnpriced

	amount := int64(50_000)
	unconvertible := open(ids.NewV7().String(), 0)
	unconvertible.AmountMinor, unconvertible.Currency = &amount, "VND"
	unconvertible.BaseMinor = nil
	unconvertible.WeightedMinor = 0
	unconvertible.ExclusionReason = ExcludedFxMissing

	rows := []Contribution{priced, unpriced, unconvertible}
	return Readings{
		OpenMinor: 100_000, EvidenceMinor: 100_000, LikelyThreshold: 90,
		WeightedMinor: 50_000,
		EligibleCount: len(rows), PricedCount: 2,
		ConfirmedDateCount: len(rows), FxMissingCount: 1,
		Contributions: rows,
	}
}

func TestASnapshotWritesEveryContributionShapeTheTableAccepts(t *testing.T) {
	t.Parallel()
	e := setupSnapshot(t)
	ctx := e.as()

	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// A different quarter from the arbiter test below, and deliberately so.
	// An installation holds exactly ONE workspace (database.go says the
	// workspace scopes nothing in SQL), so the daily arbiter is global to the
	// database — two tests sharing a period and a local day collide on it, and
	// that collision is the constraint working rather than a defect.
	period, err := ResolvePeriod(PeriodQuarter, time.Date(2026, time.February, 14, 12, 0, 0, 0, zone), 1, zone)
	if err != nil {
		t.Fatal(err)
	}

	var id ids.UUID
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		id, err = e.store.TakeSnapshot(ctx, tx, NewSnapshot{
			Period: period, Scope: Scope{Kind: ScopeWorkspace},
			Trigger: TriggerDaily, BaseCurrency: "EUR",
			Readings: mixedPopulation(t),
			TakenAt:  time.Date(2026, time.February, 14, 12, 0, 0, 0, zone),
		})
		return err
	}); err != nil {
		t.Fatalf("taking the snapshot: %v — a shape the writer builds is one the table refuses", err)
	}
	e.assertForecastWriteReadsBack(t, "forecast_snapshot", id, "forecast.snapshot_created", id)

	// Read it back through the real reader, so what is asserted is what a
	// movement diff would actually see.
	var back snapshotSide
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		back, err = e.store.SnapshotSide(ctx, tx, id)
		return err
	}); err != nil {
		t.Fatalf("reading the snapshot back: %v", err)
	}
	if len(back.Contributions) != 3 {
		t.Fatalf("wrote 3 contributions and read %d back", len(back.Contributions))
	}

	// The identity, end to end: the stored rows sum to the stored headline.
	// This is the claim the whole module rests on, and it is the one that a
	// column mapped to the wrong position would break silently.
	var open int64
	for _, c := range back.Contributions {
		if c.InOpen && c.BaseMinor != nil {
			open += *c.BaseMinor
		}
	}
	if open != 100_000 {
		t.Errorf("the contributions read back sum to %d in open pipeline, want 100000 — "+
			"a headline that does not equal its own rows cannot be drilled into", open)
	}
}

// A call is filed against the call row and announced on its author.
func TestACallCommitsItsRowItsAuditAndItsEventTogether(t *testing.T) {
	t.Parallel()
	e := setupSnapshot(t)
	period := quarterOf(t, time.Date(2025, time.May, 4, 12, 0, 0, 0, time.UTC))
	call := callAt(t, e, e.as(), period, Scope{Kind: ScopeWorkspace}, 1_200_000)
	e.assertForecastWriteReadsBack(t, "forecast_call", call.ID, "forecast.created", e.rep)
}

// The daily arbiter, against the real index. Two daily snapshots for one
// period, scope and local day must not both stand: the dispatcher ticks
// repeatedly so a worker that was down still backfills, and without the
// constraint that produces two snapshots and no error.
func TestASecondDailySnapshotForTheSameDayIsRefused(t *testing.T) {
	t.Parallel()
	e := setupSnapshot(t)
	ctx := e.as()

	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	period, err := ResolvePeriod(PeriodQuarter, time.Date(2026, time.May, 14, 12, 0, 0, 0, zone), 1, zone)
	if err != nil {
		t.Fatal(err)
	}
	takenAt := time.Date(2026, time.May, 14, 9, 0, 0, 0, zone)

	take := func(trigger string, at time.Time) error {
		return e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
			_, err := e.store.TakeSnapshot(ctx, tx, NewSnapshot{
				Period: period, Scope: Scope{Kind: ScopeWorkspace},
				Trigger: trigger, BaseCurrency: "EUR",
				Readings: Readings{Contributions: []Contribution{}},
				TakenAt:  at,
			})
			return err
		})
	}

	if err := take(TriggerDaily, takenAt); err != nil {
		t.Fatalf("the first daily snapshot was refused: %v", err)
	}
	// Later the same local day. The workspace scope's id is NULL, which a
	// partial unique index cannot arbitrate — the reason there are two indexes
	// rather than one, and the case that would otherwise be silently unguarded.
	if err := take(TriggerDaily, takenAt.Add(6*time.Hour)); err == nil {
		t.Error("a second DAILY snapshot for the same local day was accepted — the " +
			"dispatcher ticks repeatedly, so this produces two snapshots and no error")
	}
	// A call-triggered snapshot on the same day is deliberately additional: a
	// manager taking three calls in a day should get three frozen states.
	if err := take(TriggerCall, takenAt.Add(7*time.Hour)); err != nil {
		t.Errorf("a call snapshot on the same day was refused (%v) — only `daily` is "+
			"arbitrated, and a call is a real reason to freeze another state", err)
	}
}

// A movement compares two readings of the SAME window.
//
// The ids come from the caller, and nothing else in the request checks that
// they describe one period. A week differenced against the quarter containing
// it reports the change of WINDOW as deals that moved: every line of the
// waterfall is then a number describing no decision anybody made, and the
// figures are large enough to look real.
func TestAMovementAcrossTwoDifferentWindowsIsRefused(t *testing.T) {
	t.Parallel()
	e := setupSnapshot(t)
	ctx := e.as()

	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.September, 14, 12, 0, 0, 0, zone)
	quarter, err := ResolvePeriod(PeriodQuarter, at, 1, zone)
	if err != nil {
		t.Fatal(err)
	}
	// The Monday of that same week, so the two windows overlap and only their
	// bounds tell them apart — the case a length check alone would miss.
	week, err := ResolveWeek(time.Date(2026, time.September, 14, 0, 0, 0, 0, zone), zone)
	if err != nil {
		t.Fatal(err)
	}

	take := func(period Period, when time.Time) ids.UUID {
		t.Helper()
		var id ids.UUID
		if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			id, err = e.store.TakeSnapshot(ctx, tx, NewSnapshot{
				Period: period, Scope: Scope{Kind: ScopeWorkspace},
				Trigger: TriggerDaily, BaseCurrency: "EUR",
				Readings: mixedPopulation(t), TakenAt: when,
			})
			return err
		}); err != nil {
			t.Fatalf("taking the snapshot: %v", err)
		}
		return id
	}
	quarterly := take(quarter, at)
	weekly := take(week, at)

	if _, err := e.store.Movement(ctx, ReadingWeighted, quarterly, weekly); err == nil {
		t.Fatal("a quarter was differenced against a week and answered as though the " +
			"result described deals moving")
	}

	// And the ADMISSION case, or the refusal above could be a comparison that
	// refuses everything. A different local DAY, because the daily arbiter
	// allows one snapshot per period per day — which is the constraint working
	// rather than a defect, and the same reason the fixture above picks its own
	// quarter.
	later := take(quarter, at.AddDate(0, 0, 1))
	if _, err := e.store.Movement(ctx, ReadingWeighted, quarterly, later); err != nil {
		t.Fatalf("two readings of the same quarter were refused: %v", err)
	}
}

// A movement compares two readings of the SAME population.
//
// A workspace freeze differenced against an owner's freeze of the same quarter
// reports the change of population as deals that moved, so the pair is refused
// as a pair rather than classified.
func TestAMovementAcrossTwoPopulationsIsRefused(t *testing.T) {
	t.Parallel()
	e := setupSnapshot(t)
	ctx := e.as()

	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, time.March, 8, 12, 0, 0, 0, zone)
	quarter, err := ResolvePeriod(PeriodQuarter, at, 1, zone)
	if err != nil {
		t.Fatal(err)
	}
	take := func(scope Scope, when time.Time) ids.UUID {
		t.Helper()
		var id ids.UUID
		if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			id, err = e.store.TakeSnapshot(ctx, tx, NewSnapshot{
				Period: quarter, Scope: scope, Trigger: TriggerDaily, BaseCurrency: "EUR",
				Readings: mixedPopulation(t), TakenAt: when,
			})
			return err
		}); err != nil {
			t.Fatalf("taking the snapshot: %v", err)
		}
		return id
	}
	workspace := take(Scope{Kind: ScopeWorkspace}, at)
	owner := take(Scope{Kind: ScopeOwner, ID: &e.rep}, at)

	_, err = e.store.Movement(ctx, ReadingWeighted, workspace, owner)
	var refused *values.ParseError
	if !errors.As(err, &refused) || refused.Code != "populations_differ" {
		t.Fatalf("a workspace freeze was differenced against an owner's and answered %v, want populations_differ", err)
	}

	// The same population in two base currencies is a pair too: subtracting EUR
	// from USD reports the switch as deals that moved.
	var usd ids.UUID
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		usd, err = e.store.TakeSnapshot(ctx, tx, NewSnapshot{
			Period: quarter, Scope: Scope{Kind: ScopeWorkspace}, Trigger: TriggerCall, BaseCurrency: "USD",
			Readings: mixedPopulation(t), TakenAt: at.Add(time.Hour),
		})
		return err
	}); err != nil {
		t.Fatalf("taking the USD snapshot: %v", err)
	}
	_, err = e.store.Movement(ctx, ReadingWeighted, workspace, usd)
	if !errors.As(err, &refused) || refused.Code != "currencies_differ" {
		t.Fatalf("a EUR freeze was differenced against a USD one and answered %v, want currencies_differ", err)
	}
}

// A frozen contribution remembers the stage the deal stood in.
//
// The conversion rate behind pipeline sufficiency asks what happened to deals
// that REACHED a stage, and the only durable record of where a deal stood on a
// given day is the snapshot that froze it. Read from the deal's current stage
// instead, that history credits today's stage with the outcome of a deal that
// passed through three others.
func TestAContributionRemembersTheStageTheDealWasIn(t *testing.T) {
	t.Parallel()
	e := setupSnapshot(t)
	ctx := e.as()

	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 9, 12, 0, 0, 0, zone)
	period, err := ResolvePeriod(PeriodQuarter, at, 1, zone)
	if err != nil {
		t.Fatal(err)
	}
	stage := ids.NewV7()
	row := open(ids.NewV7().String(), 100_00)
	row.StageID = stage.String()
	readings := Readings{Contributions: []Contribution{row}, EligibleCount: 1, PricedCount: 1}

	var id ids.UUID
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		id, err = e.store.TakeSnapshot(ctx, tx, NewSnapshot{
			Period: period, Scope: Scope{Kind: ScopeWorkspace},
			Trigger: TriggerDaily, BaseCurrency: "EUR",
			Readings: readings, TakenAt: at,
		})
		return err
	}); err != nil {
		t.Fatalf("taking the snapshot: %v", err)
	}

	var stored *ids.UUID
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT stage_id FROM forecast_contribution WHERE snapshot_id = $1`, id).Scan(&stored)
	}); err != nil {
		t.Fatalf("reading the contribution back: %v", err)
	}
	if stored == nil || *stored != stage {
		t.Fatalf("the contribution stored stage %v, want %v — without it the conversion "+
			"history has no record of where the deal actually stood", stored, stage)
	}
}

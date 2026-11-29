// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package assurance

// The scan's promises are about the DATABASE: an exception has one identity
// across nights, a resolved finding is not reopened by re-detection, and a run
// that could not read an upstream still exists to say so.
//
// None of those is visible to a unit test over this package's Go. The upsert's
// DO UPDATE clause is SQL, the uniqueness is an index, and "the run still
// exists" is a row.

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
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type scanEnv struct {
	owner   *pgx.Conn
	pool    *pgxpool.Pool
	store   *Store
	ws      ids.UUID
	wsTyped ids.WorkspaceID
	rep     ids.UUID
	// The pipeline and stage a seeded deal needs, minted once per env: the
	// deal's own columns are NOT NULL and the sweep under test reads the deal
	// row, so a subject id with no row behind it would prove nothing.
	pipeline ids.UUID
	stage    ids.UUID
}

func setupScan(t *testing.T) *scanEnv {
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
	e := &scanEnv{owner: owner, ws: typed.UUID, wsTyped: typed, rep: ids.NewV7()}
	if _, err := owner.Exec(ctx, `INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, e.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx,
		`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Rep')`,
		e.rep, "rep-"+e.rep.String()+"@assurance.test"); err != nil {
		t.Fatal(err)
	}
	pool, err := testdb.Pool(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	testdb.AssertPoolsQuiesced(t)
	e.pool = pool
	e.store = NewStore(database.BindTo(pool, e.wsTyped))
	return e
}

func (e *scanEnv) as() context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"manager"},
			Objects: map[string]principal.ObjectGrant{
				// Update is real: the scan WRITES as well as mints — closing a
				// cleared finding is an update, the same grant a human answer
				// spends. In production the job's system principal bypasses this.
				"forecast": {Read: true, Create: true, Update: true},
				// Answering a finding also takes the deal's update grant.
				"deal": {Read: true, Update: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}

// assertAssuranceWriteReadsBack reads the newest eventType on subject and the
// audit row its trace names. The auditEntity row it names must share their transaction.
func (e *scanEnv) assertAssuranceWriteReadsBack(t *testing.T, eventType string, subject ids.UUID, auditEntity string) {
	t.Helper()
	ctx := context.Background()
	var eventXact, auditXact, action, entityType string
	var entityID ids.UUID
	if err := e.owner.QueryRow(ctx, `
		SELECT o.xmin::text, a.xmin::text, a.action, a.entity_type, a.entity_id
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		 WHERE o.envelope->>'type' = $1 AND o.envelope #>> '{entity,id}' = $2::text
		 ORDER BY o.seq DESC LIMIT 1`, eventType, subject).Scan(
		&eventXact, &auditXact, &action, &entityType, &entityID); err != nil {
		t.Fatalf("reading back the %s event on %s with its audit row: %v", eventType, subject, err)
	}
	if action != "create" || entityType != auditEntity {
		t.Fatalf("the %s event names an audit row of %s on %s, want create on %s",
			eventType, action, entityType, auditEntity)
	}
	var rowXact string
	if err := e.owner.QueryRow(ctx, `SELECT xmin::text FROM `+pgx.Identifier{auditEntity}.Sanitize()+
		` WHERE id = $1`, entityID).Scan(&rowXact); err != nil {
		t.Fatalf("reading the %s row the %s audit names: %v", auditEntity, eventType, err)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("%s: the row, audit and event were written by transactions %s, %s and %s; they must be one",
			eventType, rowXact, auditXact, eventXact)
	}
}

// A finding on two nights is ONE exception seen twice.
//
// Minted twice it would be two rows, and a manager would resolve the same thing
// every morning — which is what the logical key exists to prevent and what the
// unique index enforces.
func TestTheSameFindingOnTwoNightsIsOneException(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	dealID := ids.NewV7()
	finding := Finding{
		Type: TypeClosePast, SubjectID: dealID.String(), Severity: SeverityHigh,
		Claim:    map[string]any{"expected_close": "2026-04-30"},
		Observed: map[string]any{"as_of": "2026-05-14"},
	}

	for night := range 2 {
		// The second night observes a later date, which is what a real second
		// run would see — and exactly the thing the identity must not key on.
		if night == 1 {
			finding.Observed = map[string]any{"as_of": "2026-05-15"}
		}
		if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
			return e.store.UpsertException(ctx, tx, finding, e.rep.String())
		}); err != nil {
			t.Fatalf("night %d: recording the finding: %v", night, err)
		}
	}

	var rows int
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM assurance_exception WHERE subject_id = $1`,
			dealID).Scan(&rows)
	}); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Errorf("two nights produced %d exception rows, want 1 — a manager would "+
			"resolve the same finding every morning", rows)
	}
}

// A resolved exception is not reopened by re-detection.
//
// Somebody who answers "the value is correct" has said the condition will keep
// being true. Reopening it tonight asks them the same question every morning
// until they stop reading, which is how a review queue dies.
func TestAResolvedExceptionSurvivesTheNextScan(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	dealID := ids.NewV7()
	finding := Finding{
		Type: TypeBuyerSilent, SubjectID: dealID.String(), Severity: SeverityMedium,
		Claim:    map[string]any{"silent_days_threshold": 90},
		Observed: map[string]any{"silent_days": 91},
	}
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return e.store.UpsertException(ctx, tx, finding, e.rep.String())
	}); err != nil {
		t.Fatal(err)
	}

	// Somebody answers it.
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE assurance_exception SET status = 'resolved' WHERE logical_key = $1`,
		LogicalKey(finding)); err != nil {
		t.Fatal(err)
	}

	// Tonight's scan finds the same condition, and a worse one.
	finding.Observed = map[string]any{"silent_days": 92}
	finding.Severity = SeverityHigh
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return e.store.UpsertException(ctx, tx, finding, e.rep.String())
	}); err != nil {
		t.Fatal(err)
	}

	var status, severity string
	var observed []byte
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status, severity, observed FROM assurance_exception WHERE logical_key = $1`,
			LogicalKey(finding)).Scan(&status, &severity, &observed)
	}); err != nil {
		t.Fatal(err)
	}
	if status != "resolved" {
		t.Errorf("a resolved exception came back as %q after the next scan — the contact "+
			"who answered it would be asked again every morning", status)
	}
	// The value it was resolved AGAINST is kept, which is what lets a later
	// scan tell "still true" from "changed since you answered".
	if string(observed) == `{"silent_days": 92}` {
		t.Error("the resolved row's observed value was overwritten — nothing can then " +
			"tell whether the condition changed since it was answered")
	}
	if severity != SeverityMedium {
		t.Errorf("severity moved to %q on a resolved row", severity)
	}
}

// A run that could not read its inputs still exists, and says so.
//
// Refusing to start would produce no record in exactly the case this pass exists
// to report, and the brief waiting on it would run without ever learning why.
func TestARunWithUnreadableInputsStillExists(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) {
			return nil, context.DeadlineExceeded
		},
		func(context.Context, pgx.Tx, time.Time) []SourceCoverage {
			return []SourceCoverage{
				{Source: "mail", State: CoverageUnavailable},
				{Source: "offers", State: CoverageUnavailable},
			}
		},
		DefaultConfig())

	got, err := scanner.Scan(ctx, time.Now().UTC())
	if err != nil {
		t.Fatalf("the scan refused to run: %v — a missing run is the one answer that "+
			"tells nobody anything", err)
	}
	if got.Status != StatusIncomplete {
		t.Errorf("status was %q, want %q", got.Status, StatusIncomplete)
	}
	if got.Readiness != ReadinessChecksIncomplete {
		t.Errorf("readiness was %q, want %q — a run that could not look must not grade "+
			"the pipeline", got.Readiness, ReadinessChecksIncomplete)
	}

	var status string
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status FROM assurance_run WHERE id = $1`, got.RunID).Scan(&status)
	}); err != nil {
		t.Fatalf("the run row is not there: %v", err)
	}
	if status != StatusIncomplete {
		t.Errorf("the stored run says %q", status)
	}
	e.assertAssuranceWriteReadsBack(t, "forecast.assurance_created", got.RunID, "assurance_run")
}

// checkedCoverage is a night on which every source was read.
func checkedCoverage(context.Context, pgx.Tx, time.Time) []SourceCoverage {
	now := time.Now().UTC()
	return []SourceCoverage{
		{Source: "mail", State: CoverageChecked, CheckedThrough: &now},
		{Source: "offers", State: CoverageChecked, CheckedThrough: &now},
	}
}

// Fixing the record closes the finding, as condition_cleared and not as
// resolved: nobody answered it, the record changed, and the two must stay
// tellable apart later.
func TestAFixedRecordClearsItsFindingOnTheNextScan(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	past := time.Now().UTC().AddDate(0, 0, -10)
	sick := Subject{
		DealID: e.seedDeal(t), Owner: e.rep.String(),
		ExpectedClose: &past, WinProbability: 90, Likely: true, HasNextStep: true, HasEconomicBuyer: true,
	}
	subjects := []Subject{sick}
	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) { return subjects, nil },
		checkedCoverage, DefaultConfig())

	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	// The rep moves the close date forward; tonight the condition is gone.
	future := time.Now().UTC().AddDate(0, 0, 20)
	subjects[0].ExpectedClose = &future
	got, err := scanner.Scan(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if got.Cleared != 1 {
		t.Errorf("the pass cleared %d findings, want 1", got.Cleared)
	}

	var status string
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status FROM assurance_exception WHERE subject_id = $1 AND type = $2`,
			sick.DealID, TypeClosePast).Scan(&status)
	}); err != nil {
		t.Fatal(err)
	}
	if status != ExceptionConditionCleared {
		t.Errorf("the fixed record's finding is %q, want %q — left open it nags about "+
			"a condition that is gone; folded into resolved it forges an answer nobody gave",
			status, ExceptionConditionCleared)
	}
}

// A finding somebody DEFERRED is not swept away when its condition clears.
//
// "Remind me later" is an answer about WHEN, not about whether, so the finding
// stays open and comes back at remind_at. CloseCleared carves those rows out —
// and its clause compared outcome against 'deferred', the vocabulary this table
// shipped with, renamed to remind_later by migration 1788416000 before any row
// existed. So the carve-out had never matched: a deferred finding cleared like
// any other the first night its condition went away, and the reminder never
// came. Nothing covered CloseCleared at all, which is how a dead literal
// survived a rename.
func TestADeferredFindingSurvivesItsConditionClearing(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	past := time.Now().UTC().AddDate(0, 0, -10)
	sick := Subject{
		DealID: e.seedDeal(t), Owner: e.rep.String(),
		ExpectedClose: &past, WinProbability: 90, Likely: true, HasNextStep: true, HasEconomicBuyer: true,
	}
	subjects := []Subject{sick}
	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) { return subjects, nil },
		checkedCoverage, DefaultConfig())

	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	// The deferral goes through Resolve, the real door. A hand-written
	// assurance_resolution row could carry a spelling the writer never
	// produces — and a disagreement between writer and reader is exactly the
	// defect this test exists for, so seeding one by hand would hide it.
	var exception ids.UUID
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT id FROM assurance_exception WHERE subject_id = $1 AND type = $2`,
			sick.DealID, TypeClosePast).Scan(&exception)
	}); err != nil {
		t.Fatal(err)
	}
	remind := time.Now().UTC().AddDate(0, 0, 14)
	if err := e.store.Resolve(ctx, exception, Resolution{
		Outcome: OutcomeRemindLater, Reason: "not this week", RemindAt: &remind,
	}, time.Now().UTC()); err != nil {
		t.Fatalf("deferring the finding: %v", err)
	}
	e.assertAssuranceWriteReadsBack(t, "forecast.exception_resolved", e.rep, "assurance_resolution")

	// Tonight the condition goes away on its own.
	future := time.Now().UTC().AddDate(0, 0, 20)
	subjects[0].ExpectedClose = &future
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	var status string
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status FROM assurance_exception WHERE id = $1`, exception).Scan(&status)
	}); err != nil {
		t.Fatal(err)
	}
	if status != "open" {
		t.Errorf("the deferred finding is %q, want %q — a rep who asked to be reminded "+
			"in two weeks is not reminded at all once the sweep closes it",
			status, "open")
	}
}

// A finding whose rule needs a source that went unread tonight stays open:
// on such a night "not observed" means "not looked", not "not there".
func TestAFindingWhoseSourceWentUnreadStaysOpen(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	amount, offered := int64(100_000_00), int64(60_000_00)
	silent := Subject{
		DealID: e.seedDeal(t), Owner: e.rep.String(),
		AmountMinor: &amount, Currency: "EUR", WinProbability: 90, Likely: true,
		OfferNetMinor: &offered, HasNextStep: true, HasEconomicBuyer: true,
	}
	subjects := []Subject{silent}
	coverage := checkedCoverage
	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) { return subjects, nil },
		func(ctx context.Context, tx pgx.Tx, now time.Time) []SourceCoverage {
			return coverage(ctx, tx, now)
		},
		DefaultConfig())
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	// Tonight the offers cannot be read, and the deal row alone no longer
	// shows the gap: OfferNetMinor is what the offers source feeds.
	subjects[0].OfferNetMinor = nil
	coverage = func(context.Context, pgx.Tx, time.Time) []SourceCoverage {
		now := time.Now().UTC()
		return []SourceCoverage{
			{Source: "mail", State: CoverageChecked, CheckedThrough: &now},
			{Source: "offers", State: CoverageUnavailable},
		}
	}
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	var status string
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status FROM assurance_exception WHERE subject_id = $1 AND type = $2`,
			silent.DealID, TypeAmountVsOffer).Scan(&status)
	}); err != nil {
		t.Fatal(err)
	}
	if status != "open" {
		t.Errorf("the offer finding is %q after a night the offers went unread, want "+
			"open — clearing it would read an unread source as an all-clear", status)
	}

	// The admit arm: the NEXT night the offers are read again and agree. Now
	// absence is a looked-at fact, and the finding clears.
	subjects[0].OfferNetMinor = &amount
	coverage = checkedCoverage
	got, err := scanner.Scan(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if got.Cleared != 1 {
		t.Errorf("the read-again night cleared %d findings, want 1", got.Cleared)
	}
	if err := e.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status FROM assurance_exception WHERE subject_id = $1 AND type = $2`,
			silent.DealID, TypeAmountVsOffer).Scan(&status)
	}); err != nil {
		t.Fatal(err)
	}
	if status != ExceptionConditionCleared {
		t.Errorf("after a checked night with the offer agreeing, the finding is %q, "+
			"want %q", status, ExceptionConditionCleared)
	}
}

// seedDeal writes a real OPEN deal row, because the departed sweep asks the
// DEAL what it is rather than trusting the set a pass happened to walk. A
// subject leaves the eligible set through depart, which is the transition
// these tests are about; seeding one already gone would skip it.
func (e *scanEnv) seedDeal(t *testing.T) string {
	t.Helper()
	return e.seedDealOwnedBy(t, e.rep)
}

// seedDealOwnedBy is seedDeal for a deal somebody other than the env's rep owns.
func (e *scanEnv) seedDealOwnedBy(t *testing.T, owner ids.UUID) string {
	t.Helper()
	ctx := context.Background()
	if e.pipeline == ids.Nil {
		e.pipeline, e.stage = ids.NewV7(), ids.NewV7()
		if _, err := e.owner.Exec(ctx,
			// Named for this env: pipeline names are unique estate-wide and
			// these tests run in parallel against one database.
			`INSERT INTO pipeline (id, name) VALUES ($1, $2)`,
			e.pipeline, "Assurance "+e.pipeline.String()); err != nil {
			t.Fatalf("seeding the pipeline: %v", err)
		}
		if _, err := e.owner.Exec(ctx,
			`INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`,
			e.stage, e.pipeline); err != nil {
			t.Fatalf("seeding the stage: %v", err)
		}
	}
	id := ids.NewV7()
	if _, err := e.owner.Exec(ctx, `
		INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'Assurance subject', 'open', $2, $3, $4, 'manual', 'test')`,
		id, owner, e.pipeline, e.stage); err != nil {
		t.Fatalf("seeding an open deal: %v", err)
	}
	return id.String()
}

// depart moves a deal out of the eligible set the way a rep does.
func (e *scanEnv) depart(t *testing.T, dealID string) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(),
		// closed_at travels with the status: deal_closed_at holds a won deal to
		// having one, which is the same invariant the sweep leans on.
		`UPDATE deal SET status = 'won', closed_at = now() WHERE id = $1`, dealID); err != nil {
		t.Fatalf("winning the deal: %v", err)
	}
}

// rejoin puts a deal back in the eligible set, the way a reopen or a restore
// does.
func (e *scanEnv) rejoin(t *testing.T, dealID string) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE deal SET status = 'open', closed_at = NULL, archived_at = NULL WHERE id = $1`, dealID); err != nil {
		t.Fatalf("reopening the deal: %v", err)
	}
}

// A DEAL THAT COMES BACK GETS ITS FINDING BACK.
//
// Departure is not an answer anybody gave, so the scan that closed the finding
// may open it again — the same reading that reopens a cleared condition. Left
// closed, a restored deal carries a permanently invisible finding: the queue
// never shows it, and the nightly pass re-detects the condition every night
// without being able to say so.
func TestAFindingReopensWhenItsDealRejoinsTheEligibleSet(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	past := time.Now().UTC().AddDate(0, 0, -10)
	dealID := e.seedDeal(t)
	subject := Subject{
		DealID: dealID, Owner: e.rep.String(), ExpectedClose: &past,
		WinProbability: 90, Likely: true, HasNextStep: true, HasEconomicBuyer: true,
	}
	subjects := []Subject{subject}
	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) { return subjects, nil },
		checkedCoverage, DefaultConfig())
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	e.depart(t, dealID)
	subjects = nil
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if got := e.statusOf(t, dealID); got != ExceptionSubjectDeparted {
		t.Fatalf("the departed deal's finding is %q, want %q before the reopen", got, ExceptionSubjectDeparted)
	}

	e.rejoin(t, dealID)
	subjects = []Subject{subject}
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if got := e.statusOf(t, dealID); got != "open" {
		t.Errorf("the finding is %q after its deal rejoined the eligible set, want open — "+
			"a closing nobody answered must not outlive the fact that caused it", got)
	}
}

// A deal that LEAVES the eligible set closes its findings, and says which fact
// that was.
//
// Won, lost or archived, the deal stops being read by the pass — so the
// clearing beside this one never sees it again and deliberately says nothing:
// absence is a claim about what was walked. Left there, the finding stays open
// forever, and the queue carries a row nobody can act on with a count that is
// wrong by however many deals closed this quarter.
//
// The status is asserted, not just the closure: `resolved` would forge an
// answer nobody gave and `condition_cleared` would claim the condition went
// when what went is the record.
func TestAFindingWhoseDealLeftTheEligibleSetIsClosedAsDeparted(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	past := time.Now().UTC().AddDate(0, 0, -10)
	departingID := e.seedDeal(t)
	stayingID := e.seedDeal(t)
	subject := func(id string) Subject {
		return Subject{
			DealID: id, Owner: e.rep.String(), ExpectedClose: &past,
			WinProbability: 90, Likely: true, HasNextStep: true, HasEconomicBuyer: true,
		}
	}
	subjects := []Subject{subject(departingID), subject(stayingID)}
	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) { return subjects, nil },
		checkedCoverage, DefaultConfig())

	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	// The rep wins it, so it leaves the set the pass reads.
	e.depart(t, departingID)
	subjects = []Subject{subject(stayingID)}
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	if got := e.statusOf(t, departingID); got != ExceptionSubjectDeparted {
		t.Errorf("the won deal's finding is %q, want %q — left open it sits in the queue with "+
			"nothing a reader can do about it", got, ExceptionSubjectDeparted)
	}
	// The deal still in the set is untouched: its condition is still true.
	if got := e.statusOf(t, stayingID); got != "open" {
		t.Errorf("a deal still in the eligible set was closed as %q — the sweep has just closed "+
			"a finding somebody still owes", got)
	}
}

// A pass that read NO deals closes nothing as departed.
//
// The sweep asks each finding's own deal rather than taking the complement of
// the set the pass walked. Complement would make a read that returned nothing —
// or half — look like every deal in the installation leaving at once, which is
// the one direction this must not fail in.
func TestAPassThatReadNoDealsClosesNothingAsDeparted(t *testing.T) {
	t.Parallel()
	e := setupScan(t)
	ctx := e.as()

	past := time.Now().UTC().AddDate(0, 0, -10)
	liveID := e.seedDeal(t)
	subjects := []Subject{{
		DealID: liveID, Owner: e.rep.String(), ExpectedClose: &past,
		WinProbability: 90, Likely: true, HasNextStep: true, HasEconomicBuyer: true,
	}}
	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) { return subjects, nil },
		checkedCoverage, DefaultConfig())
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	subjects = nil
	if _, err := scanner.Scan(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if got := e.statusOf(t, liveID); got != "open" {
		t.Errorf("a still-open deal's finding is %q after a pass that read nothing — an empty "+
			"read is not evidence that the deal left", got)
	}
}

// statusOf reads one deal's close-past finding back.
func (e *scanEnv) statusOf(t *testing.T, dealID string) string {
	t.Helper()
	var status string
	if err := e.store.InTx(e.as(), func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status FROM assurance_exception WHERE subject_id = $1 AND type = $2`,
			dealID, TypeClosePast).Scan(&status)
	}); err != nil {
		t.Fatal(err)
	}
	return status
}

// readOnly is the same rep without the forecast UPDATE grant: they may look at
// the queue and may not change what is in it.
func (e *scanEnv) readOnly() context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{"forecast": {Read: true}},
			RowScope: principal.RowScopeAll,
		},
	})
}

// Closing a finding is an UPDATE of the forecast, whichever sweep does it.
//
// Both sweeps close rows nobody answered, so a caller who may only read the
// queue must not reach either. The sentinel is what says so: a permitted sweep
// over a deal that is still open closes nothing either, so a row count cannot
// tell a refusal from a pass with nothing to do.
func TestNeitherClosingSweepRunsForAReaderWhoMayNotUpdate(t *testing.T) {
	t.Parallel()
	e := setupScan(t)

	past := time.Now().UTC().AddDate(0, 0, -10)
	dealID := e.seedDeal(t)
	subjects := []Subject{{
		DealID: dealID, Owner: e.rep.String(), ExpectedClose: &past,
		WinProbability: 90, Likely: true, HasNextStep: true, HasEconomicBuyer: true,
	}}
	scanner := NewScanner(e.store,
		func(context.Context, pgx.Tx, time.Time, []SourceCoverage) ([]Subject, error) { return subjects, nil },
		checkedCoverage, DefaultConfig())
	if _, err := scanner.Scan(e.as(), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	if err := e.store.InTx(e.readOnly(), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := e.store.CloseDeparted(ctx, tx, nil, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("CloseDeparted answered %v, want %v", err, apperrors.ErrPermissionDenied)
		}
		if _, err := e.store.CloseCleared(ctx, tx, []string{TypeClosePast}, []string{dealID}, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("CloseCleared answered %v, want %v", err, apperrors.ErrPermissionDenied)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The deal is still open, so nothing else in this database can close its
	// finding: CloseDeparted reaches only departed subjects, and CloseCleared
	// only the subject ids its caller names.
	if got := e.statusOf(t, dealID); got != "open" {
		t.Errorf("the finding is %q after a refused sweep, want it untouched at open", got)
	}
}

// A sweep with nothing to sweep over closes nothing and says so without a
// statement: an empty type or subject list is a pass that evaluated nothing,
// and `= ANY('{}')` would match no row anyway — the early answer is what keeps
// "nothing to do" from reading as "everything cleared".
func TestClearingWithoutTypesOrSubjectsClosesNothing(t *testing.T) {
	t.Parallel()
	e := setupScan(t)

	dealID := e.seedDeal(t)
	if err := e.store.InTx(e.as(), func(ctx context.Context, tx pgx.Tx) error {
		for _, c := range []struct {
			name     string
			types    []string
			subjects []string
		}{
			{"no types", nil, []string{dealID}},
			{"no subjects", []string{TypeClosePast}, nil},
		} {
			closed, err := e.store.CloseCleared(ctx, tx, c.types, c.subjects, nil)
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			if closed != 0 {
				t.Errorf("%s: closed %d finding(s), want none", c.name, closed)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The subject seam against a real database.
//
// The census here is the point: assurance.Subject once had fourteen fields and
// the seam populated nine, so a scheduled pass would have raised "no next
// step" and "no economic buyer" against every deal in the installation — the
// unpopulated zero value is exactly the shape those rules fire on. The dressed
// fixture below makes every field non-zero, and the reflection walk fails the
// moment a new rule input exists that this fixture (and therefore the seam)
// does not feed.

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// dressedDeal seeds one open deal carrying a value in every Subject field. It
// is at 95% with a provisional close date and has an inbound email, a
// same-currency sent offer and active contract. It has two close-date pushes
// plus one pull-in that must not count, an open task, and an economic buyer.
func dressedDeal(t *testing.T, e *integration.Env) ids.UUID {
	t.Helper()
	pipeline, open, _ := integration.DealFixture(t, e)
	owner := integration.OwnerConn(t)
	ctx := context.Background()

	deal := integration.SeedIDRow(t, owner, `
		INSERT INTO deal (id, pipeline_id, stage_id, name, owner_id, status, source, captured_by,
		                  amount_minor, currency, expected_close_date, close_date_provisional,
		                  win_probability_override, win_probability_set_by)
		VALUES ($1, $2, $3, 'Dressed Subject', $4, 'open', 'manual', 'test',
		        4200000, 'EUR', now()::date + 30, true, 95, 'human')`,
		pipeline, open, e.Rep1)

	// A required criterion the stage declares and nothing has shown met, which
	// is what UnmetExitCriteria counts. Unmet by ABSENCE of evidence here; the
	// refuted and not-met cases are asserted in the rule's own suite.
	if _, err := owner.Exec(ctx, `
		INSERT INTO stage_exit_criterion (stage_id, key, label, kind, "position")
		VALUES ($1, 'buyer_confirmed', 'The buyer confirmed', 'buyer_confirmed', 0)`,
		open); err != nil {
		t.Fatalf("seeding a stage exit criterion: %v", err)
	}

	inbound := integration.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
		VALUES ($1, 'email', 'they wrote', now() - interval '2 days', 'inbound', 'manual', 'test')`)
	integration.LinkActivity(t, owner, inbound, "deal", deal)

	// The buyer's mail shows a second criterion met.
	met := integration.SeedIDRow(t, owner, `
		INSERT INTO stage_exit_criterion (id, stage_id, key, label, kind, "position")
		VALUES ($1, $2, 'budget', 'Budget confirmed', 'buyer_confirmed', 1)`, open)
	if _, err := owner.Exec(ctx, `
		INSERT INTO deal_stage_evidence (deal_id, criterion_id, source_type, source_id,
		                                 author_side, commitment, met, observed_at, extracted_by)
		VALUES ($1, $2, 'activity', $3, 'buyer', 'agreed', true, now(), 'test')`,
		deal, met, inbound); err != nil {
		t.Fatalf("recording the met criterion: %v", err)
	}

	task := integration.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, is_done, source, captured_by)
		VALUES ($1, 'task', 'Agree next step', now(), false, 'manual', 'test')`)
	integration.LinkActivity(t, owner, task, "deal", deal)

	if _, err := owner.Exec(ctx, `
		INSERT INTO offer (deal_id, offer_number, status, currency, net_minor, tax_minor, gross_minor, source, captured_by)
		VALUES ($1, 'A-1', 'sent', 'EUR', 4300000, 817000, 5117000, 'manual', 'test')`, deal); err != nil {
		t.Fatalf("seeding the sent offer: %v", err)
	}
	// A second, newer offer in another currency must NOT become the total: a
	// USD minor count next to an EUR deal amount is not a discrepancy, it is an
	// exchange rate.
	if _, err := owner.Exec(ctx, `
		INSERT INTO offer (deal_id, offer_number, status, currency, net_minor, gross_minor, source, captured_by, updated_at)
		VALUES ($1, 'A-2', 'sent', 'USD', 9900000, 9900000, 'manual', 'test', now() + interval '1 minute')`,
		deal); err != nil {
		t.Fatalf("seeding the foreign-currency offer: %v", err)
	}

	company := integration.SeedIDRow(t, owner, `
		INSERT INTO company (id, display_name, source, captured_by)
		VALUES ($1, 'Buyer GmbH', 'manual', 'test')`)
	if _, err := owner.Exec(ctx, `
		INSERT INTO contract (company_id, deal_id, title, value_minor, currency,
		                      status, signed_on, source, captured_by)
		VALUES ($1, $2, 'MSA', 4100000, 'EUR', 'active', now()::date, 'manual', 'test')`,
		company, deal); err != nil {
		t.Fatalf("seeding the signed contract: %v", err)
	}

	contact := integration.SeedIDRow(t, owner, `
		INSERT INTO contact (id, full_name, source, captured_by)
		VALUES ($1, 'Signer', 'manual', 'test')`)
	if _, err := owner.Exec(ctx, `
		INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'economic_buyer', 'manual', 'test')`,
		contact, deal); err != nil {
		t.Fatalf("seeding the economic buyer: %v", err)
	}

	// Two pushes and one pull-in. Only moves to a LATER date count: pulling a
	// date closer is the opposite of the pattern the rule pages about.
	for _, dates := range [][2]string{
		{"2026-09-01", "2026-09-15"},
		{"2026-09-15", "2026-10-01"},
		{"2026-10-01", "2026-09-20"},
	} {
		if _, err := owner.Exec(ctx, `
			INSERT INTO audit_log (actor_type, actor_id, action, entity_type,
			                       entity_id, before, after)
			VALUES ('human', 'test', 'update', 'deal', $1,
			        jsonb_build_object('expected_close_date', $2::text),
			        jsonb_build_object('expected_close_date', $3::text))`,
			deal, dates[0], dates[1]); err != nil {
			t.Fatalf("seeding a close-date move: %v", err)
		}
	}
	return deal
}

func subjectsFor(t *testing.T, e *integration.Env) []assurance.Subject {
	t.Helper()
	asOf := clocktest.Now(t)
	var out []assurance.Subject
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = AssuranceSubjects(e.Admin(), tx, asOf, []assurance.SourceCoverage{
			{Source: sourceMail, State: assurance.CoverageChecked, CheckedThrough: &asOf},
		})
		return err
	}); err != nil {
		t.Fatalf("reading the subjects: %v", err)
	}
	return out
}

func TestEveryRuleInputHasAnAssembledSource(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	deal := dressedDeal(t, e)

	var subject *assurance.Subject
	for _, s := range subjectsFor(t, e) {
		if s.DealID == deal.String() {
			found := s
			subject = &found
		}
	}
	if subject == nil {
		t.Fatal("the dressed deal is not among the subjects")
	}

	// The census: a Subject field the dressed fixture leaves at its zero value
	// is a rule input the seam does not assemble — the exact hole that would
	// have raised false findings against every deal in the installation.
	v := reflect.ValueOf(*subject)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Errorf("Subject.%s is the zero value on a fixture dressed to fill "+
				"every field: either the seam does not assemble it or this fixture "+
				"must grow with the new rule input", v.Type().Field(i).Name)
		}
	}

	if got := *subject.OfferNetMinor; got != 4300000 {
		t.Errorf("offer net = %d, want the newest SAME-CURRENCY sent offer's net (4300000), "+
			"not its gross with tax and not a foreign-currency total", got)
	}
	if got := *subject.ContractTotalMinor; got != 4100000 {
		t.Errorf("contract total = %d, want 4100000", got)
	}
	if subject.CloseDatePushes != 2 {
		t.Errorf("close-date pushes = %d, want 2: two moves later count, the pull-in does not",
			subject.CloseDatePushes)
	}
}

// The mailbox is graded by connector health, not mail volume: a quiet mailbox
// on a healthy connector is checked, and no connector at all is not_connected
// rather than a repair that nobody can perform.
func TestMailCoverageGradesTheConnectorNotTheTraffic(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	owner := integration.OwnerConn(t)
	ctx := context.Background()
	now := time.Now().UTC()

	read := func() assurance.SourceCoverage {
		t.Helper()
		var out assurance.SourceCoverage
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			for _, c := range AssuranceCoverage(context.Background(), tx, now) {
				if c.Source == "mail" {
					out = c
				}
			}
			return nil
		}); err != nil {
			t.Fatalf("reading coverage: %v", err)
		}
		return out
	}

	if got := read(); got.State != assurance.CoverageNotConnected {
		t.Fatalf("no mail connection reads %q, want not_connected", got.State)
	}

	conn := integration.SeedIDRow(t, owner, `
		INSERT INTO capture_connection (id, provider, user_id, status)
		VALUES ($1, 'gmail', $2, 'connected')`, e.Rep1)
	if got := read(); got.State != assurance.CoverageUnavailable {
		t.Fatalf("connected but never synced reads %q, want unavailable", got.State)
	}

	if _, err := owner.Exec(ctx, `
		INSERT INTO capture_sync_state (connection_id, last_success_at)
		VALUES ($1, now() - interval '3 hours')`, conn); err != nil {
		t.Fatalf("seeding the checkpoint: %v", err)
	}
	got := read()
	if got.State != assurance.CoverageChecked {
		t.Fatalf("healthy checkpoint over a mailbox with NO mail reads %q, want checked "+
			"— a quiet week is not a broken connector", got.State)
	}
	if got.CheckedThrough == nil {
		t.Fatal("a checked source carries the instant it was read through")
	}

	if _, err := owner.Exec(ctx, `
		UPDATE capture_sync_state SET last_success_at = now() - interval '5 days'
		WHERE connection_id = $1`, conn); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.State != assurance.CoverageStale {
		t.Fatalf("a checkpoint five days behind reads %q, want stale", got.State)
	}

	if _, err := owner.Exec(ctx, `
		UPDATE capture_connection SET status = 'reauth_required' WHERE id = $1`, conn); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.State != assurance.CoveragePermissionLimited {
		t.Fatalf("a connector needing re-auth reads %q, want permission_limited", got.State)
	}

	// One healthy mailbox must not mask a broken sibling: min() ignores NULL,
	// so without the fail-closed count a never-synced second connection would
	// vanish from the aggregate and the source would read checked.
	if _, err := owner.Exec(ctx, `
		UPDATE capture_connection SET status = 'connected' WHERE id = $1;`, conn); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `
		UPDATE capture_sync_state SET last_success_at = now() - interval '1 hour'
		WHERE connection_id = $1`, conn); err != nil {
		t.Fatal(err)
	}
	integration.SeedIDRow(t, owner, `
		INSERT INTO capture_connection (id, provider, user_id, status)
		VALUES ($1, 'imap', $2, 'connected')`, e.Rep2)
	if got := read(); got.State != assurance.CoverageUnavailable {
		t.Fatalf("a healthy mailbox beside a never-synced one reads %q, want unavailable "+
			"— the checked claim covers every live mailbox", got.State)
	}
}

// An empty native offers table is checked-and-found-nothing, not a broken
// source: it lives in the same database as the run itself.
func TestAnEmptyOfferTableIsCheckedNotUnavailable(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		for _, c := range AssuranceCoverage(context.Background(), tx, time.Now().UTC()) {
			if c.Source == "offers" && c.State != assurance.CoverageChecked {
				t.Errorf("an empty offer table reads %q, want checked", c.State)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Every deal read asks for the deal's win chance, which reads the deal's
// evidence in one statement. That statement takes longer to plan than to run
// for one deal, so it keeps its generic plan from the first read. It binds no
// column a partial index's predicate compares, since a generic plan cannot.
func TestADealsEvidenceReadKeepsItsGenericPlan(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	deal := integration.SeedIDRow(t, integration.OwnerConn(t), `
		INSERT INTO deal (id, pipeline_id, stage_id, name, owner_id, status, source, captured_by)
		VALUES ($1, $2, $3, 'Evidence Deal', $4, 'open', 'manual', 'test')`, pipeline, open, e.Rep1)
	sent := &sentStatements{}
	config := e.Pool.Config()
	config.ConnConfig.Tracer = sent
	pool, err := testdb.OwnPoolFromConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for range 2 {
		if err := database.WithTx(e.Admin(), pool, func(tx pgx.Tx) error {
			_, err := assuranceEvidenceSubjects(e.Admin(), tx, clocktest.Now(t), nil, []ids.UUID{deal})
			return err
		}); err != nil {
			t.Fatalf("reading the deal's evidence: %v", err)
		}
	}
	boundIndexedColumn := boundIndexedColumns(t, e.Pool)
	generic, read := false, 0
	for _, sql := range sent.sql {
		if strings.Contains(sql, "set_config('plan_cache_mode', 'force_generic_plan'") {
			generic = true
		}
		if strings.HasPrefix(sql, "SELECT set_config('plan_cache_mode', $1") {
			generic = false
		}
		if !strings.Contains(sql, "AS last_customer_progress_at") {
			continue
		}
		read++
		if !generic {
			t.Errorf("the evidence statement ran without its generic plan:\n%.200s", sql)
		}
		if found := boundIndexedColumn.FindString(sql); found != "" {
			t.Errorf("the evidence statement binds %q under a generic plan; spell it as a literal:\n%.200s", found, sql)
		}
	}
	if read != 2 {
		t.Fatalf("the evidence statement was sent %d times, want 2", read)
	}
}

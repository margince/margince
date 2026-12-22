// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// The 360 exists to replace a stack of round trips with one. That promise
// is only true if the assembly's cost is flat in the size of the account:
// a per-contact strength read, or a per-deal stage lookup, would turn one
// HTTP call into N database calls and quietly reintroduce exactly what the
// endpoint was built to remove.
//
// So this counts queries rather than milliseconds. A timing assertion on a
// shared CI box measures the box; a query count measures the code, and it
// is the number that actually degrades when someone adds a loop.

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	company360svc "github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/installseam"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// countingTracer counts the statements one pool issues, ignoring the
// transaction and GUC plumbing every workspace transaction pays once —
// what is under test is how the section reads scale, not BEGIN.
type countingTracer struct {
	mu            sync.Mutex
	count         int
	languageReads int
}

func (t *countingTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	t.counted(data.SQL, data.Args)
	return ctx
}

// A read snapshot sends some statements inside batches, so a batch's
// statements count too. Its session statements are plumbing, as BEGIN is.
func (*countingTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	return ctx
}

func (t *countingTracer) TraceBatchQuery(_ context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	t.counted(data.SQL, data.Args)
}

func (*countingTracer) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}

// sessionPlumbing are the prefixes of the transaction and session statements
// every read pays, whatever it reads.
var sessionPlumbing = []string{
	"BEGIN", "COMMIT", "ROLLBACK", "SELECT SET_CONFIG", "SAVEPOINT", "RELEASE SAVEPOINT",
	"SELECT CURRENT_SETTING", "WITH PREVIOUS AS MATERIALIZED (SELECT CURRENT_SETTING",
}

func (t *countingTracer) counted(statement string, args []any) {
	sql := strings.TrimSpace(strings.ToUpper(statement))
	for _, plumbing := range sessionPlumbing {
		if strings.HasPrefix(sql, plumbing) {
			return
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.count++
	for _, arg := range args {
		if key, ok := arg.(string); ok && key == identity.BaseLanguage.Key() {
			t.languageReads++
		}
	}
}

func (t *countingTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (t *countingTracer) total() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.count
}

// tracedPool opens a second app-role pool that counts its statements.
func tracedPool(t *testing.T, tracer pgx.QueryTracer) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(testdb.For(t).AppDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = tracer
	cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		database.RegisterIDTypes(conn)
		return nil
	}
	traced, err := testdb.OwnPoolFromConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(traced.Close)
	return traced
}

func TestCompany360CostDoesNotGrowWithTheAccount(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)

	// One pipeline for both accounts: the fixture seeds the workspace
	// default, and seeding it twice is a conflict, not a second pipeline.
	pipeline, stage, _ := recordfixture.DealFixture(t, e)
	small := seedAccount(t, e, owner, "Small Account", 1, pipeline, stage)
	large := seedAccount(t, e, owner, "Large Account", 12, pipeline, stage)

	tracer := &countingTracer{}
	pool := tracedPool(t, tracer)
	traced := database.BindTo(pool, ids.From[ids.WorkspaceKind](e.WS))
	svc := company360svc.NewService(pool, contacts.NewStore(traced),
		deals.NewStore(traced, installseam.Deals()), recordfixture.ProjectsStore(traced),
		approvals.NewService(traced), func() time.Time { return company360Clock })
	ctx := e.Admin()

	before := tracer.total()
	if _, err := svc.Assemble(ctx, small); err != nil {
		t.Fatalf("assemble the small account: %v", err)
	}
	smallCost := tracer.total() - before

	before = tracer.total()
	if _, err := svc.Assemble(ctx, large); err != nil {
		t.Fatalf("assemble the large account: %v", err)
	}
	largeCost := tracer.total() - before

	if largeCost != smallCost {
		t.Errorf("assembling an account with 12 contacts and 12 deals cost %d queries, one with 1 cost %d — "+
			"the composite read must be flat in the size of the account, or it is the round-trip stack it replaced",
			largeCost, smallCost)
	}
	// Every timeline page reads commitment admission evidence in one batch. Beyond the
	// equality above the budget covers one language read and one zone read. It adds two
	// commitment reads, theirs and its completeness count. It adds one read for next steps
	// outside the caller's row scope. It adds one party read for the timeline page's
	// authors, one statement for the whole page, which the equality above holds flat. One
	// separate read counts all pending proposals beyond the displayed page. One more names
	// who created the company, which its rail shows. The commitment evidence read switches
	// to its generic plan first, which is one more statement and spares a plan of the gate
	// on every page. The clock here is a past instant the stored strength dates cannot
	// answer. So strength reads the stored row and then the history's dates and the
	// window's counts. The single-thread threshold is read from the reporting framework's
	// own table. The contacts and billing contacts lists each count what row scope hid,
	// from the statement the list reads, so each adds one read. The company read
	// also names the colleagues who hold hidden contacts in one batch.
	// The linked-leads section adds one scoped page and one completeness count.
	// The status line How it stands shows is one keyed read.
	// The top card reads the reader's meeting and the colleagues' in one statement.
	const budget = 70
	if tracer.languageReads != 2 {
		t.Errorf("two assemblies read base language %d times, want once each", tracer.languageReads)
	}
	if smallCost > budget {
		t.Errorf("one 360 issued %d queries, budget is %d", smallCost, budget)
	}
	// At the present the strength fold reads the dates each contact stores.
	// The page then spends fewer statements than at a past instant.
	present := company360svc.NewService(pool, contacts.NewStore(traced),
		deals.NewStore(traced, installseam.Deals()), recordfixture.ProjectsStore(traced),
		approvals.NewService(traced), time.Now)
	before = tracer.total()
	if _, err := present.Assemble(ctx, large); err != nil {
		t.Fatalf("assemble the large account at the present: %v", err)
	}
	if presentCost := tracer.total() - before; presentCost >= largeCost {
		t.Errorf("assembling at the present cost %d queries, at a past instant %d: the stored strength dates were not read",
			presentCost, largeCost)
	}
}

// seedAccount builds one company with n employed contacts (each with
// an interaction, so strength is real work) and n open deals.
func seedAccount(t *testing.T, e *recordfixture.Env, owner *pgx.Conn, name string, n int,
	pipeline ids.PipelineID, stage ids.StageID,
) ids.CompanyID {
	t.Helper()
	company := e.SeedCompany(t, name, &e.Rep1)
	for range n {
		contact := e.SeedContact(t, name+" contact", &e.Rep1)
		e.WsExec(t, `INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
			VALUES ('employment', $1, $2, 'manual', 'human:x')`, contact, company)
		activity := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
			VALUES ($1, 'email', 'touch', '2026-05-28T09:00:00Z', 'inbound', 'manual', 'human:x')`)
		recordfixture.LinkActivity(t, owner, activity, "contact", contact)

		deal := e.SeedDeal(t, name+" deal", pipeline, stage, &e.Rep1)
		e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company)
		e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
			VALUES ('deal_stakeholder', $1, $2, 'champion', 'manual', 'human:x')`, contact, deal)
	}
	return ids.From[ids.CompanyKind](company)
}

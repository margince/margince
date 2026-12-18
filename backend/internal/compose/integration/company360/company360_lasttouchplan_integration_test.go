// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// The account's last-touch statement under the generic plan a pooled
// connection keeps once it has run the statement a few times.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	company360svc "github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// statementRecorder keeps the newest statement whose text starts with prefix.
type statementRecorder struct {
	prefix string
	mu     sync.Mutex
	sql    string
	args   []any
}

func (r *statementRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(strings.TrimSpace(data.SQL), r.prefix) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.sql, r.args = data.SQL, data.Args
	}
	return ctx
}

func (*statementRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// textArgs spells each id, and each list of ids, as the text the simple protocol
// writes into the statement.
func textArgs(args []any) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = arg
		if v := reflect.ValueOf(arg); v.Kind() == reflect.Slice {
			texts := make([]string, v.Len())
			for j := range texts {
				texts[j] = fmt.Sprint(v.Index(j).Interface())
			}
			out[i] = texts
		} else if id, ok := arg.(ids.UUID); ok {
			out[i] = id.String()
		}
	}
	return out
}

// planNode is the part of an EXPLAIN node this test reads.
type planNode struct {
	NodeType            string     `json:"Node Type"`                   //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	JoinFilter          string     `json:"Join Filter"`                 //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	RemovedByJoinFilter int64      `json:"Rows Removed by Join Filter"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	ActualLoops         int64      `json:"Actual Loops"`                //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	Plans               []planNode `json:"Plans"`                       //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
}

// removedRows is what the node's join filter threw away over all its loops;
// EXPLAIN reports the count per loop.
func (n planNode) removedRows() int64 {
	return n.RemovedByJoinFilter * max(n.ActualLoops, 1)
}

// wasteful names each join that threw rows away, with the filter it applied.
func (n planNode) wasteful() []string {
	var out []string
	if removed := n.removedRows(); removed > 0 {
		out = append(out, fmt.Sprintf("%s dropped %d rows on %s", n.NodeType, removed, n.JoinFilter))
	}
	for _, child := range n.Plans {
		out = append(out, child.wasteful()...)
	}
	return out
}

func (n planNode) removedByJoinFilter() int64 {
	total := n.removedRows()
	for _, child := range n.Plans {
		total += child.removedByJoinFilter()
	}
	return total
}

// The walk joins the activities it reached to their rows. A join that rereads
// the whole reached set for each row costs the square of a long history.
// The generic plan prices that join at a few rows, so only a long history shows it.
func TestTheLastTouchWalkDoesNotRereadItsReachForEachActivity(t *testing.T) {
	t.Parallel()
	const history, otherMail = 3000, 60000
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	company := e.SeedCompany(t, "Long History AG", &e.Rep1)
	employee := e.SeedContact(t, "Long History Contact", &e.Rep1)
	employAt(t, e, employee, company, nil)
	if _, err := owner.Exec(context.Background(), `
		WITH made AS (
		  INSERT INTO activity (id, kind, direction, subject, occurred_at, created_at, source, captured_by)
		  SELECT public.uuidv7(), 'email', CASE WHEN n % 2 = 0 THEN 'inbound' ELSE 'outbound' END,
		         'mail ' || n, $1::timestamptz - n * interval '1 hour', $1::timestamptz - n * interval '1 hour',
		         'manual', 'human:x'
		  FROM generate_series(1, $2) AS n
		  RETURNING id)
		INSERT INTO activity_link (activity_id, entity_type, company_id) SELECT id, 'company', $3 FROM made`,
		company360Clock.Add(-time.Hour), history, company); err != nil {
		t.Fatalf("seeding the long history: %v", err)
	}
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, direction, subject, occurred_at, created_at, source, captured_by)
		SELECT public.uuidv7(), 'email', 'inbound', 'elsewhere ' || n, $1::timestamptz - n * interval '1 minute',
		       $1::timestamptz - n * interval '1 minute', 'manual', 'human:x'
		FROM generate_series(1, $2) AS n`, company360Clock, otherMail); err != nil {
		t.Fatalf("seeding the other accounts' mail: %v", err)
	}
	if _, err := owner.Exec(context.Background(), `ANALYZE activity, activity_link`); err != nil {
		t.Fatalf("analyzing: %v", err)
	}

	recorder := &statementRecorder{prefix: "WITH reach AS MATERIALIZED"}
	traced := tracedPool(t, recorder)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	asked := []ids.CompanyID{ids.From[ids.CompanyKind](company)}
	if err := database.WithTx(rep, traced, func(tx pgx.Tx) error {
		touched, err := company360svc.LastTouchFor(rep, tx, asked, company360Clock, company360svc.AssembleOptions{})
		if err == nil && touched[asked[0]].Contact == nil {
			t.Error("the long history answered no last contact, so the statement was not exercised")
		}
		return err
	}); err != nil {
		t.Fatalf("reading the last touch: %v", err)
	}
	if recorder.sql == "" {
		t.Fatal("no last-touch statement was sent")
	}

	var plan []struct {
		Plan planNode `json:"Plan"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	}
	// A prepared statement outlives the transaction on its pooled connection, so
	// each run names its own and a repeated run cannot find the name taken.
	name := "last_touch_" + strings.ReplaceAll(ids.NewV7().String(), "-", "")
	err := database.WithTx(rep, e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(rep, `SET LOCAL plan_cache_mode = force_generic_plan`); err != nil {
			return err
		}
		if _, err := tx.Exec(rep, `PREPARE `+name+` AS `+recorder.sql); err != nil {
			return err
		}
		holes := make([]string, len(recorder.args))
		for i := range holes {
			holes[i] = fmt.Sprintf("$%d", i+1)
		}
		var raw []byte
		// A utility statement describes no parameters, so the extended protocol
		// refuses its arguments; the simple protocol writes them into the text.
		if err := tx.QueryRow(rep, `EXPLAIN (ANALYZE, FORMAT JSON) EXECUTE `+name+`(`+strings.Join(holes, ", ")+`)`,
			append([]any{pgx.QueryExecModeSimpleProtocol}, textArgs(recorder.args)...)...).Scan(&raw); err != nil {
			return err
		}
		return json.Unmarshal(raw, &plan)
	})
	if err != nil {
		t.Fatalf("explaining the statement under a generic plan: %v", err)
	}
	if len(plan) != 1 {
		t.Fatalf("EXPLAIN answered %d plans, want 1", len(plan))
	}
	if removed := plan[0].Plan.removedByJoinFilter(); removed > history*10 {
		t.Errorf("the generic plan threw away %d rows in join filters over a history of %d activities, "+
			"so a join reads the whole reached set again for every row:\n%s", removed, history, strings.Join(plan[0].Plan.wasteful(), "\n"))
	}
}

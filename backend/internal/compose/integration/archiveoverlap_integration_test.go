// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Two archives of one record that overlap answer as two archives in a row do:
// both succeed and only the first writes. The second waits on the row lock the
// first takes, then reads the archive it waited for.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// leasedArchives names the archives a work lease admits one at a time, and
// why. Only one of two such archives reaches the row; the other retries the lease.
var leasedArchives = gatekit.Waive(map[string]string{
	"archiveWebForm": "the form's work lease serializes its intake and its archive, so a second archive waits on the lease",
})

// overlapCase is one archive operation and the fixture of the record it races on.
type overlapCase struct {
	name, op string
	fixture  archivedRecordFixture
}

func TestAnOverlappingSecondArchiveIsANoOp(t *testing.T) {
	t.Parallel()
	doors := archiveDoorsOf(t)
	e := archivingApp(t)
	cases := make([]overlapCase, 0, len(doors)+1)
	for op := range doors {
		if fixture, ok := archiveFixtures[op]; ok {
			cases = append(cases, overlapCase{name: op, op: op, fixture: fixture})
		}
	}
	// The fixture's edge is an employment, which locks its contact first; a
	// billing edge takes the path every other kind takes.
	cases = append(cases, overlapCase{name: "archiveRelationship/billing_contact", op: "archiveRelationship", fixture: madeBillingEdge})
	slices.SortFunc(cases, func(a, b overlapCase) int { return strings.Compare(a.name, b.name) })
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			door := doors[c.op]
			subject := c.fixture(t, e)
			headers := map[string]string{}
			if door.ifMatch {
				headers["If-Match"] = strconv.FormatInt(subject.version, 10)
			}
			queued := 2
			if leasedArchives.Waived(t, c.op) {
				queued = 1
			}
			assertOverlappingArchives(t, e, door, "/v1"+fillPath(door.path, subject.params), headers, subject.record, queued)
		})
	}
	leasedArchives.AssertAllMatched(t)
}

func madeBillingEdge(t *testing.T, e *apptest.AppEnv) archivedSubject {
	t.Helper()
	contact, company := madeContact(t, e), madeCompany(t, e)
	edge := AnyMap{"kind": "billing_contact", "role": "recipient", "contact_id": contact.ID, "company_id": company.ID}
	return byID(made(t, e, "/v1/relationships", edge), nil)
}

// assertOverlappingArchives holds the record's row while two archives of it
// run, waits until queued of them wait behind the hold, then lets them through.
func assertOverlappingArchives(
	t *testing.T, e *apptest.AppEnv, door archiveDoor, path string, headers map[string]string, record string, queued int,
) {
	t.Helper()
	ctx := context.Background()
	table, rowID := archivableRowOf(t, e, record)
	before := auditRowsOf(t, e, rowID)

	holder, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("opening the holding transaction: %v", err)
	}
	defer rollbackHolder(t, holder)
	var holderPID int32
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatalf("reading the holder's backend: %v", err)
	}
	if _, err := holder.Exec(ctx, fmt.Sprintf(`SELECT 1 FROM %s WHERE id::text = $1 FOR UPDATE`, table), rowID); err != nil {
		t.Fatalf("holding the %s row: %v", table, err)
	}

	answers := make(chan archiveAnswer, 2)
	returned := make(chan struct{})
	var first sync.Once
	for range 2 {
		go func() {
			status, err := callArchive(e, door.method, path, headers)
			answers <- archiveAnswer{status: status, err: err}
			first.Do(func() { close(returned) })
		}()
	}
	testdb.AwaitQueuedBehind(t, e.Pool, holderPID, queued, returned, "the two archives")
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("releasing the %s row: %v", table, err)
	}
	for range 2 {
		answer := <-answers
		if answer.err != nil {
			t.Fatalf("archive request: %v", answer.err)
		}
		if answer.status != door.okStatus {
			t.Errorf("an overlapping archive → %d, want %d as the first", answer.status, door.okStatus)
		}
	}
	if after := auditRowsOf(t, e, rowID); after != before+1 {
		t.Errorf("two overlapping archives wrote %d audit rows on the record, want 1", after-before)
	}
}

type archiveAnswer struct {
	status int
	err    error
}

// callArchive is one archive request that reports its failure instead of
// ending the test, because it runs off the test's goroutine.
func callArchive(e *apptest.AppEnv, method, path string, headers map[string]string) (int, error) {
	req, err := http.NewRequestWithContext(context.Background(), method, e.TS.URL+path, nil)
	if err != nil {
		return 0, err
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := e.Client.Do(req)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, resp.Body.Close()
}

// rollbackHolder ends the hold on a path that failed before it was released.
func rollbackHolder(t *testing.T, holder pgx.Tx) {
	t.Helper()
	if err := holder.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		t.Errorf("rolling back the holding transaction: %v", err)
	}
}

// archivableRowOf finds the table with an archived_at column that holds
// record by id or key, and fails unless one and only one does. It reads the catalog, so a new table needs no entry.
// It answers the table and the row's id.
func archivableRowOf(t *testing.T, e *apptest.AppEnv, record string) (table, rowID string) {
	t.Helper()
	ctx := context.Background()
	rows, err := e.Pool.Query(ctx, `
		SELECT c.table_name, c.column_name FROM information_schema.columns c
		  JOIN information_schema.tables tb ON (tb.table_schema, tb.table_name) = (c.table_schema, c.table_name)
		 WHERE c.table_schema = current_schema() AND tb.table_type = 'BASE TABLE' AND c.column_name IN ('id', 'key')
		   AND EXISTS (SELECT 1 FROM information_schema.columns a
		                WHERE (a.table_schema, a.table_name, a.column_name) = (c.table_schema, c.table_name, 'archived_at'))`)
	if err != nil {
		t.Fatalf("listing the archivable tables: %v", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Column string }])
	if err != nil {
		t.Fatalf("reading the archivable tables: %v", err)
	}
	var found []string
	for _, k := range keys {
		var id string
		err := e.Pool.QueryRow(ctx, fmt.Sprintf(`SELECT id::text FROM %s WHERE %s::text = $1`,
			pgx.Identifier{k.Table}.Sanitize(), pgx.Identifier{k.Column}.Sanitize()), record).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			t.Fatalf("looking for %s in %s: %v", record, k.Table, err)
		}
		table, rowID = pgx.Identifier{k.Table}.Sanitize(), id
		found = append(found, k.Table)
	}
	if len(found) != 1 {
		t.Fatalf("record %s is in the archivable tables %v, want exactly one", record, found)
	}
	return table, rowID
}

// auditRowsOf counts the audit rows on the record itself, so a parallel
// package writing audit rows of its own does not move the count.
func auditRowsOf(t *testing.T, e *apptest.AppEnv, rowID string) int {
	t.Helper()
	var n int
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE entity_id::text = $1`, rowID).Scan(&n); err != nil {
		t.Fatalf("counting the audit rows of %s: %v", rowID, err)
	}
	return n
}

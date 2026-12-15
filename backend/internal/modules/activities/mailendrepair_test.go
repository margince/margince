// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// mailEndRepairs are the two data tasks that store a mail's own end, each
// stepped over the same failures.
var mailEndRepairs = map[string]func(context.Context, pgx.Tx, datatask.BatchIn) (datatask.BatchOut, error){
	"search text rebuild":      RebuildSearchTextTx,
	"Vietnamese header reread": RereadOwnEndTx,
}

// scriptedTx answers each Query with the next scripted failure, or with no
// rows where the script holds nil, and fails every QueryRow with rowErr.
type scriptedTx struct {
	pgx.Tx
	queries []error
	rowErr  error
}

func (tx *scriptedTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if len(tx.queries) == 0 {
		return nil, errors.New("scriptedTx: a query the test did not expect")
	}
	next := tx.queries[0]
	tx.queries = tx.queries[1:]
	if next != nil {
		return nil, next
	}
	return noRows{}, nil
}

func (tx *scriptedTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return failedRow{err: tx.rowErr}
}

// noRows is a result with nothing in it.
type noRows struct{ pgx.Rows }

func (noRows) Close()                        {}
func (noRows) Err() error                    { return nil }
func (noRows) Next() bool                    { return false }
func (noRows) CommandTag() pgconn.CommandTag { return pgconn.NewCommandTag("SELECT 0") }

func TestOnlyTheSystemStoresAMailsOwnEnd(t *testing.T) {
	seat := principal.WithActor(context.Background(),
		principal.Principal{Type: principal.PrincipalHuman, ID: "user:a-seat"})
	for name, repair := range mailEndRepairs {
		if _, err := repair(seat, &scriptedTx{}, datatask.BatchIn{Limit: 10}); err == nil {
			t.Errorf("%s: a human seat stored mail ends", name)
		}
	}
}

func TestAMalformedCursorStopsTheMailEndRepair(t *testing.T) {
	for name, repair := range mailEndRepairs {
		_, err := repair(systemCtx(), &scriptedTx{}, datatask.BatchIn{Cursor: json.RawMessage(`"not a cursor"`), Limit: 10})
		if err == nil {
			t.Errorf("%s: a cursor that names no row was read as the start", name)
		}
	}
}

// Each statement that fails stops the batch and is reported, so the cursor
// never moves past rows whose end was not stored.
func TestAFailedStatementStopsTheMailEndRepair(t *testing.T) {
	refused := errors.New("the connection went away")
	steps := map[string]*scriptedTx{
		"locking the mails":    {queries: []error{nil, refused}},
		"storing the new ends": {queries: []error{nil, nil}, rowErr: refused},
	}
	for name, repair := range mailEndRepairs {
		for step, script := range steps {
			tx := *script
			if _, err := repair(systemCtx(), &tx, datatask.BatchIn{Limit: 10}); !errors.Is(err, refused) {
				t.Errorf("%s, %s: the failure was not reported: %v", name, step, err)
			}
		}
	}
}

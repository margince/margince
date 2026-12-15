// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestHistorySourceKeysNameTheFileAndItsIndex(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		source  string
		want    []string
		wantErr bool
	}{
		"a stored file": {source: `{"file":"ws/u/r.pst","name":"a.pst"}`, want: []string{"ws/u/r.pst", "ws/u/r.json"}},
		"no file":       {source: `{}`},
		"not a pst":     {source: `{"file":"ws/u/r.txt"}`},
		"unreadable":    {source: `[`, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := historySourceKeys([]byte(tc.source))
			if (err != nil) != tc.wantErr || !slices.Equal(got, tc.want) {
				t.Fatalf("historySourceKeys(%s) = %v, %v; want %v, err=%v", tc.source, got, err, tc.want, tc.wantErr)
			}
		})
	}
}

var errLedgerDown = errors.New("ledger down")

// downTx is a transaction whose every statement fails, the database boundary.
type downTx struct{ pgx.Tx }

func (downTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errLedgerDown
}

func (downTx) QueryRow(context.Context, string, ...any) pgx.Row { return downRow{} }

type downRow struct{}

func (downRow) Scan(...any) error { return errLedgerDown }

func TestHistoryFileLedgerFailuresReachTheCaller(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if err := queueFinishedHistoryFileTx(ctx, downTx{}, ids.NewV7()); !errors.Is(err, errLedgerDown) {
		t.Errorf("a failed source read = %v, want the database error", err)
	}
	if err := adoptHistoryFileTx(ctx, downTx{}, []byte(`{"file":"ws/u/r.pst"}`)); !errors.Is(err, errLedgerDown) {
		t.Errorf("a failed adoption = %v, want the database error", err)
	}
	if err := adoptHistoryFileTx(ctx, downTx{}, []byte(`[`)); err == nil {
		t.Error("an unreadable source must fail the adoption")
	}
}

// fileTx reads a run's source fine and then fails on the ledger write.
type fileTx struct{ downTx }

func (fileTx) QueryRow(context.Context, string, ...any) pgx.Row { return fileRow{} }

type fileRow struct{}

func (fileRow) Scan(dest ...any) error {
	file := "ws/u/r.pst"
	if out, ok := dest[0].(**string); ok {
		*out = &file
	}
	return nil
}

func TestAFailedLedgerWriteFailsTheFinishingCommit(t *testing.T) {
	t.Parallel()
	if err := queueFinishedHistoryFileTx(context.Background(), fileTx{}, ids.NewV7()); !errors.Is(err, errLedgerDown) {
		t.Errorf("a failed ledger write = %v, want the database error", err)
	}
}

type updateTx struct {
	fileTx
	tag string
}

func (u updateTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(u.tag), nil
}

func TestACancelledReboundRunQueuesItsFileOnlyWhenItEndedTheRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, tag := range []string{"UPDATE 0", "UPDATE 1"} {
		if err := cancelReboundBackfillTx(ctx, updateTx{tag: tag}, ids.NewV7()); err != nil {
			t.Errorf("cancel with %s = %v, want nil", tag, err)
		}
	}
	if err := cancelReboundBackfillTx(ctx, downTx{}, ids.NewV7()); !errors.Is(err, errLedgerDown) {
		t.Errorf("a failed cancel = %v, want the database error", err)
	}
}

// cancelTx answers the cancel's RETURNING query with the given run ids.
type cancelTx struct {
	updateTx
	runs     []ids.UUID
	queryErr error
}

func (c cancelTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &idRows{ids: c.runs}, c.queryErr
}

type idRows struct {
	pgx.Rows
	ids []ids.UUID
	at  int
}

func (r *idRows) Next() bool             { r.at++; return r.at <= len(r.ids) }
func (r *idRows) Scan(dest ...any) error { *dest[0].(*ids.UUID) = r.ids[r.at-1]; return nil }
func (r *idRows) Err() error             { return nil }
func (r *idRows) Close()                 {}

func TestCancelLiveBackfillsQueuesEachRunsFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	updated := updateTx{tag: "UPDATE 1"}
	tx := cancelTx{updateTx: updated, runs: []ids.UUID{ids.NewV7(), ids.NewV7()}}
	if err := cancelLiveBackfillsTx(ctx, tx, ids.NewV7()); err != nil {
		t.Errorf("cancelling two runs = %v, want nil", err)
	}
	if err := cancelLiveBackfillsTx(ctx, cancelTx{}, ids.NewV7()); !errors.Is(err, apperrors.ErrConflict) {
		t.Errorf("cancelling nothing = %v, want a conflict", err)
	}
	if err := cancelLiveBackfillsTx(ctx, cancelTx{queryErr: errLedgerDown}, ids.NewV7()); !errors.Is(err, errLedgerDown) {
		t.Errorf("a failed update = %v, want the database error", err)
	}
	if err := cancelLiveBackfillsTx(ctx, downTx{}, ids.NewV7()); !errors.Is(err, errLedgerDown) {
		t.Errorf("a failed lock = %v, want the database error", err)
	}
}

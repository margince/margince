// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type queryRecordingTx struct {
	pgx.Tx
	query string
}

var errStopQuery = errors.New("stop")

func (q *queryRecordingTx) Query(_ context.Context, query string, _ ...any) (pgx.Rows, error) {
	q.query = query
	return nil, errStopQuery
}

// A hidden mail never reaches the settlement answer, so its body cannot go to the model.
func TestAHiddenMailIsNeverAnOffThreadAnswerForSettlement(t *testing.T) {
	rec := &queryRecordingTx{}
	ctx := principal.SystemActing(context.Background(), "system:test")
	_, err := OffThreadAnswersTx(ctx, rec, ids.NewV7(), clocktest.Now(t), 100, 5)
	if !errors.Is(err, errStopQuery) {
		t.Fatalf("OffThreadAnswersTx = %v", err)
	}
	if !strings.Contains(rec.query, "answer.hidden_at IS NULL") {
		t.Errorf("the answer query does not exclude hidden mail:\n%s", rec.query)
	}
}

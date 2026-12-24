// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RecordHomeValidation runs after the router commits the serving attempt.
// Missing telemetry must not cost another model call.
func (m *CallMeter) RecordHomeValidation(ctx context.Context, logical ids.UUID, turn int, events []homereview.Validation) {
	if len(events) == 0 {
		return
	}
	trace, cancel := context.WithTimeout(context.WithoutCancel(database.WithoutTransactionGuard(ctx)), traceWriteTimeout)
	defer cancel()
	err := m.db.Tx(trace, func(tx pgx.Tx) error {
		const query = `INSERT INTO home_review_validation
 (ai_call_id,ordinal,turn,rule,fact_kind,fact_number,happened_chars,reason_chars,next_chars,outcome)
 SELECT c.id,e.ordinality,@turn,e.item->>'Rule',e.item->>'Kind',(e.item->>'FactNumber')::int,
 (e.item->>'Happened')::int,(e.item->>'Reason')::int,(e.item->>'Next')::int,e.item->>'Outcome'
 FROM ai_call c CROSS JOIN jsonb_array_elements(@events::jsonb) WITH ORDINALITY AS e(item,ordinality)
 WHERE c.logical_call_id=@logical AND c.is_terminal AND c.task=@homeTask`
		tag, err := tx.Exec(trace, query, pgx.NamedArgs{"turn": turn, "events": events, "logical": logical, "homeTask": TaskHomeReview})
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(events)) {
			return fmt.Errorf("expected %d Home checks, stored %d", len(events), tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		m.log.ErrorContext(trace, "Could not record Home validation", "logical_call", logical, "err", err)
	}
}

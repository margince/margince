// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (s *Store) revenueLineInputs(ctx context.Context, tx pgx.Tx, deals []revenueDeal) (map[ids.UUID][]DealLineInput, error) {
	out := map[ids.UUID][]DealLineInput{}
	if len(deals) == 0 {
		return out, nil
	}
	keys := make([]ids.UUID, 0, len(deals))
	for _, deal := range deals {
		if deal.Amount != nil {
			keys = append(keys, deal.ID)
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT deal_id,`+dealLineColumns+` FROM deal_line_item WHERE deal_id=ANY(@deals) ORDER BY deal_id,position,id`, pgx.NamedArgs{"deals": keys})
	if err != nil {
		return nil, err
	}
	var owners []ids.UUID
	var lines []dealLineRow
	for rows.Next() {
		var owner ids.UUID
		var line dealLineRow
		targets := append([]any{&owner}, line.scanTargets()...)
		if err := rows.Scan(targets...); err != nil {
			rows.Close()
			return nil, err
		}
		owners = append(owners, owner)
		lines = append(lines, line)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	inputs, err := s.dealLineInputs(ctx, tx, lines)
	if err != nil {
		return nil, err
	}
	for index, input := range inputs {
		out[owners[index]] = append(out[owners[index]], input)
	}
	return out, nil
}

func revenueOutsideWindow(deal revenueDeal, lines []DealLineInput, from time.Time, count int) bool {
	if deal.StartWithheld {
		return false
	}
	start := deal.Start
	if start == nil && deal.Status == string(DealOpen) {
		start = deal.Close
	}
	if start == nil || len(lines) == 0 {
		return false
	}
	for _, line := range lines {
		if line.BillingModel == nil {
			return false
		}
		if *line.BillingModel == BillingRecurring && (line.IntervalMonths == nil || line.IntervalCount == nil) {
			return false
		}
		for index := range count {
			if lineBillsInMonth(line, monthIndex(from)+index-monthIndex(*start)) {
				return false
			}
		}
	}
	return true
}

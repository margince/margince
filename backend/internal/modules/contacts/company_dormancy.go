// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// A company's rung on the dormancy ladder, as the list's filter narrows by it
// and as each list row states it. Both read one window predicate, so a row
// never states a rung the filter would not put it on.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/dormancy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// dormancyClause narrows to the companies on one rung today, by the window the
// company page's reading agrees with (dormancy.Ladder.WindowOf).
func dormancyClause(rung string, ladder dormancy.Ladder, now time.Time, arg func(any) int) (string, error) {
	if !slices.Contains(dormancy.Rungs(), dormancy.Rung(rung)) {
		return "", httperr.Validation("dormancy", "not_a_known_value",
			"filter by new, active, cooling, dormant or stale, or leave the parameter off")
	}
	return dormancyWindowSQL(dormancy.Rung(rung), ladder, asOfSQL(now, arg)), nil
}

func asOfSQL(now time.Time, arg func(any) int) string {
	return fmt.Sprintf("$%d::timestamptz", arg(now))
}

// dormancyWindowSQL holds a `company` row on rung r at asOf. A date-only last
// activity sits in the window from the start of its own date, as the company
// page's reading counts it. The loosened window on the stored column is the
// indexed range; the precision is read only for the rows in it.
func dormancyWindowSQL(r dormancy.Rung, ladder dormancy.Ladder, asOf string) string {
	window := ladder.WindowOf(r)
	lastActivity := occurredday.StartAtSQL("company.last_activity_at",
		"(CASE WHEN "+LastActivityDaySQL("company")+" THEN 'day' ELSE 'instant' END)")
	return window.Loosened().SQL("company.last_activity_at", "company.created_at", asOf) + " AND " +
		window.SQL(lastActivity, "company.created_at", asOf)
}

// attachCompanyDormancy states each listed company's rung today. The rows are
// the page the caller's scope already answered, so this reads no other row.
func attachCompanyDormancy(
	ctx context.Context, tx pgx.Tx, companies []crmcontracts.Company, ladder dormancy.Ladder, now time.Time,
) error {
	if len(companies) == 0 {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	asOf := asOfSQL(now, arg)
	var rung strings.Builder
	rung.WriteString("CASE")
	for _, r := range dormancy.Rungs() {
		fmt.Fprintf(&rung, " WHEN %s THEN $%d::text", dormancyWindowSQL(r, ladder, asOf), arg(string(r)))
	}
	rung.WriteString(" END")
	listed := make([]ids.UUID, len(companies))
	at := make(map[ids.UUID]int, len(companies))
	for i, c := range companies {
		listed[i] = ids.UUID(c.Id)
		at[listed[i]] = i
	}
	query := fmt.Sprintf(`SELECT company.id, %s FROM company WHERE company.id = ANY($%d)`, rung.String(), arg(listed))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("read the companies' dormancy rungs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var read *string
		if err := rows.Scan(&id, &read); err != nil {
			return fmt.Errorf("scan a company's dormancy rung: %w", err)
		}
		if read != nil {
			stated := crmcontracts.DormancyRung(*read)
			companies[at[id]].Dormancy = &stated
		}
	}
	return rows.Err()
}

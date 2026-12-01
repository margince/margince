// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import "fmt"

// BoundActivityPage answers the from item and the where clause that hold one
// page of activity, named by an id array. Per-row work added after it, such as
// the content decision, then runs only for the page.
//
// The ids are an array because a row-scope clause inflates the cost of a join
// back to activity. A hash join over the whole table then looks as cheap as the
// keyed lookup. The subquery names only the id (gates/runtimeddlwholerow).
func BoundActivityPage(source, where, orderBy string, limit int) (from, bound string) {
	return "activity a", "a.id = ANY (ARRAY(SELECT a.id FROM " + source + " WHERE " + where + orderBy +
		fmt.Sprintf(" LIMIT %d", limit) + "))"
}

// ActivityContentFrom evaluates a content decision once for each source row.
// Callers must bound paged sources first; this fence must not precede their limit.
func ActivityContentFrom(from, content string) (string, string) {
	switch content {
	case sqlTrue, scopeUnbounded, SeatCopyReadable:
		return from, content
	default:
		return from + " CROSS JOIN LATERAL (SELECT (" + content +
			") AS available OFFSET 0) content_decision", "content_decision.available"
	}
}

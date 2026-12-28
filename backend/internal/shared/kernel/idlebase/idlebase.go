// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package idlebase is the one spelling of "when did this record last show a
// sign of life".
//
// Held by: TestTheIdleBaseIsSpelledOnce (backend/gates/oneidlebase_test.go)
//
// Deal, project, company and contact all carry the same pair: a
// last_activity_at maintained from the timeline, and the created_at that is
// always there. Every surface that measures silence — the stalled-deal rule,
// the gone-quiet project report, an account's coverage view, the ranked
// what's-slipping set, the deal board's age — falls back from the first to the
// second.
//
// The fallback is not a formatting detail. Reading an untouched record as "no
// data" would hide exactly the records every one of those surfaces exists to
// find: the ones nobody has spoken to since the day they were written down.
// And its column ORDER is invisible: created_at is never null, so a fallback
// written the other way round silently answers "created" for everything while
// reading, to a contact, like the same rule.
//
// So both spellings live here together — the Go one a caller applies to
// scanned values, the SQL one a caller embeds in an ORDER BY, a WHERE or a
// projection. The frontend's copy is a declared mirror of SQL's column order,
// held by TestTheDealBoardMeasuresIdleTheWayTheServerDoes
// (backend/gates/frontendidlebase_test.go).
//
// Stdlib-only and in kernel because the callers are three different modules
// plus two compose subpackages, and a module never imports a sibling
// (ADR-0054). Putting it in deals, the first module that needed it, would have
// left projects reaching across that line.
package idlebase

import (
	"fmt"
	"time"
)

// Since is the idle base of one record: its newest recorded activity when
// there is one, else the instant it was created.
func Since(createdAt time.Time, lastActivityAt *time.Time) time.Time {
	if lastActivityAt != nil {
		return *lastActivityAt
	}
	return createdAt
}

// SinceTouched is Since, or a later touch the record's own clock does not
// hold, such as a deal's mail with one of its seats.
func SinceTouched(createdAt time.Time, lastActivityAt, touched *time.Time) time.Time {
	since := Since(createdAt, lastActivityAt)
	if touched != nil && touched.After(since) {
		return *touched
	}
	return since
}

// SQL is the same fallback as an SQL expression over the query's table alias.
//
// alias is the bare alias a caller gave the row's table, "" for an unaliased
// query — the dot is added here, so no caller has to remember whether it
// belongs. A query that JOINs a second table carrying either column MUST name
// an alias: unqualified, the reference is ambiguous SQL rather than merely
// pointing at the wrong row.
func SQL(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return fmt.Sprintf("coalesce(%[1]slast_activity_at, %[1]screated_at)", prefix)
}

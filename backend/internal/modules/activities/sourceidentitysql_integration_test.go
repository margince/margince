// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"
)

// The reopen rule reads the seat out of a stamp in SQL, the close rule in Go.
// Where the two read one stamp differently, a mail closes a task that the
// reopen then does not count as answered.
func TestTheSQLAndGoReadersNameOneSeatForEveryStamp(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	const seat = "01a0a203-b6ab-70b2-988b-b103e09fb822"
	for _, stamp := range []string{
		"human:" + seat, "connector:gmail:" + seat, "connector:imap:work:" + seat,
		"human: " + seat + " ", "connector:gmail:\t" + seat,
		"human:\u00a0" + seat, "connector:gmail:" + seat + "\u202f", "human:\u2007" + seat + "\u3000", "human:\u0085" + seat,
		"system", "connector:gmail", "human:", "human:not-a-seat", "human:x:" + seat, "", seat,
	} {
		var fromSQL *string
		if err := e.owner.QueryRow(context.Background(), `SELECT `+actingHumanSQL("$1::text"), stamp).Scan(&fromSQL); err != nil {
			t.Fatal(err)
		}
		got := ""
		if fromSQL != nil {
			got = *fromSQL
		}
		if want := actingHumanOf(stamp); got != want {
			t.Errorf("stamp %q: SQL reads %q, Go reads %q", stamp, got, want)
		}
	}
}

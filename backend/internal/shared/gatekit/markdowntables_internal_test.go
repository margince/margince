// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gatekit

import "testing"

func TestUnevenTableRowFindsARowMissingCells(t *testing.T) {
	whole := "| a | b |\n|---|---|\n| 1 | 2 |\n\nprose\n\n| c |\n|---|\n| 3 |\n"
	if row := unevenTableRow(whole); row != "" {
		t.Fatalf("a page whose rows all match was flagged at %q", row)
	}
	if row := unevenTableRow("| a | b |\n|---|---|\n| 1 |\n"); row != "| 1 |" {
		t.Fatalf("a row one cell short was not found: %q", row)
	}
	if row := unevenTableRow("| a |\n|---|\n| 1 | 2 |\n"); row != "| 1 | 2 |" {
		t.Fatalf("a row one cell long was not found: %q", row)
	}
}

func TestWholeTablesPassesAWholePageThrough(t *testing.T) {
	page := []byte("| a |\n|---|\n| 1 |\n")
	if got := WholeTables(t, page); string(got) != string(page) {
		t.Fatalf("WholeTables changed the page to %q", got)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gatekit

import (
	"strings"
	"testing"
)

// WholeTables fails t when a Markdown table row in page has more or fewer cells
// than its table's header. Such a row shifts every later cell under the wrong
// heading. It returns page, so a generator's output passes through it.
func WholeTables(t testing.TB, page []byte) []byte {
	t.Helper()
	if row := unevenTableRow(string(page)); row != "" {
		t.Fatalf("a table row's cells do not match its header: %s", row)
	}
	return page
}

func unevenTableRow(page string) string {
	header := -1
	for line := range strings.SplitSeq(page, "\n") {
		if !strings.HasPrefix(line, "|") {
			header = -1
			continue
		}
		cells := strings.Count(line, "|") - 1
		if header < 0 {
			header = cells
		} else if cells != header {
			return line
		}
	}
	return ""
}

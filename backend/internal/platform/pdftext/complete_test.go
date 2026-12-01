// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pdftext

import (
	"bytes"
	"testing"

	"github.com/go-pdf/fpdf"
)

// twoPages builds a PDF whose first and second pages each state one line.
func twoPages(t *testing.T, first, second string) []byte {
	t.Helper()
	doc := fpdf.New("P", "mm", "A4", "")
	doc.SetFont("Helvetica", "", 12)
	for _, line := range []string{first, second} {
		doc.AddPage()
		doc.Cell(0, 8, line)
	}
	var out bytes.Buffer
	if err := doc.Output(&out); err != nil {
		t.Fatalf("building the fixture PDF: %v", err)
	}
	return out.Bytes()
}

// A reading that stops before the last page is incomplete, whatever its text
// normalises to. A whole read then cannot pass with pages it never saw.
func TestAReadingThatStopsBeforeTheLastPageSaysSo(t *testing.T) {
	reader := New()
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Errorf("closing the PDF engine: %v", err)
		}
	})
	raw := twoPages(t, "Supply Agreement between the parties", "Total: EUR 14,875.00")

	if _, complete, err := reader.readCounted(t.Context(), raw, 10); err != nil || complete {
		t.Errorf("a bound inside page one must stop the reading incomplete, got complete=%v, %v", complete, err)
	}
	if _, complete, err := reader.readCounted(t.Context(), raw, 100_000); err != nil || !complete {
		t.Errorf("a bound past both pages must read them all, got complete=%v, %v", complete, err)
	}
}

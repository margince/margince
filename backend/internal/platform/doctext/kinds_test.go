// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package doctext

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/pkg/extension"
)

// Capture stores the type extension.SniffContentType reports. Every office
// format must sniff to a type that either names it or lets its extension decide.
func TestEveryOfficeFormatSniffsToATypeItsExtensionCanAnswerFor(t *testing.T) {
	ole := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 504)...)
	formats := map[string][]byte{
		"a workbook":        fixture(t, "costplus.xlsx"),
		"a letter":          fixture(t, "letter.docx"),
		"a legacy document": ole,
		"rich text":         []byte(`{\rtf1\ansi Angebot}`),
		"a PDF":             []byte("%PDF-1.7\n"),
	}
	for name, raw := range formats {
		sniffed := extension.SniffContentType(raw)
		if !slices.Contains(OfficeTypes, sniffed) && !slices.Contains(SniffedOfficeTypes, sniffed) {
			t.Errorf("%s sniffs as %q, which neither OfficeTypes nor SniffedOfficeTypes holds", name, sniffed)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"bytes"
	"testing"
)

func TestAnUploadNeverKeepsAnUnlistedExtensionLast(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ typed, declared, stored string }{
		{"invoice.hta", "text/plain", "invoice.hta.txt"},
		{"run.BAT", "text/csv", "run.BAT.csv"},
		{"invoice.hta.", "text/plain", "invoice.hta..txt"},
		{"quote.pdf", "application/pdf", "quote.pdf"},
		{"Scan.JPEG", "image/jpeg", "Scan.JPEG"},
		{"notes", "text/plain", "notes"},
	} {
		content := []byte("plain words")
		switch tc.declared {
		case "application/pdf":
			content = []byte("%PDF-1.7 x")
		case "image/jpeg":
			content = []byte("\xff\xd8\xff\xe0 x")
		}
		got, err := acceptUploadedFile(AttachmentInput{Filename: tc.typed, ContentType: tc.declared, Content: bytes.NewReader(content)})
		if err != nil || got.Filename != tc.stored {
			t.Errorf("%q declared %q is stored as (%q, %v), want %q", tc.typed, tc.declared, got.Filename, err, tc.stored)
		}
	}
}

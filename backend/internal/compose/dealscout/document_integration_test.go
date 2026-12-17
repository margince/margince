// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dealscout_test

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealscout"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/database"
)

// Capture stores the type it sniffed from the bytes, so a docx arrives as a
// zip and a legacy doc as an octet stream. Its extension then says what it is.
func TestAnOfficeFileStoredUnderItsSniffedTypeIsReadByItsExtension(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	cases := []struct {
		filename, contentType string
		want                  bool
	}{
		{"Proposal.docx", "application/zip", true},
		{"Angebot_2026.xlsx", "application/zip", true},
		{"Angebot.doc", "application/octet-stream", true},
		{"Angebot.rtf", "text/plain", true},

		{"Angebot.zip", "application/zip", false},
		{"Angebot.exe", "application/octet-stream", false},
		{"Angebot.txt", "text/plain", false},
		{"Invoice_offer.docx", "application/zip", false},
	}
	for _, c := range cases {
		args := []any{c.filename, c.contentType}
		matcher := dealscout.OfferDocumentSQL("$1::text", "$2::text", func(v any) int { args = append(args, v); return len(args) })
		var got bool
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			return tx.QueryRow(e.Admin(), `SELECT `+matcher, args...).Scan(&got)
		}); err != nil {
			t.Fatalf("matching %q: %v", c.filename, err)
		}
		if got != c.want {
			t.Errorf("%q (%q) reads as an offer: %v, want %v", c.filename, c.contentType, got, c.want)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pdftext_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"

	"github.com/margince/margince/backend/internal/platform/pdftext"
)

func TestReadWholeReturnsAllTheTextOfADocumentThatFits(t *testing.T) {
	raw := invoicePDF(t, "Order Confirmation", "Contract value: EUR 148,500.00")

	text, err := reader.ReadWhole(t.Context(), raw, generous)
	if err != nil {
		t.Fatalf("reading a PDF that fits: %v", err)
	}
	if !strings.Contains(text, "EUR 148,500.00") {
		t.Errorf("the text does not state the contract value; got %q", text)
	}
}

func TestReadWholeRefusesADocumentLongerThanTheBound(t *testing.T) {
	raw := invoicePDF(t, "Order Confirmation", "Contract value: EUR 148,500.00")

	_, err := reader.ReadWhole(t.Context(), raw, 10)
	var tooLong *pdftext.TooLongError
	if !errors.As(err, &tooLong) {
		t.Fatalf("a document past the bound must be refused as too long, got %v", err)
	}
	if tooLong.Max != 10 {
		t.Errorf("the error names a bound of %d; want 10", tooLong.Max)
	}
	if !strings.Contains(tooLong.Error(), "10 characters") {
		t.Errorf("the error must name the bound, got %q", tooLong.Error())
	}
}

func TestReadWholeNamesAPDFWithNoTextLayer(t *testing.T) {
	doc := fpdf.New("P", "mm", "A4", "")
	doc.AddPage()
	doc.Rect(20, 20, 80, 40, "F")
	var out strings.Builder
	if err := doc.Output(&out); err != nil {
		t.Fatalf("building the fixture PDF: %v", err)
	}

	_, err := reader.ReadWhole(t.Context(), []byte(out.String()), generous)
	if !errors.Is(err, pdftext.ErrNoTextLayer) {
		t.Fatalf("a page of shapes and no text must read as ErrNoTextLayer, got %v", err)
	}
}

func TestAPDFIsSentAsTextOnlyToABindingThatDoesNotCarryOne(t *testing.T) {
	cases := []struct {
		name      string
		carried   []string
		mediaType string
		want      bool
	}{
		{"a text-only binding", nil, pdftext.MediaType, true},
		{"an images-only binding", []string{"image/*"}, pdftext.MediaType, true},
		{"a binding that carries PDFs", []string{"image/png", pdftext.MediaType}, pdftext.MediaType, false},
		{"an image is never a PDF's text", nil, "image/png", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pdftext.SentAsText(tc.carried, tc.mediaType); got != tc.want {
				t.Errorf("SentAsText(%v, %q) = %v, want %v", tc.carried, tc.mediaType, got, tc.want)
			}
		})
	}
}

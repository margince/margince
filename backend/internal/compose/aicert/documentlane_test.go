// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// invoicePDF builds a one-page PDF whose text layer states lines.
func invoicePDF(t *testing.T, lines ...string) []byte {
	t.Helper()
	doc := fpdf.New("P", "mm", "A4", "")
	doc.AddPage()
	doc.SetFont("Helvetica", "", 12)
	for _, line := range lines {
		doc.Cell(0, 8, line)
		doc.Ln(8)
	}
	var out bytes.Buffer
	if err := doc.Output(&out); err != nil {
		t.Fatalf("building the fixture PDF: %v", err)
	}
	return out.Bytes()
}

// bindingUnderTest says what it carries, as a certification candidate does, and
// keeps the request it was sent.
type bindingUnderTest struct {
	carried []string
	got     *model.Request
}

func (b *bindingUnderTest) AttachmentMIMEs() []string { return b.carried }

func (b *bindingUnderTest) Complete(_ context.Context, req model.Request) (model.Response, error) {
	b.got = &req
	return model.Response{Text: `{"fields":[]}`}, nil
}

// silentBinding cannot say what it carries, as a replay of an older journal cannot.
type silentBinding struct{ got *model.Request }

func (b *silentBinding) Complete(_ context.Context, req model.Request) (model.Response, error) {
	b.got = &req
	return model.Response{Text: `{"fields":[]}`}, nil
}

// preparedPDFCase prepares the shipped document_extract/fields case, found
// through the task census the runner uses, over one PDF.
func preparedPDFCase(t *testing.T, raw []byte) aitasks.PreparedCase {
	t.Helper()
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	factory, ok := census.CaseFor(ai.TaskDocumentExtract, "fields")
	if !ok {
		t.Fatal("the census binds no case to document_extract/fields")
	}
	fixture, err := json.Marshal(map[string]any{"mime": "application/pdf", "bytes": raw, "filename": "agreement.pdf"})
	if err != nil {
		t.Fatalf("encoding the fixture: %v", err)
	}
	prepared, err := factory.Prepare(fixture, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	return prepared
}

func TestACertifiedPDFReachesABindingThatCannotCarryOneAsItsText(t *testing.T) {
	binding := &bindingUnderTest{carried: []string{"image/*"}}
	prepared := preparedPDFCase(t, invoicePDF(t, "Supply Agreement", "Total: EUR 14,875.00"))

	if _, err := prepared.Run(t.Context(), binding); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if binding.got == nil || len(binding.got.Attachments) != 0 {
		t.Fatalf("a binding with no PDF carriage must be sent no file, got %+v", binding.got)
	}
	ask := binding.got.Messages[0].Content
	if !strings.Contains(ask, "EUR 14,875.00") || !strings.Contains(ask, "extracted by this system") {
		t.Errorf("the case must send the text the engine sends, got %q", ask)
	}
	if got := prepared.Evaluate(aitasks.Trace{Output: `{"fields":[]}`}); got.Result != aitasks.OutcomeInvalid {
		t.Errorf("a reply naming no field is invalid against the text the case sent, got %v", got.Result)
	}
}

func TestACertifiedPDFStaysAFileWhereTheBindingTakesOneOrCannotSay(t *testing.T) {
	cases := map[string]func() (aitasks.Completer, func() *model.Request){
		"carries PDFs": func() (aitasks.Completer, func() *model.Request) {
			b := &bindingUnderTest{carried: []string{"application/pdf"}}
			return b, func() *model.Request { return b.got }
		},
		"cannot say": func() (aitasks.Completer, func() *model.Request) {
			b := &silentBinding{}
			return b, func() *model.Request { return b.got }
		},
	}
	for name, binding := range cases {
		t.Run(name, func(t *testing.T) {
			completer, sent := binding()
			raw := invoicePDF(t, "Supply Agreement")
			if _, err := preparedPDFCase(t, raw).Run(t.Context(), completer); err != nil {
				t.Fatalf("Run: %v", err)
			}
			got := sent()
			if got == nil || len(got.Attachments) != 1 || !bytes.Equal(got.Attachments[0].Bytes, raw) {
				t.Fatalf("the fixture's file must be sent as itself, got %+v", got)
			}
			if got.Subjects != nil && len(got.Subjects.Activities) > 0 {
				t.Errorf("a fixture hangs on no record, so it must name no activity, got %+v", got.Subjects.Activities)
			}
		})
	}
}

func TestACertifiedScanIsRefusedBeforeABindingThatCannotCarryIt(t *testing.T) {
	scan := fpdf.New("P", "mm", "A4", "")
	scan.AddPage()
	scan.Rect(20, 20, 80, 40, "F")
	var raw bytes.Buffer
	if err := scan.Output(&raw); err != nil {
		t.Fatalf("building the scan: %v", err)
	}
	binding := &bindingUnderTest{}

	_, err := preparedPDFCase(t, raw.Bytes()).Run(t.Context(), binding)
	if err == nil || !strings.Contains(err.Error(), "holds no text") {
		t.Fatalf("a scan must be refused with the engine's own reason, got %v", err)
	}
	if binding.got != nil {
		t.Errorf("a refused case reached the binding")
	}
}

func TestALongCertifiedPDFIsRefusedNamingTheBoundAndNoLength(t *testing.T) {
	line := strings.Repeat("Delivery terms apply to every pallet. ", 3)
	raw := invoicePDF(t, slices.Repeat([]string{line}, 60_000/len(line)+2)...)

	_, err := preparedPDFCase(t, raw).Run(t.Context(), &bindingUnderTest{})
	if !errors.Is(err, aitasks.ErrNotGiven) || !strings.Contains(err.Error(), "60000") || strings.Contains(err.Error(), "60001") {
		t.Fatalf("a PDF past the bound must be refused naming the bound and no counted length, got %v", err)
	}
}

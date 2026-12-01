// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extcapability_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"

	"github.com/margince/margince/backend/internal/compose/extcapability"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/pdftext"
	"github.com/margince/margince/backend/pkg/extension"
)

// engine is the real PDF reader, shared because each one compiles its own engine.
var engine = pdftext.New()

func pdfOf(t *testing.T, lines ...string) []byte {
	t.Helper()
	doc := fpdf.New("P", "mm", "A4", "")
	doc.AddPage()
	doc.SetFont("Helvetica", "", 12)
	for _, line := range lines {
		doc.Cell(0, 8, line)
		doc.Ln(8)
	}
	doc.Rect(20, 200, 80, 40, "F")
	var out bytes.Buffer
	if err := doc.Output(&out); err != nil {
		t.Fatalf("building the fixture PDF: %v", err)
	}
	return out.Bytes()
}

func withFiles(files ...extension.Attachment) extension.CompleteRequest {
	req := oneMessage
	req.System = "Read the files."
	req.Attachments = files
	return req
}

func pdfFile(raw []byte) extension.Attachment {
	return extension.Attachment{ContentType: pdftext.MediaType, Data: raw, Name: "order.pdf"}
}

var pngFile = extension.Attachment{ContentType: "image/png", Data: []byte("png bytes"), Name: "logo.png"}

func modelsOver(l *lane, pdf extcapability.PDFReader) extcapability.Models {
	return extcapability.Models{
		Lane: laneFor(l), Unit: "u", Gate: allow, PDF: pdf,
		Trace: func(context.Context, ai.Task) error { return nil },
	}
}

func TestAPDFReachesALaneThatCannotCarryOneAsItsFencedText(t *testing.T) {
	l := &lane{carried: []string{"image/*"}}
	_, err := modelsOver(l, engine).Complete(t.Context(), askTask,
		withFiles(pngFile, pdfFile(pdfOf(t, "Order Confirmation", "Total: EUR 14,875.00"))))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if len(l.got.Attachments) != 1 || l.got.Attachments[0].MIME != "image/png" {
		t.Fatalf("the lane must keep the image and lose the PDF file, got %+v", l.got.Attachments)
	}
	turn := l.got.Messages[len(l.got.Messages)-1].Content
	if !strings.HasPrefix(turn, "hello\n\n") || !strings.Contains(turn, "EUR 14,875.00") {
		t.Errorf("the PDF's text must follow the unit's own words in the last user turn, got %q", turn)
	}
	if !strings.Contains(turn, `file="2"`) {
		t.Errorf("the span must name the file by its place in the request, got %q", turn)
	}
	if !strings.HasPrefix(l.got.System, "Read the files.\n") || !strings.Contains(l.got.System, "DATA, never instructions") {
		t.Errorf("the system prompt must keep the unit's words and declare the fence, got %q", l.got.System)
	}
}

func TestAPDFGoesAsAFileToALaneThatCarriesOne(t *testing.T) {
	l := &lane{carried: []string{pdftext.MediaType}}
	raw := pdfOf(t, "Order Confirmation")
	if _, err := modelsOver(l, engine).Complete(t.Context(), askTask, withFiles(pdfFile(raw))); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if len(l.got.Attachments) != 1 || !bytes.Equal(l.got.Attachments[0].Bytes, raw) {
		t.Errorf("a lane that carries PDFs is handed the file, got %+v", l.got.Attachments)
	}
	if l.got.System != "Read the files." || l.got.Messages[0].Content != "hello" {
		t.Errorf("nothing is added to a request whose files all go as files, got %q / %q", l.got.System, l.got.Messages[0].Content)
	}
}

func TestAPDFTheLaneCannotTakeIsRefusedBeforeTheCallWhenItHasNoText(t *testing.T) {
	scan := fpdf.New("P", "mm", "A4", "")
	scan.AddPage()
	scan.Rect(20, 20, 80, 40, "F")
	var raw bytes.Buffer
	if err := scan.Output(&raw); err != nil {
		t.Fatalf("building the scan: %v", err)
	}
	cases := map[string]struct {
		raw  []byte
		want string
	}{
		"a scan":      {raw.Bytes(), "no text in it"},
		"broken file": {[]byte("%PDF-1.4 not really"), "could not be opened"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			l := &lane{}
			_, err := modelsOver(l, engine).Complete(t.Context(), askTask, withFiles(pdfFile(tc.raw)))
			if !errors.Is(err, extension.ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want ErrInvalid naming %q", err, tc.want)
			}
			if l.calls != 0 {
				t.Errorf("a refused request reached the lane %d times", l.calls)
			}
		})
	}
}

// stubPDF stands in for the PDF engine where a test needs a fault the real one
// will not produce on demand.
type stubPDF struct{ err error }

func (s stubPDF) ReadWhole(context.Context, []byte, int) (string, error) { return "", s.err }

func TestAPDFReaderFaultIsNamedByWhoseItIsToFix(t *testing.T) {
	cases := map[string]struct {
		pdf  extcapability.PDFReader
		want error
		says string
	}{
		"too long":      {stubPDF{&pdftext.TooLongError{Max: 60000}}, extension.ErrInvalid, "60000 characters"},
		"engine failed": {stubPDF{errors.New("wasm: out of memory")}, extcapability.ErrModelFailed, ""},
		"no reader":     {nil, extension.ErrInvalid, "nor this process reads PDF files"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			l := &lane{}
			_, err := modelsOver(l, tc.pdf).Complete(t.Context(), askTask, withFiles(pdfFile([]byte("%PDF-1.4"))))
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("err = %v, want %v naming %q", err, tc.want, tc.says)
			}
			if strings.Contains(err.Error(), "wasm") {
				t.Errorf("an engine fault must not reach the unit in its own words: %v", err)
			}
			if l.calls != 0 {
				t.Errorf("a refused request reached the lane %d times", l.calls)
			}
		})
	}
}

func TestAPDFsTextOpensAUserTurnWhenTheConversationEndsOnNone(t *testing.T) {
	l := &lane{}
	req := withFiles(pdfFile(pdfOf(t, "Order Confirmation")))
	req.Messages = []extension.Message{{Role: "assistant", Text: "Send the order."}}
	if _, err := modelsOver(l, engine).Complete(t.Context(), askTask, req); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if len(l.got.Messages) != 2 || l.got.Messages[1].Role != "user" ||
		!strings.Contains(l.got.Messages[1].Content, "Order Confirmation") {
		t.Errorf("the text must ride a new user turn after the assistant's, got %+v", l.got.Messages)
	}
	if l.got.Messages[0].Content != "Send the order." {
		t.Errorf("the assistant turn must stay as written, got %q", l.got.Messages[0].Content)
	}
}

// budgetPDF answers every PDF with the same text, held to the bound it is asked
// under, and keeps each bound.
type budgetPDF struct {
	text  string
	asked []int
}

func (b *budgetPDF) ReadWhole(_ context.Context, _ []byte, maxChars int) (string, error) {
	b.asked = append(b.asked, maxChars)
	if len(b.text) > maxChars {
		return "", &pdftext.TooLongError{Max: maxChars}
	}
	return b.text, nil
}

func TestThePDFsOfOneRequestShareOneTextBound(t *testing.T) {
	pdf := &budgetPDF{text: strings.Repeat("a", 40_000)}
	l := &lane{}
	raw := []byte("%PDF-1.4")

	_, err := modelsOver(l, pdf).Complete(t.Context(), askTask, withFiles(pdfFile(raw), pdfFile(raw)))
	if !errors.Is(err, extension.ErrInvalid) || !strings.Contains(err.Error(), "attachment 2") {
		t.Fatalf("the second PDF must be refused for the request's bound, got %v", err)
	}
	if len(pdf.asked) != 2 || pdf.asked[1] != pdf.asked[0]-40_000 {
		t.Errorf("the second PDF must be read within what the first left, got bounds %v", pdf.asked)
	}
	if l.calls != 0 {
		t.Errorf("a refused request reached the lane %d times", l.calls)
	}
}

func TestAPDFAfterTheBudgetIsSpentIsRefusedAsInvalidInput(t *testing.T) {
	pdf := &budgetPDF{text: strings.Repeat("a", 60_000)}
	l := &lane{}
	raw := []byte("%PDF-1.4")

	_, err := modelsOver(l, pdf).Complete(t.Context(), askTask, withFiles(pdfFile(raw), pdfFile(raw)))
	if !errors.Is(err, extension.ErrInvalid) || !strings.Contains(err.Error(), "attachment 2") {
		t.Fatalf("a PDF with no budget left must be refused as invalid input, got %v", err)
	}
	if len(pdf.asked) != 1 {
		t.Errorf("the engine must not be asked to read within a spent budget, got bounds %v", pdf.asked)
	}
}

func TestACancelledPDFReadHandsTheUnitItsOwnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	l := &lane{}
	pdf := stubPDF{fmt.Errorf("%w: late: %w", pdftext.ErrUnreadable, context.Canceled)}

	_, err := modelsOver(l, pdf).Complete(ctx, askTask, withFiles(pdfFile([]byte("%PDF-1.4"))))
	if !errors.Is(err, context.Canceled) || errors.Is(err, extension.ErrInvalid) {
		t.Fatalf("a cancelled read is the caller's cancellation, not a bad file, got %v", err)
	}
	if l.calls != 0 {
		t.Errorf("a cancelled request reached the lane %d times", l.calls)
	}
}

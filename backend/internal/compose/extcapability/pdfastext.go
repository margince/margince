// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extcapability

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/pdftext"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/pkg/extension"
)

// errPDFEngine is a PDF the engine failed on for a reason the unit cannot fix.
// It is logged and never shown to the unit, which sees ErrModelFailed.
var errPDFEngine = errors.New("extcapability: the PDF engine failed")

// PDFReader reads the text a PDF carries, for a lane that cannot be handed the file.
type PDFReader interface {
	ReadWhole(ctx context.Context, raw []byte, maxChars int) (string, error)
}

// maxPDFTextChars bounds the text the PDFs of one request add to it. It is the
// bound the document lane holds one reading to, asked of the same models.
const maxPDFTextChars = activities.MaxReadableTranscriptChars

// pdfTextIntro tells the model what the fenced spans are and what they lack.
const pdfTextIntro = "The model for this request cannot be given PDF files, so the text of each attached PDF " +
	"follows, read out of the file by this system. It carries the file's words and not its layout."

// withPDFsAsText hands a lane that cannot carry a PDF the text of each PDF in
// place of the file. The text is fenced as data at the end of the last user
// turn, where the file would have ridden. Every other attachment stays as it was.
//
//promptlang:exempt the added text is a fixed note and a PDF's own words; the unit's prompt decides the reply's language.
//promptvoice:exempt the added text describes the data handed over and speaks in no product voice.
func withPDFsAsText(ctx context.Context, pdf PDFReader, carried []string, req model.Request) (model.Request, error) {
	var kept []model.Attachment
	var spans []string
	fence := promptfence.New()
	budget := maxPDFTextChars
	for i, file := range req.Attachments {
		if !pdftext.SentAsText(carried, file.MIME) {
			kept = append(kept, file)
			continue
		}
		text, err := readPDFText(ctx, pdf, i+1, file.Bytes, budget)
		if err != nil {
			return model.Request{}, err
		}
		budget -= utf8.RuneCountInString(text)
		spans = append(spans, fence.WrapAttr("file", strconv.Itoa(i+1), text))
	}
	if len(spans) == 0 {
		return req, nil
	}
	out := req
	out.Attachments = kept
	out.System = strings.TrimSpace(req.System + "\n" + fence.Rule("file"))
	out.Messages = appendToLastUserTurn(req.Messages, pdfTextIntro+"\n"+strings.Join(spans, "\n"))
	return out, nil
}

// readPDFText reads one PDF within what is left of the request's text budget,
// naming it by its place in the request. A file the unit can replace is
// ErrInvalid; an engine that cannot start is not the unit's to fix.
func readPDFText(ctx context.Context, pdf PDFReader, position int, raw []byte, budget int) (string, error) {
	if pdf == nil {
		return "", fmt.Errorf("%w: attachment %d is a PDF, and neither the model for this tier nor this process reads PDF files",
			extension.ErrInvalid, position)
	}
	if budget <= 0 {
		return "", errPastTextBound(position)
	}
	text, err := pdf.ReadWhole(ctx, raw, budget)
	var tooLong *pdftext.TooLongError
	switch {
	case err == nil:
		return text, nil
	case errors.Is(err, pdftext.ErrNoTextLayer):
		return "", fmt.Errorf("%w: attachment %d is a PDF with no text in it, such as a scan, and the model for this tier "+
			"cannot read PDF files; send its pages as images or ask for another tier", extension.ErrInvalid, position)
	case errors.As(err, &tooLong):
		return "", errPastTextBound(position)
	case pdftext.FileRejected(err):
		return "", fmt.Errorf("%w: attachment %d could not be opened as a PDF", extension.ErrInvalid, position)
	case ctx.Err() != nil:
		return "", ctx.Err()
	}
	return "", fmt.Errorf("%w: attachment %d: %w", errPDFEngine, position, err)
}

// appendToLastUserTurn adds text to the last user turn, or opens one when the
// conversation ends on none, as the adapters do for an attachment.
func appendToLastUserTurn(messages []model.Message, text string) []model.Message {
	out := append([]model.Message(nil), messages...)
	for i := len(out) - 1; i >= 0; i-- {
		if out[i].Role == roleUser {
			out[i].Content += "\n\n" + text
			return out
		}
	}
	return append(out, model.Message{Role: roleUser, Content: text})
}

// errPastTextBound refuses the PDF at position for the request's text bound. It
// serves a PDF that overflows the budget and one that arrives once it is spent.
func errPastTextBound(position int) error {
	return fmt.Errorf("%w: attachment %d brings the text of this request's PDFs past %d characters, more than one request "+
		"gives the model for this tier", extension.ErrInvalid, position, maxPDFTextChars)
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pdftext

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// MediaType is the one media type this package reads.
const MediaType = "application/pdf"

// TooLongError is a PDF whose text runs past the Max characters one reading
// takes. The reading stops one rune past Max, so the whole length is not known.
type TooLongError struct {
	Max int
}

func (e *TooLongError) Error() string {
	return fmt.Sprintf("pdftext: the PDF's text runs past the %d characters one reading takes", e.Max)
}

// SentAsText reports whether a file reaches a binding as its text, not as
// itself. That holds for a PDF that nothing the binding carries takes. No two
// wires spell a PDF alike, so a binding that does not carry the file gets its words.
func SentAsText(carried []string, mediaType string) bool {
	return mediaType == MediaType && !model.CarriesMIME(carried, mediaType)
}

// FileRejected reports whether a reading failed because of the file itself. A
// read cut off by its context also carries ErrUnreadable. That is the caller's
// deadline, not the file's fault, so it is retried rather than reported as a bad file.
func FileRejected(err error) bool {
	return errors.Is(err, ErrUnreadable) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

// ReadWhole returns all the text of a PDF of at most maxChars runes, and refuses
// a longer one with a *TooLongError. A model handed the first pages of a
// contract as if they were the whole of it answers for pages it never saw.
func (r *Reader) ReadWhole(ctx context.Context, raw []byte, maxChars int) (string, error) {
	text, complete, err := r.readCounted(ctx, raw, maxChars)
	if err != nil {
		return "", err
	}
	if !complete || utf8.RuneCountInString(text) > maxChars {
		return "", &TooLongError{Max: maxChars}
	}
	return text, nil
}

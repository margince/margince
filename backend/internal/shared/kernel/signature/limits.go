// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package signature holds the field limits shared by saved and previewed sign-offs.
package signature

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// MaxHTMLRunes bounds stored markup and every preview draft, counted on the raw
// input: the size a mail client's signature editor produces, as Gmail caps it.
const MaxHTMLRunes = 10000

// MaxTemplateRunes bounds the template of a workspace or a legal entity.
const MaxTemplateRunes = values.TextDocumentCharacters

// MaxFieldRunes bounds the title and the phone a template fills in.
const MaxFieldRunes = 120

// ValidateHTML applies the saved-field limit to a draft as well.
func ValidateHTML(markup string) error {
	return ValidateField("html", markup, MaxHTMLRunes)
}

// ValidateField holds one field to its limit, counted without outer spaces.
func ValidateField(name, value string, limit int) error {
	if count := utf8.RuneCountInString(strings.TrimSpace(value)); count > limit {
		return &TooLongError{Field: name, Max: limit, Runes: count}
	}
	return nil
}

// TooLongError names the field and its character limit.
type TooLongError struct {
	Field      string
	Max, Runes int
}

func (e *TooLongError) Error() string {
	return fmt.Sprintf("a signature's %s is at most %d characters, this one is %d", e.Field, e.Max, e.Runes)
}

// FieldFault renders the same refusal on every transport.
func (e *TooLongError) FieldFault() (field, code, message string) {
	return e.Field, "too_long", e.Error()
}

// FieldMax is the limit the field was refused at.
func (e *TooLongError) FieldMax() int { return e.Max }

// PreviewImages draws a sanitized signature's https images for the app's own
// preview, whose page may not load a remote image. A send never asks it.
type PreviewImages interface {
	Inline(ctx context.Context, markup string) string
}

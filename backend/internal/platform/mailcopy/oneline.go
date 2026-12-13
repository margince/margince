// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import "strings"

// OneLine collapses line breaks and other control separators into single
// spaces, so a stored string cannot forge a line in a message.
//
// Every rendered string goes through it. Deal labels, stage names and a model's
// sentence are not checked for newlines where they are written. The body is the
// sender's to keep clean, because mailer.Send checks only the recipient and the
// subject.
func OneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, LineBreak), " ")
}

// LineBreak reports a rune some reader of plain text draws as a new line.
func LineBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == '\v' || r == '\f' ||
		r == '\u0085' || r == '\u2028' || r == '\u2029'
}

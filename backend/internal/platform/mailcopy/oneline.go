// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import "strings"

// OneLine collapses any run of line breaks and other control separators into
// single spaces, so a stored string cannot forge structure in a message.
//
// Every rendered string goes through it. A mail body is a line-oriented format,
// and a value that holds a newline can write a line that looks like ours, such
// as a fake count or a "From:" line. Deal labels, stage names and a model's own
// sentence are not checked for newlines where they are written.
//
// It lives here because the weekly retrospective and the morning brief both
// send mail. mailer.Send refuses line breaks in the recipient and the subject.
// The body is the sender's to keep clean.
func OneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, LineBreak), " ")
}

// LineBreak reports a rune some reader of plain text draws as a new line.
func LineBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == '\v' || r == '\f' ||
		r == '\u0085' || r == '\u2028' || r == '\u2029'
}

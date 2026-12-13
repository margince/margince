// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import "strings"

// OneLine collapses any run of line breaks and other control separators into
// single spaces, so a stored string cannot forge structure in a message.
//
// EVERY rendered string goes through this, not only the ones that look
// dangerous. A mail body is a line-oriented format a human reads as
// authoritative, so any value reaching it that can hold a newline can write a
// line that looks like ours — a fake count, a fake heading, a "From:" that
// reads as a header. Deal labels, stage names and a model's own sentence are
// each typed or generated somewhere that does not reject a newline, and asking
// every caller to remember is how one of them comes not to.
//
// Here rather than in one sender, because there are two now: the weekly
// retrospective and the morning brief. A second copy of this is a second thing
// to remember to fix.
//
// mailer.Send refuses line breaks in the recipient and the subject, which are
// the header fields. The body is the sender's to keep honest.
func OneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, LineBreak), " ")
}

// LineBreak reports a rune some reader of plain text draws as a new line.
func LineBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == '\v' || r == '\f' ||
		r == '\u0085' || r == '\u2028' || r == '\u2029'
}

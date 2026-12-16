// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// LinksIn lists each link the texts carry as a mail client opens it, in
// order: see LinkSpans. A bare host counts only with a path, so a company
// name such as "acme.com" is not a link.
func LinksIn(texts ...string) []string {
	var out []string
	for _, text := range texts {
		for _, span := range LinkSpans(text) {
			out = append(out, text[span[0]:span[1]])
		}
	}
	return out
}

// LinkSpans finds each link by LinkPattern, then widens it to the
// whole run of text without a space. A mail client opens that whole run, so
// the check compares it too.
func LinkSpans(text string) [][2]int {
	var out [][2]int
	for _, at := range LinkPattern.FindAllStringIndex(text, -1) {
		start, end := at[0], at[1]
		for start > 0 {
			r, size := utf8.DecodeLastRuneInString(text[:start])
			if unicode.IsSpace(r) {
				break
			}
			start -= size
		}
		for end < len(text) {
			r, size := utf8.DecodeRuneInString(text[end:])
			if unicode.IsSpace(r) {
				break
			}
			end += size
		}
		start, end = unwrapLink(text, start, end)
		if len(out) > 0 && out[len(out)-1] == [2]int{start, end} {
			continue
		}
		out = append(out, [2]int{start, end})
	}
	return out
}

// unwrapLink drops the marks prose puts around a link. Those are an opening
// bracket or quote with its partner, an unmatched closing bracket and a final
// sentence mark. Any other character stays, so a run that reads as another address
// is refused rather than shortened.
func unwrapLink(text string, start, end int) (int, int) {
	var opened []byte
	for start < end && strings.IndexByte(`(<["'`, text[start]) >= 0 {
		opened = append(opened, text[start])
		start++
	}
	for end > start {
		token, last := text[start:end], text[end-1]
		switch {
		case strings.IndexByte(".,;:!?", last) >= 0,
			last == ')' && strings.Count(token, "(") < strings.Count(token, ")"),
			last == ']' && strings.Count(token, "[") < strings.Count(token, "]"),
			last == '>' && bytes.IndexByte(opened, '<') >= 0,
			last == '"' && bytes.IndexByte(opened, '"') >= 0,
			last == '\'' && bytes.IndexByte(opened, '\'') >= 0:
			end--
		default:
			return start, end
		}
	}
	return start, end
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// LinksIn lists the links the texts carry as whole runs: see LinkSpans. An
// allowed list is built from these, so an address inside one is not allowed alone.
// A bare host counts only with a path, so "acme.com" is not a link.
func LinksIn(texts ...string) []string {
	var out []string
	for _, text := range texts {
		for _, span := range LinkSpans(text) {
			out = append(out, text[span[0]:span[1]])
		}
	}
	return out
}

// AddressesIn lists every address a reader of the text could open: each run,
// and each LinkPattern match inside a run. A checked text is read this way.
func AddressesIn(text string) []string {
	var out []string
	for _, run := range LinksIn(text) {
		out = append(out, run)
		for _, inner := range LinkPattern.FindAllString(run, -1) {
			if inner = TrimSpan(inner); inner != run {
				out = append(out, inner)
			}
		}
	}
	return out
}

// LinkSpans finds each link by LinkPattern and widens it to its whole run of
// text without a space, since a mail client opens that run.
func LinkSpans(text string) [][2]int {
	spans, _ := runSpans(text)
	return spans
}

// runSpans reads each run once, whatever the number of matches in it. It
// also returns how many bytes it read, so a test can bound the work.
func runSpans(text string) ([][2]int, int) {
	var out [][2]int
	read, runEnd := 0, 0
	for _, at := range LinkPattern.FindAllStringIndex(text, -1) {
		if at[0] < runEnd {
			continue
		}
		start, end := at[0], at[1]
		for start > runEnd {
			r, size := utf8.DecodeLastRuneInString(text[:start])
			if unicode.IsSpace(r) {
				break
			}
			start -= size
			read += size
		}
		for end < len(text) {
			r, size := utf8.DecodeRuneInString(text[end:])
			if unicode.IsSpace(r) {
				break
			}
			end += size
			read += size
		}
		runEnd = end
		from, to, unwrapped := unwrapLink(text[start:end])
		read += unwrapped
		out = append(out, [2]int{start + from, start + to})
	}
	return out, read
}

// unwrapLink drops the marks prose puts around a link. Those are an opening
// bracket or quote with its partner, an unmatched closing bracket and a final
// sentence mark. Any other character stays, so a run that reads as another
// address is refused rather than shortened. It counts the brackets once.
func unwrapLink(run string) (start, end, read int) {
	end = len(run)
	closers := map[rune]bool{}
	for start < end {
		r, size := utf8.DecodeRuneInString(run[start:])
		closer, quote := closerOf[r]
		if !quote && r != '(' && r != '[' {
			break
		}
		closers[closer] = quote
		start += size
	}
	body := run[start:end]
	read = 2 * len(body)
	unmatched := map[rune]int{
		')': strings.Count(body, ")") - strings.Count(body, "("),
		']': strings.Count(body, "]") - strings.Count(body, "["),
	}
	for end > start {
		r, size := utf8.DecodeLastRuneInString(run[start:end])
		switch {
		case strings.ContainsRune(".,;:!?…", r), closers[r]:
		case unmatched[r] > 0:
			unmatched[r]--
		default:
			return start, end, read
		}
		end -= size
		read += size
	}
	return start, end, read
}

// closerOf pairs each opening quote with the mark that closes it, the German
// and French forms included.
var closerOf = map[rune]rune{
	'<': '>', '"': '"', '\'': '\'', '“': '”', '‘': '’', '„': '“', '‚': '‘', '«': '»', '»': '«', '‹': '›', '›': '‹',
}

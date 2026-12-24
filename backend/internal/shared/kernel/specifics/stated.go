// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// EmailPattern and LinkPattern are the written forms of an email address and a
// link. A rewrite or a rendering must carry both over as written. A link keeps
// a balanced "(…)" in its path; an unbalanced ")" closes the sentence around it.
// A link ends at any Unicode space, as LinkSpans widens to the same boundary.
var (
	EmailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	LinkPattern  = regexp.MustCompile(`(?i)(?:(?:\bhttps?://|\bwww\.)` + linkTail + `+|\b(?:[a-z0-9-]+\.)+[a-z]{2,}(?::\d{1,5})?/` + linkTail + `*)`)
)

const linkTail = `(?:[^\s\x0B\x{85}\p{Z}<>"'()\]]|\([^\s\x0B\x{85}\p{Z}<>"'()\]]*\))`

// TrimSpan drops the sentence mark that LinkPattern takes after a link, so
// "see https://example.com/a!" and "see https://example.com/a." hold one link.
func TrimSpan(span string) string { return strings.TrimRight(span, ".,;:!?") }

// QuantityPrefix starts the key of a vague amount such as "a few" or "ein paar".
const QuantityPrefix = "qty:"

// Stated returns every fact a composed (NFC) text states in the given language. That is what
// In returns, plus every figure and spelled-out count, email address,
// link, relative day ("tomorrow", "next week") and time of day ("noon").
//
// A figure in digits and the same figure spelled out share one key, so
// "eleven days" and "11 days" are one fact. A vague amount such as "a few"
// has a QuantityPrefix key.
func Stated(text string, lang textlang.Lang) []Specific {
	var found []Specific
	rest := text
	for _, kind := range []struct {
		pattern *regexp.Regexp
		prefix  string
	}{{LinkPattern, "url:"}, {EmailPattern, "email:"}} {
		for _, span := range kind.pattern.FindAllString(rest, -1) {
			// A link's path is case-sensitive; an address is not.
			key := kind.prefix + TrimSpan(span)
			if kind.prefix == "email:" {
				key = strings.ToLower(key)
			}
			found = append(found, Specific{Text: span, Keys: []string{key}})
		}
		rest = kind.pattern.ReplaceAllString(rest, " ")
	}
	dates, rest := datesIn(maskBareMonths(rest))
	found = append(found, dates...)
	found = append(found, numbersIn(rest, false)...)
	found = append(found, spelledCounts(rest, lang)...)
	return append(found, worded(rest)...)
}

// "may" and "jan" are also a verb and a first name. Each is a month only
// after a word that makes it one ("in May", "every May", "im Jan") or beside a day ("May 3").
var (
	monthOrName  = regexp.MustCompile(`(?i)\b(?:may|jan)\b`)
	monthContext = regexp.MustCompile(`(?i)\b(?:in|by|until|till|through|since|during|early|late|mid|next|last|every|each|im|bis|seit|ab|anfang|mitte|ende)$`)
	dayBefore    = regexp.MustCompile(`\d\.?$`)
	dayAfter     = regexp.MustCompile(`^\.?\s+\d`)
)

// monthNeighborhood is more bytes than the longest word before "may" or "jan"
// that makes it a month. Matching all the text before each one would cost the
// square of its length.
const monthNeighborhood = 32

// maskBareMonths blanks every "may" and "jan" that is no month, where it
// stands. So "I may visit in Jan" reads one month, January.
func maskBareMonths(text string) string {
	masked := []byte(text)
	for _, at := range monthOrName.FindAllStringIndex(text, -1) {
		before := strings.TrimRight(text[:at[0]], " \t\n\f\r")
		spaced := len(before) < at[0]
		before = before[max(0, len(before)-monthNeighborhood):]
		if spaced && (monthContext.MatchString(before) || dayBefore.MatchString(before)) || dayAfter.MatchString(text[at[1]:]) {
			continue
		}
		copy(masked[at[0]:at[1]], strings.Repeat(" ", at[1]-at[0]))
	}
	return string(masked)
}

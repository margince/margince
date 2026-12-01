// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// EmailPattern and LinkPattern are the written forms of an email address and a
// link. A rewrite or a rendering must carry both over as written.
var (
	EmailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	LinkPattern  = regexp.MustCompile(`(?:https?://|www\.)[^\s<>"')\]]+`)
)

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
			key := kind.prefix + strings.TrimRight(span, ".,;:!?")
			if kind.prefix == "email:" {
				key = strings.ToLower(key)
			}
			found = append(found, Specific{Text: span, Keys: []string{key}})
		}
		rest = kind.pattern.ReplaceAllString(rest, " ")
	}
	named := len(namedMonth.FindAllString(rest, -1))
	dates, rest := datesIn(rest)
	for _, date := range dates {
		if bareModal(date.Text) {
			if named == 0 {
				continue
			}
			named--
		}
		found = append(found, date)
	}
	found = append(found, numbersIn(rest, false)...)
	found = append(found, spelledCounts(rest, lang)...)
	return append(found, worded(rest)...)
}

// namedMonth is "May" or "Jan" with no day, after a word that makes it the
// month: "in May", "by Jan". "This may" and "with Jan" stay a verb and a name.
var namedMonth = regexp.MustCompile(`(?i)\b(?:in|by|until|till|since|during|early|late|mid|next|last)\s+(?:may|jan)\b(?:\s*$|\s*[^\s\d])`)

// bareModal reports a month word that is also a verb or a first name and
// stands with no day beside it.
func bareModal(written string) bool {
	switch strings.ToLower(written) {
	case "may", "jan":
		return true
	}
	return false
}

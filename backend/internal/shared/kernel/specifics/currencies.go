// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

// The currencies a sentence can name, and the one code each of them is.
//
// A figure's currency is a fact of its own: "they want 40,000 dollars" on a
// deal priced in euros is wrong about the only thing the number was for. The
// source says EUR because that is what the assembler puts in the payload, and
// the sentence says € or "Euro" because that is what a reader reads, so both
// sides fold to the code.

import (
	"regexp"
	"strings"
)

// currencyMarks is each code and the marks a reader or a payload writes it as.
// Deliberately short: the currencies this product's own payloads and readers
// actually use, rather than the whole ISO table, because a mark nobody writes
// is a pattern alternative that only costs matching time.
//
// Keyed by CODE rather than by mark, which keeps a code from being repeated
// down a column of marks, and inverted below into the lookup matching needs.
var currencyMarks = map[string][]string{
	"EUR": {"€", "eur", "euro", "euros"},
	"USD": {"$", "usd", "dollar", "dollars"},
	"GBP": {"£", "gbp", "pound", "pounds"},
	"CHF": {"chf", "franken", "francs"},
	"VND": {"₫", "vnd", "đồng", "dong"},
	"JPY": {"¥", "jpy", "yen"},
}

// currencies is currencyMarks read the way a match needs it: mark to code.
var currencies = byMark(currencyMarks)

func byMark(codes map[string][]string) map[string]string {
	marks := make(map[string]string)
	for code, written := range codes {
		for _, mark := range written {
			marks[mark] = code
		}
	}
	return marks
}

var currencyAlternatives = alternationOf(currencies)

// figureMarks name a currency only beside a figure. On its own "đồng" is the
// Vietnamese word in "hợp đồng" (contract) and "đồng ý" (agree).
var figureMarks = map[string]bool{"đồng": true, "dong": true}

// currencyWordAlternatives and currencySymbolAlternatives split the marks
// that count on their own. A plain word counts only as a whole word, since
// "euro" inside "Europe" names no currency. A symbol carries its own boundary.
var currencyWordAlternatives, currencySymbolAlternatives = func() (string, string) {
	words, symbols := map[string]string{}, map[string]string{}
	for mark, code := range currencies {
		switch {
		case figureMarks[mark]:
			continue
		case wholeWord.MatchString(mark):
			words[mark] = code
		default:
			symbols[mark] = code
		}
	}
	return alternationOf(words), alternationOf(symbols)
}()

var wholeWord = regexp.MustCompile(`^[a-z]+$`)

func alternationOf(vocabulary map[string]string) string {
	numbered := make(map[string]int, len(vocabulary))
	for word := range vocabulary {
		numbered[word] = 0
	}
	return alternation(numbered)
}

// currencyCode is the code a written mark names, empty when it names none.
func currencyCode(mark string) string {
	return currencies[strings.ToLower(strings.TrimSpace(mark))]
}

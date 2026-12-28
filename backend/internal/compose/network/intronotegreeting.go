// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package network

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

// checkSurnameGreeting refuses a made-up first name for a contact known only by
// a surname. The first line greets that surname, or nobody.
func checkSurnameGreeting(body string, facts noteFacts) error {
	titles, first, surname := draftfloor.SplitName(facts.contact)
	if first != "" || surname == "" {
		return nil
	}
	lang := noteLang(facts.lang)
	line, _, _ := strings.Cut(norm.NFC.String(body), "\n")
	if salutation.GreetsNobody(line, lang) || greetsBySurname(line, titles, surname) {
		return nil
	}
	return fmt.Errorf("network: no first name is known, so the greeting must name %q whole or name nobody, as %q does",
		surname, draftfloor.Greeting(lang, convstate.BandFresh, ""))
}

// greetsBySurname reports a greeting that holds the whole surname and no other
// name. salutation.Opening alone stops at the lower-case "van" of "van Dijk".
func greetsBySurname(line, titles, surname string) bool {
	name := regexp.QuoteMeta(norm.NFC.String(surname))
	if titles != "" {
		name = `(?:` + regexp.QuoteMeta(titles) + `\s+)?` + name
	}
	for _, at := range regexp.MustCompile(`(?i)`+name).FindAllStringIndex(line, -1) {
		start, end := at[0], at[1]
		// "Li" also stands in "Liebe", and "Day" in "Good day".
		if !standsAlone(line, start, end) {
			continue
		}
		greeting, ok := salutation.Opening(line[:start] + line[end:])
		if ok && greeting.Closed && greeting.End >= start && len(greeting.Names) == 0 {
			return true
		}
	}
	return false
}

func standsAlone(line string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(line[:start])
	after, _ := utf8.DecodeRuneInString(line[end:])
	return !unicode.IsLetter(before) && !unicode.IsLetter(after)
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

// salutationWords address a contact and carry no title; true marks the German ones.
// They stay out of draftfloor's titles, because a word added there would change who a greeting names.
var salutationWords = map[string]bool{
	"herr": true, "frau": true, "hr": true, "fr": true, "mx": false, "miss": false, //nolint:goconst // a word list: a constant for one word would read as if it were special
}

// degreesAlsoGivenNames are first names when capitalised: "Dr. Phil Weiss".
var degreesAlsoGivenNames = map[string]bool{"phil": true, "nat": true, "pol": true}

// titlesAlsoSurnames are the name when nothing follows them: "Dr. Dent".
var titlesAlsoSurnames = map[string]bool{"dent": true, "vet": true, "herr": true, "wirt": true}

// titlesAlsoGivenNames are first names when they carry no dot: "Mag Olsen".
var titlesAlsoGivenNames = map[string]bool{"mag": true, "ing": true}

// isOnlyATitle reports a stored first name that is a title, or a degree that
// follows one.
func isOnlyATitle(first string) bool {
	return !titlesAlsoGivenNames[strings.ToLower(first)] && leadingTitles([]string{"Dr", first}, false) == 2
}

// withoutTitles drops the leading titles and salutations of a name. In a mailbox
// the letter case says nothing.
func withoutTitles(words []string, mailbox bool) []string {
	start := leadingTitles(words, mailbox)
	if start > 1 && start == len(words) && titlesAlsoSurnames[strings.ToLower(words[start-1])] {
		start--
	}
	return words[start:]
}

// leadingTitles counts the titles and salutations before a name.
func leadingTitles(words []string, mailbox bool) int {
	titles, _ := draftfloor.SplitTitles(foldedForTitles(words, mailbox))
	return len(titles)
}

// foldedForTitles spells every word as draftfloor.SplitTitles reads titles: a
// salutation as "mr", and a degree in lower case unless it may be a given name.
func foldedForTitles(words []string, mailbox bool) []string {
	folded := make([]string, len(words))
	shouted := isShouted(words)
	for i, word := range words {
		lower := strings.ToLower(word)
		switch {
		case isSalutation(word, mailbox):
			folded[i] = "mr"
		case titlesAlsoGivenNames[lower] && i > 0 && folded[i-1] == "mr" && salutationWords[bareWord(words[i-1])]:
			folded[i] = lower + "."
		case len(bareWord(word)) == 1,
			!mailbox && isGivenNameNotDegree(words[:i], lower),
			!mailbox && !shouted && isInitials(word):
			folded[i] = word
		default:
			folded[i] = lower
		}
	}
	return folded
}

// isGivenNameNotDegree reports an undotted "phil" that does not close "rer nat" or "phil nat".
func isGivenNameNotDegree(before []string, lower string) bool {
	if !degreesAlsoGivenNames[lower] {
		return false
	}
	return len(before) == 0 || !slices.Contains([]string{"rer", "phil"}, bareWord(before[len(before)-1]))
}

// isInitials reports single letters with dots: "H.C.".
func isInitials(word string) bool {
	return !slices.ContainsFunc(strings.Split(word, "."), func(part string) bool { return len(part) > 1 })
}

// unknownTitleFollows reports a lower-case word between an academic title and a
// capitalised surname. It is most likely a degree no list holds: "Dr oek Weber".
func unknownTitleFollows(titles, name []string) bool {
	first, _ := utf8.DecodeRuneInString(name[0])
	last, _ := utf8.DecodeRuneInString(name[len(name)-1])
	return unicode.IsLower(first) && unicode.IsUpper(last) && !draftfloor.IsSurnameParticle(name[0]) &&
		slices.ContainsFunc(titles, isAcademic)
}

func isAcademic(title string) bool {
	return !isSalutation(title, false) && !slices.Contains(draftfloor.AddressForms(), bareWord(title))
}

// isSalutation takes "Hr" and "Fr" only where the letter case tells them from
// the department "HR". An "mx" in a mailbox is as often a mail server.
func isSalutation(word string, mailbox bool) bool {
	bare := bareWord(word)
	if bare == "hr" || bare == "fr" {
		return !mailbox && word != strings.ToUpper(word)
	}
	_, ok := salutationWords[bare]
	return ok && (!mailbox || bare != "mx")
}

func bareWord(word string) string { return strings.TrimSuffix(strings.ToLower(word), ".") }

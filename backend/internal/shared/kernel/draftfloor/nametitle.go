// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

import (
	"slices"
	"strings"
)

// The screen keeps the same lists in frontend/src/format/nametitle.ts,
// held by backend/gates/frontendgivenname_test.go.
//
// Not shared with contacts.salutationWords or salutation.academicForms: a word
// added there would change who a greeting names.
var (
	// nameTitles count as a title when written with a dot.
	nameTitles = []string{"dr", "prof", "mag", "ing", "dipl", "mr", "mrs", "ms", "ths", "ts", "pgs", "gs"}
	// undottedTitles count without one too. "Mag" and "Ing" are also first names.
	undottedTitles = []string{"dr", "prof", "dipl", "mr", "mrs", "ms", "ths", "pgs"}
	// degreeParts may follow a title, in lower case: "C." is an initial.
	degreeParts = []string{
		"med", "dent", "vet", "rer", "nat", "phil", "jur", "iur", "oec", "pol", "techn", "habil", "h", "c",
	}
	// surnameParticles open a surname of several words: "van" in "van Dijk".
	surnameParticles = []string{
		"van", "von", "der", "den", "de", "del", "della", "di", "da", "dos", "das",
		"le", "la", "du", "ter", "ten", "zu", "af", "av", "bin", "bint", "al",
	}
)

// NameTitles lists the dotted titles, for the parity gate.
func NameTitles() []string { return slices.Clone(nameTitles) }

// UndottedTitles lists the titles that need no dot, for the parity gate.
func UndottedTitles() []string { return slices.Clone(undottedTitles) }

// DegreeParts lists the words that may follow a title, for the parity gate.
func DegreeParts() []string { return slices.Clone(degreeParts) }

// SurnameParticles lists the words that open a surname, for the parity gate.
func SurnameParticles() []string { return slices.Clone(surnameParticles) }

// IsSurnameParticle reports whether a word opens a surname, in any letter case.
func IsSurnameParticle(word string) bool {
	return slices.Contains(surnameParticles, strings.ToLower(word))
}

// SurnameAlone reports whether the words after any titles are a surname with no
// first name. "Van" and "Al" are first names too, so an untitled one must be in lower case.
func SurnameAlone(titled bool, words []string) bool {
	if len(words) < 2 {
		return titled && len(words) == 1
	}
	return IsSurnameParticle(words[0]) && (titled || words[0] == strings.ToLower(words[0]))
}

// SplitName parts a full name for a greeting. The first name is empty when the
// name is a surname alone ("Dr. Weiss", "van Dijk").
func SplitName(full string) (titles, first, last string) {
	leading, words := SplitTitles(strings.Fields(NameLine(full)))
	titles = strings.Join(leading, " ")
	switch {
	case len(words) == 0:
		return titles, "", ""
	case SurnameAlone(titles != "", words):
		return titles, "", strings.Join(words, " ")
	default:
		return titles, words[0], strings.Join(words[1:], " ")
	}
}

// SplitTitles parts the leading titles of a name from the words after them.
func SplitTitles(words []string) (titles, name []string) {
	for i, word := range words {
		if !isTitle(word, i > 0) && (i == 0 || !isDegree(word)) {
			return words[:i], words[i:]
		}
	}
	return words, nil
}

// isTitle reads "Ing" without its dot only after another title, as in "Dipl Ing" or "Dipl-Ing".
func isTitle(word string, afterTitle bool) bool {
	lower := strings.ToLower(word)
	first, _, _ := strings.Cut(lower, "-")
	if !afterTitle && !strings.Contains(lower, ".") && !slices.Contains(undottedTitles, first) {
		return false
	}
	return strings.Trim(lower, "-") != "" && everyPartIn(lower, ".-", nameTitles)
}

// isDegree reads no undotted single letter as a degree, because "c" may be an initial.
func isDegree(word string) bool {
	return (len(word) > 1 || strings.Contains(word, ".")) && everyPartIn(word, ".", degreeParts)
}

func everyPartIn(word, separators string, list []string) bool {
	separates := func(r rune) bool { return strings.ContainsRune(separators, r) }
	for _, part := range strings.FieldsFunc(word, separates) {
		if !slices.Contains(list, part) {
			return false
		}
	}
	return true
}

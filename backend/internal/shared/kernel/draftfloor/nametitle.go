// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

import (
	"slices"
	"strings"
)

// The screen keeps the same three lists in frontend/src/format/nametitle.ts,
// held by backend/gates/frontendgivenname_test.go.
//
// Not shared with contacts.honorifics or salutation.academicForms: a word
// added there would change who a greeting names.
var (
	// nameTitles count as a title when written with a dot.
	nameTitles = []string{"dr", "prof", "mag", "ing", "dipl", "mr", "mrs", "ms", "ths", "ts", "pgs", "gs"}
	// undottedTitles count without one too. "Mag" and "Ing" are also first names.
	undottedTitles = []string{"dr", "prof", "mr", "mrs", "ms"}
	// degreeParts may follow a title, in lower case: "C." is an initial.
	degreeParts = []string{
		"med", "dent", "vet", "rer", "nat", "phil", "jur", "iur", "oec", "pol", "techn", "habil", "h", "c",
	}
)

// NameTitles lists the dotted titles, for the parity gate.
func NameTitles() []string { return slices.Clone(nameTitles) }

// UndottedTitles lists the titles that need no dot, for the parity gate.
func UndottedTitles() []string { return slices.Clone(undottedTitles) }

// DegreeParts lists the words that may follow a title, for the parity gate.
func DegreeParts() []string { return slices.Clone(degreeParts) }

// SplitName parts a full name for a greeting. One word after a title is the
// surname ("Dr. Weiss"); one word alone is the first name.
func SplitName(full string) (titles, first, last string) {
	leading, words := SplitTitles(strings.Fields(NameLine(full)))
	titles = strings.Join(leading, " ")
	switch {
	case len(words) == 0:
		return titles, "", ""
	case len(words) == 1 && titles != "":
		return titles, "", words[0]
	default:
		return titles, words[0], strings.Join(words[1:], " ")
	}
}

// SplitTitles parts the leading titles of a name from the words after them.
func SplitTitles(words []string) (titles, name []string) {
	for i, word := range words {
		if !isTitle(word) && (i == 0 || !isDegree(word)) {
			return words[:i], words[i:]
		}
	}
	return words, nil
}

func isTitle(word string) bool {
	lower := strings.ToLower(word)
	if !strings.Contains(lower, ".") {
		return slices.Contains(undottedTitles, lower)
	}
	return everyPartIn(lower, ".-", nameTitles)
}

func isDegree(word string) bool {
	return strings.Contains(word, ".") && everyPartIn(word, ".", degreeParts)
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

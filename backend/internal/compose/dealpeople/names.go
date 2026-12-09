// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealpeople

import (
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// person is someone a deal's text can name: a contact at the deal's company,
// or a colleague.
type person struct {
	id   ids.UUID
	name string
}

// named answers the people whose whole name the texts carry. A name two people
// share names neither of them, because the text cannot say which one it means.
// A one-word name is never matched: a first name alone is not a person.
func named(people []person, texts []string) []ids.UUID {
	byName := map[string][]ids.UUID{}
	for _, p := range people {
		key := foldName(p.name)
		if strings.Count(key, " ") == 0 {
			continue
		}
		byName[key] = append(byName[key], p.id)
	}
	folded := make([]string, len(texts))
	for i, text := range texts {
		folded[i] = " " + foldName(text) + " "
	}
	var out []ids.UUID
	for name, holders := range byName {
		if len(holders) == 1 && anyContains(folded, " "+name+" ") {
			out = append(out, holders[0])
		}
	}
	return out
}

func anyContains(texts []string, needle string) bool {
	for _, text := range texts {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

// foldName lowercases a text and turns every run of characters that are not
// letters or digits into one space, so "Terwersche," and "Terwersche's" end on
// the same word boundary as the name.
func foldName(text string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

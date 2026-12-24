// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package promisenames reads whom a promised sentence names: the writer
// themselves, or a colleague from the roster.
package promisenames

import (
	"slices"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

// writerSubjectWords are the subject words a writer uses of themselves in the
// languages the product reads mail in. A sentence holding one has the writer
// acting, whoever else it names. An object such as "me" does not count:
// "Robin will send me the pricing" is Robin's promise.
// Apart from claims.writerSubjects: this scans every word of a mail sentence, so it holds single words.
var writerSubjectWords = map[string]bool{
	"i": true, "i'll": true, "i'm": true, "i've": true, "i'd": true, "let's": true,
	"we": true, "we'll": true, "we're": true, "we've": true, "we'd": true,
	"ich": true, "wir": true,
}

// WriterIsTheSubject says whether the sentence has its writer acting.
func WriterIsTheSubject(sentence string) bool {
	for _, word := range rawWords(sentence) {
		if writerSubjectWords[strings.ToLower(strings.ReplaceAll(word, "’", "'"))] {
			return true
		}
	}
	return false
}

// rawWords splits a sentence into words, keeping an apostrophe inside one.
func rawWords(sentence string) []string {
	return strings.FieldsFunc(sentence, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' && r != '-'
	})
}

// SentenceWords is rawWords with a possessive "Robin's" read as the name.
func SentenceWords(sentence string) []string {
	words := rawWords(sentence)
	for i, word := range words {
		for _, suffix := range []string{"'s", "’s"} {
			if trimmed, ok := strings.CutSuffix(word, suffix); ok && trimmed != "" {
				words[i] = trimmed
			}
		}
	}
	return words
}

// NamesColleague says whether the words hold a colleague's full name, first
// name or chosen greeting name, written with its capital as a name is.
func NamesColleague(words []string, display, greeting string) bool {
	surnameAlone := draftfloor.FirstName(display) == ""
	for _, name := range append(writtenNames(display), strings.Fields(greeting)) {
		if !writtenAsName(name) {
			continue
		}
		for i := 0; i+len(name) <= len(words); i++ {
			if equalWords(words[i:i+len(name)], name) && (!surnameAlone || !somebodyElses(words[:i], name)) {
				return true
			}
		}
	}
	return false
}

// somebodyElses reports a bare "van Dijk" after another first name: "Jan van Dijk".
// A capitalised "Al Gore" follows words such as "Ask" as well, so it stays the colleague's.
func somebodyElses(before, surname []string) bool {
	particle := surname[0]
	if len(before) == 0 || !draftfloor.IsSurnameParticle(particle) || particle != strings.ToLower(particle) {
		return false
	}
	last := before[len(before)-1]
	_, name := draftfloor.SplitTitles([]string{"Dr.", last})
	return unicode.IsUpper([]rune(last)[0]) && len(name) > 0 && !salutation.IsAddressForm(last)
}

// writtenAsName looks for the capital past any surname particle, because the
// "van" of "van Dijk" has none. A particle alone needs its own.
func writtenAsName(name []string) bool {
	if len(name) == 0 {
		return false
	}
	at := max(0, slices.IndexFunc(name, func(word string) bool { return !draftfloor.IsSurnameParticle(word) }))
	letters := []rune(name[at])
	return len(letters) > 1 && unicode.IsUpper(letters[0])
}

// writtenNames are the forms of a display name a sentence may hold. A surname
// alone of a single word needs its title before it, because "Winter" by itself
// may be the season. The "Van" of "Mr. Van Nguyen" may be the first name.
func writtenNames(display string) [][]string {
	titles, first, last := draftfloor.SplitName(display)
	switch {
	case first != "":
		return [][]string{strings.Fields(first + " " + last), {first}}
	case strings.Contains(last, " "):
		surname := strings.Fields(last)
		return [][]string{SentenceWords(titles + " " + last), surname, surname[:1]}
	case last != "":
		return [][]string{SentenceWords(titles + " " + last)}
	default:
		return nil
	}
}

func equalWords(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

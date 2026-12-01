// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"slices"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// keepsMeaning reports whether a kept answer sentence says what its source
// sentence says. The stems match (claims), it keeps the same names, and it
// negates the same number of times. sourceText and
// answerText are the whole bodies, which show a first word to be a name.
func keepsMeaning(lang textlang.Lang, answer, source, answerText, sourceText string) bool {
	both := answerText + "\n" + sourceText
	return claims(lang, answer, source) &&
		specifics.Negations(answer, lang) == specifics.Negations(source, lang) &&
		sameNames(nameStems(lang, answer, answerText, both), nameStems(lang, source, sourceText, both))
}

func sameNames(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for stem := range a {
		if !b[stem] {
			return false
		}
	}
	return true
}

// pronouns open sentences and name nobody, whatever follows them.
var pronouns = wordSetOf("i", "we", "you", "he", "she", "it", "they", "this", "that", "these", "those", "there", "what",
	"who", "wir", "ich", "er", "es", "sie", "ihr", "du", "das", "dies", "diese", "tôi", "chúng")

// nameFollowers are the words that follow a name a sentence opens with: a
// helper verb, "and", or a possessive. Any other capitalized opener may be an
// imperative or a noun ("Unsubscribe me", "Rechnungen sind"). It is no name
// unless the text also writes it capitalized inside a sentence.
var nameFollowers = wordSetOf("will", "would", "can", "could", "shall", "should", "may", "might", "must", "is", "was",
	"has", "had", "does", "did", "and", "und", "&", "wird", "will", "kann", "hat", "ist", "muss", "soll", "war", "wurde",
	"'s", "\u2019s")

// englishOpeners open a sentence before a past tense and name nobody.
var englishOpeners = wordSetOf("the", "a", "an", "my", "your", "our", "his", "her", "its", "their", "no", "every", "each",
	"all", "some", "any", "please", "kindly")

// germanDeterminers precede a noun, so the capitalized word after one is no name.
var germanDeterminers = wordSetOf("der", "die", "das", "den", "dem", "des", "ein", "eine", "einen", "einem", "einer",
	"eines", "mein", "meine", "meinen", "meinem", "meiner", "dein", "deine", "deinen", "deinem", "deiner", "unser",
	"unsere", "unseren", "unserem", "unserer", "euer", "eure", "kein", "keine", "keinen", "keinem", "keiner", "dieser",
	"diese", "dieses", "diesen", "diesem", "jede", "jeder", "jedes", "jeden", "zum", "zur", "im", "am", "vom", "beim",
	"ins", "ans", "viele", "alle", "einige", "mehrere", "etwas", "viel", "wenig")

// germanPronouns are capitalized by politeness and name nobody.
var germanPronouns = wordSetOf("sie", "ihnen", "ihr", "ihre", "ihren", "ihrem", "ihrer", "ihres")

var germanNounEndings = []string{"ung", "keit", "heit", "schaft", "tion", "ität", "nis", "ment", "chen", "lein", "ismus", "ion", "tur"}

func wordSetOf(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}
	return set
}

// nameStems returns the stems of the names in a sentence. A capitalized word
// inside the sentence is a name, except a German noun. The first word is a
// name when a helper verb follows it (English, German) or when text writes it
// capitalized inside a sentence. In English a past tense after it makes it a
// name too, unless either body also writes it in lower case.
func nameStems(lang textlang.Lang, sentence, text, both string) map[string]bool {
	words := strings.Fields(sentence)
	names := map[string]bool{}
	for i, raw := range words {
		word := strings.TrimFunc(raw, func(r rune) bool { return !unicode.IsLetter(r) })
		runes := []rune(word)
		if len(runes) < 2 || !unicode.IsUpper(runes[0]) || isAcronym(runes) {
			continue
		}
		lower := strings.ToLower(word)
		isName := false
		switch {
		case i == 0:
			isName = writtenInsideASentence(lower, text) || startsWithName(raw, words) ||
				lang == textlang.English && actsInPastTense(lower, words) && !writtenInLowerCase(lower, both)
		case lang == textlang.German:
			isName = !germanNoun(lower, words, i)
		default:
			isName = true
		}
		if isName {
			names[strings.TrimSuffix(strings.TrimSuffix(lower, "'s"), "\u2019s")] = true
		}
	}
	return names
}

func isAcronym(runes []rune) bool {
	return !slices.ContainsFunc(runes, unicode.IsLower)
}

func germanNoun(lower string, words []string, at int) bool {
	if germanPronouns[lower] {
		return true
	}
	for _, ending := range germanNounEndings {
		if strings.HasSuffix(lower, ending) {
			return true
		}
	}
	prev := strings.ToLower(strings.TrimFunc(words[at-1], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
	if prev != "" && unicode.IsDigit([]rune(prev)[0]) || germanDeterminers[prev] {
		return true
	}
	if at < 2 {
		return false
	}
	before := strings.ToLower(strings.TrimFunc(words[at-2], func(r rune) bool { return !unicode.IsLetter(r) }))
	return germanDeterminers[before] && !unicode.IsUpper([]rune(words[at-1])[0])
}

// writtenInsideASentence reports a capitalized spelling of the word that is
// not the first word of its sentence.
func writtenInsideASentence(lower, text string) bool {
	for _, sentence := range sentencesOf(text) {
		for i, raw := range strings.Fields(sentence) {
			word := strings.TrimFunc(raw, func(r rune) bool { return !unicode.IsLetter(r) })
			if i > 0 && word != "" && unicode.IsUpper([]rune(word)[0]) && strings.ToLower(word) == lower {
				return true
			}
		}
	}
	return false
}

// actsInPastTense reports an opening word that an English past tense follows,
// as in "Anna joined the call".
func actsInPastTense(lower string, words []string) bool {
	if len(words) < 2 || pronouns[lower] || englishOpeners[lower] {
		return false
	}
	next := strings.TrimFunc(words[1], func(r rune) bool { return !unicode.IsLetter(r) })
	return len(next) > 3 && strings.HasSuffix(next, "ed") && unicode.IsLower([]rune(next)[0])
}

// writtenInLowerCase reports the word written all in lower case in text.
func writtenInLowerCase(lower, text string) bool {
	for raw := range strings.FieldsSeq(text) {
		if strings.TrimFunc(raw, func(r rune) bool { return !unicode.IsLetter(r) }) == lower {
			return true
		}
	}
	return false
}

// startsWithName reports an opening word that a helper verb, "and" or a
// possessive follows. A comma after it counts too, as in "Anna, please".
func startsWithName(raw string, words []string) bool {
	if pronouns[strings.ToLower(strings.TrimFunc(raw, func(r rune) bool { return !unicode.IsLetter(r) }))] {
		return false
	}
	if strings.HasSuffix(raw, ",") || strings.HasSuffix(raw, "'s") || strings.HasSuffix(raw, "\u2019s") {
		return true
	}
	return len(words) > 1 && nameFollowers[strings.ToLower(words[1])]
}

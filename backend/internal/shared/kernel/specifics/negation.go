// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// negationWords are the words that turn a statement around, folded. Vietnamese
// "chớ" and "đừng" fold to "cho" and "dung", which are common words, so those
// two are matched only with their accents (accentedNegations).
var negationWords = map[textlang.Lang]map[string]bool{
	textlang.English: wordSet("not", "no", "never", "none", "nobody", "nothing", "neither", "nor", "without", "cannot"),
	textlang.German: wordSet("nicht", "kein", "keine", "keinen", "keinem", "keiner", "keines", "nie", "niemals",
		"nichts", "niemand", "ohne"),
	textlang.Vietnamese: wordSet("khong", "chua", "chang"),
}

var accentedNegations = wordSet("chớ", "đừng")

func wordSet(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}
	return set
}

// answerWords open a sentence as the answer to a question ("No, we accept"),
// so they say no more about the statement that follows, folded.
var answerWords = wordSet("no", "nein", "khong")

var sentenceEnd = regexp.MustCompile(`[.!?\n]+`)

// Negations counts the negation words of the text. An unknown language counts
// the words of all three, because a mixed-language mail turns around in any. A
// sentence-initial "No," is an answer and counts for nothing.
func Negations(text string, lang textlang.Lang) int {
	lists := []map[string]bool{negationWords[lang]}
	if lang != textlang.English && lang != textlang.German && lang != textlang.Vietnamese {
		lists = []map[string]bool{negationWords[textlang.English], negationWords[textlang.German], negationWords[textlang.Vietnamese]}
	}
	count := 0
	for _, sentence := range sentenceEnd.Split(strings.ReplaceAll(strings.ToLower(text), "’", "'"), -1) {
		count += negationsIn(withoutAnswerWord(sentence), lists)
	}
	return count
}

func withoutAnswerWord(sentence string) string {
	sentence = strings.TrimLeftFunc(sentence, func(r rune) bool { return !unicode.IsLetter(r) })
	word, rest, _ := strings.Cut(sentence, ",")
	if answerWords[fold(strings.TrimSpace(word))] {
		return rest
	}
	return sentence
}

func negationsIn(sentence string, lists []map[string]bool) int {
	count := 0
	// A word typed with combining marks keeps them and is composed, so a
	// Vietnamese negation counts however its keyboard spelled it.
	for _, token := range strings.FieldsFunc(sentence, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.Is(unicode.Mn, r) && r != '\'' }) {
		token = values.IdentifierText(strings.Trim(token, "'"))
		if strings.HasSuffix(token, "n't") || accentedNegations[token] {
			count++
			continue
		}
		folded := fold(token)
		for _, list := range lists {
			if list[folded] {
				count++
				break
			}
		}
	}
	return count
}

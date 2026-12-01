// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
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

// Negations counts the negation words of the text. An unknown language counts
// the words of all three, because a mixed-language mail turns around in any.
func Negations(text string, lang textlang.Lang) int {
	lists := []map[string]bool{negationWords[lang]}
	if lang != textlang.English && lang != textlang.German && lang != textlang.Vietnamese {
		lists = []map[string]bool{negationWords[textlang.English], negationWords[textlang.German], negationWords[textlang.Vietnamese]}
	}
	text = strings.ReplaceAll(strings.ToLower(text), "’", "'")
	count := 0
	for _, token := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }) {
		token = strings.Trim(token, "'")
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

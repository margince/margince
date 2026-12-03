// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// clauseWords split a sentence into the clauses a promise or a must binds.
type clauseWords struct {
	// joins are the words that open a new clause, as "and" in "I will send it
	// and call you".
	joins map[string]bool
	// weaker is a modal that binds less than a promise or a must. A clause
	// that names one does not take the binding of the clause before it.
	weaker *regexp.Regexp
	// lifts says a must does not hold. A clause that names one does not take
	// the must of the clause before it: "payment need not arrive early". A
	// deadline such as "without delay" or "no later than" lifts nothing.
	lifts *regexp.Regexp
}

var clauseLists = map[textlang.Lang]clauseWords{
	textlang.English: {
		joins:  wordSetOf("and", "but", "then"),
		weaker: regexp.MustCompile(`\b(?:should|may|might|can|could|would|ought)\b`),
		lifts: regexp.MustCompile(`\bneeds? not\b|n['’]t (?:have|need) to\b|\bneedn['’]t\b|\boptional\b|` +
			`\bnot (?:required|obliged|obligated|necessary|needed|mandatory)\b|\bno (?:obligation|need|requirement)\b|` +
			`\bwithout (?:obligation|commitment)\b`),
	},
	textlang.German: {
		joins:  wordSetOf("und", "aber", "dann", "sowie"),
		weaker: regexp.MustCompile(`\b(?:soll|sollen|sollte|sollten|solltest|kann|können|könnte|könnten|darf|dürfen|dürfte)\b`),
		lifts: regexp.MustCompile(`\b(?:muss|musst|müssen|müsst|braucht|brauchst|brauchen)(?: [^\s,;:.!?]+){0,2} nicht\b|\boptional\b|\bfreiwillig\b|` +
			`\bnicht (?:nötig|notwendig|erforderlich|verpflichtet|zwingend)|\bkeine (?:pflicht|verpflichtung)\b|\bohne (?:verpflichtung|pflicht)\b`),
	},
	textlang.Vietnamese: {
		joins:  wordSetOf("và", "nhưng", "rồi"),
		weaker: regexp.MustCompile(`(?:^|\P{L})(?:nên|có thể)(?:\P{L}|$)`),
		lifts:  regexp.MustCompile(`không cần|không bắt buộc|không phải|không có nghĩa vụ|tùy chọn`),
	},
}

func clauseWordsFor(lang textlang.Lang) clauseWords {
	if list, ok := clauseLists[lang]; ok {
		return list
	}
	return clauseLists[textlang.English]
}

// clauseBreak is a comma, semicolon or colon that a space follows, so the
// comma inside "1,000" stays.
var clauseBreak = regexp.MustCompile(`[,;:]\s+`)

// clausesOf splits a sentence at its clause breaks and joining words.
func clausesOf(lang textlang.Lang, sentence string) []string {
	joins := clauseWordsFor(lang).joins
	var out, words []string
	flush := func() {
		if len(words) > 0 {
			out = append(out, strings.Join(words, " "))
			words = nil
		}
	}
	for _, part := range clauseBreak.Split(sentence, -1) {
		for word := range strings.FieldsSeq(part) {
			if joins[strings.ToLower(word)] {
				flush()
				continue
			}
			words = append(words, word)
		}
		flush()
	}
	return out
}

// boundClauses are the clauses of sentence that binds holds, or that follow
// one it holds and name no weaker modal and nothing ends holds. "I will send
// it and call you" promises both; in "the seats must stay at 40, and payment
// should arrive" only the seats are bound. ends is nil where nothing but a
// weaker modal ends the binding.
func boundClauses(lang textlang.Lang, sentence string, binds, ends func(string) bool) []string {
	weaker := clauseWordsFor(lang).weaker
	var out []string
	held := false
	for _, clause := range clausesOf(lang, sentence) {
		inherits := held && !weaker.MatchString(strings.ToLower(clause)) && (ends == nil || !ends(clause))
		held = binds(clause) || inherits
		if held {
			out = append(out, clause)
		}
	}
	return out
}

// backedBy reports a claim that the bound clauses of one sentence of others
// hold more than half of. One sentence, so two promises cannot trade their
// days; its clauses together, so its objects may change order. An empty claim
// is backed by any sentence with a bound clause.
func backedBy(said map[string]bool, others []string, bound func(string) []string) bool {
	for _, sentence := range others {
		clauses := bound(sentence)
		if len(clauses) == 0 {
			continue
		}
		backing := everyStem(strings.Join(clauses, " "))
		common := 0
		for stem := range said {
			if backing[stem] {
				common++
			}
		}
		if 2*common > len(said) || len(said) == 0 {
			return true
		}
	}
	return false
}

// clausesBacked reports bound clauses that others back. Either one sentence
// backs them together and keeps a word of each. Or each clause has a sentence
// of its own, as when two promises join. A clause with none of its
// words left is lost, even when the rest carry the majority.
func clausesBacked(clauses []string, content func(string) map[string]bool, others []string, bound func(string) []string) bool {
	whole := content(strings.Join(clauses, " "))
	for _, other := range others {
		if backedBy(whole, []string{other}, bound) && touchesEvery(clauses, content, everyStem(strings.Join(bound(other), " "))) {
			return true
		}
	}
	for _, clause := range clauses {
		if !backedBy(content(clause), others, bound) {
			return false
		}
	}
	return true
}

// touchesEvery reports a backing that holds a word of every clause with
// content.
func touchesEvery(clauses []string, content func(string) map[string]bool, backing map[string]bool) bool {
	for _, clause := range clauses {
		said := content(clause)
		if len(said) > 0 && !slices.ContainsFunc(slices.Collect(maps.Keys(said)), func(stem string) bool { return backing[stem] }) {
			return false
		}
	}
	return true
}

// asBound reads a clause already known to bind as its own bound clause.
func asBound(clause string) []string { return []string{clause} }

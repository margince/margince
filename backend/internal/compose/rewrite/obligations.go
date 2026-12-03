// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"regexp"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// obligationWords find a "must" in one language. A term or a figure under one
// stays as binding: "The seats must stay at 40" never becomes "should stay".
type obligationWords struct {
	// must matches on lower-cased text with notMust taken out.
	must *regexp.Regexp
	// notMust is a "must" that binds nobody: a negated one, which lifts the
	// obligation, or one that guesses, as in "you must have heard".
	notMust *regexp.Regexp
	// reader is a "must" addressed to the reader, matched on the text as
	// written, since German tells "Sie" (you) from "sie" (they) by case.
	reader *regexp.Regexp
	// request is a polite ask. Warmer may turn "You must sign" into one.
	request *regexp.Regexp
	// ask is a weaker modal put to the reader as a question, "could you", matched
	// on the text as written like reader. It carries a polite ask on; any other
	// weaker modal in the clause ends it.
	ask *regexp.Regexp
	// relative opens a relative clause inside a clause, on lower-cased text: "the
	// offer that I can send". Its modal is not the reader's, so it ends no ask.
	relative *regexp.Regexp
}

var obligationLists = map[textlang.Lang]obligationWords{
	textlang.English: {
		must: regexp.MustCompile(`\b(?:must|mustn['’]t|ha(?:ve|s) to|needs? to|(?:is|are|be) required|obliged|obligated|mandatory)\b`),
		notMust: regexp.MustCompile(`\bmust(?: have|['’]ve)\b|\b(?:do|does|did)(?: not|n['’]t) (?:have|need) to\b|\bneedn['’]t\b|` +
			`\bnot (?:obliged|obligated|required|mandatory)\b`),
		reader:   regexp.MustCompile(`(?i)\byou(?:['’]ll| will)?(?: \w+)? (?:must|ha(?:ve|s) to|need to|are required)\b|\bmust you\b`),
		request:  regexp.MustCompile(`(?i)\b(?:please|kindly|appreciate)\b|\?\s*$`),
		ask:      regexp.MustCompile(`(?i)\b(?:could|would|can|will) you\b`),
		relative: regexp.MustCompile(`\b(?:that|which|who|whom)\b`),
	},
	textlang.German: {
		must:    regexp.MustCompile(`\b(?:muss|musst|müssen|müsst)\b|verpflichtet|erforderlich|zwingend`),
		notMust: regexp.MustCompile(`\b(?:muss|musst|müssen|müsst)(?: [^\s,;:.!?]+){0,2} nicht\b|\bnicht (?:verpflichtet|erforderlich|zwingend)`),
		reader:  regexp.MustCompile(`\b(?:Sie|du|Du|ihr|Ihr)(?: \S+)? (?:müssen|musst|müsst)\b|\b(?:[Mm]üssen|[Mm]usst|[Mm]üsst) (?:Sie|du|ihr)\b`),
		request: regexp.MustCompile(`(?i)\bbitte\b|\bdankbar\b|\?\s*$`),
		ask:     regexp.MustCompile(`\b(?:[Kk]önnten|[Kk]önntest|[Kk]önnt|[Kk]önnen|[Kk]annst|[Ww]ürden|[Ww]ürdest|[Ww]ürdet) (?:Sie|du|Du|ihr|Ihr)\b`),
	},
	textlang.Vietnamese: {
		// \b knows only ASCII letters, so the edges are \P{L}.
		must:    regexp.MustCompile(`(?:^|\P{L})(?:phải|bắt buộc)(?:\P{L}|$)`),
		notMust: regexp.MustCompile(`không phải|phải không|bên phải|không cần phải`),
		reader:  regexp.MustCompile(`(?i)(?:^|\P{L})(?:anh|chị|bạn|em|ông|bà|quý khách|quý vị)(?: \S+)? (?:phải|cần phải)(?:\P{L}|$)`),
		request: regexp.MustCompile(`(?i)vui lòng|(?:^|\P{L})(?:xin|hãy|nhé)(?:\P{L}|$)|\?\s*$`),
		ask:     regexp.MustCompile(`(?i)(?:^|\P{L})(?:anh|chị|bạn|em|ông|bà|quý khách|quý vị) có thể(?:\P{L}|$)`),
	},
}

func obligationsFor(lang textlang.Lang) obligationWords {
	if list, ok := obligationLists[lang]; ok {
		return list
	}
	return obligationLists[textlang.English]
}

// binding is a sentence in lower case without the "must" that binds nobody.
func binding(lang textlang.Lang, sentence string) string {
	return obligationsFor(lang).notMust.ReplaceAllString(strings.ToLower(sentence), " ")
}

// obligationLost reports a source sentence whose bound "must" clauses the
// answers do not keep in bound clauses of their own, as clausesBacked reads
// it. A "must" addressed to the reader may become a polite ask: "You must
// sign" becomes "Could you sign?".
// It may not become a permission or a piece of advice: "You may sign".
func obligationLost(lang textlang.Lang, source string, answers []string) bool {
	list := obligationsFor(lang)
	lowered := binding(lang, source)
	if !list.must.MatchString(lowered) {
		return false
	}
	toReader := list.reader.MatchString(source)
	// A clause that lifts a must, or holds one binding just stripped, ends it.
	lifted := func(clause string) bool {
		return clauseWordsFor(lang).lifts.MatchString(strings.ToLower(clause)) || binding(lang, clause) != strings.ToLower(clause)
	}
	keeps := func(answer string) []string {
		// A polite ask holds every clause it joins, "Could you sign it and return it?".
		// A clause that lifts the must, or weakens it as "you may return it" does, ends it.
		if toReader && list.request.MatchString(answer) {
			asked := true
			weaker := clauseWordsFor(lang).weaker
			return boundClauses(lang, answer, func(clause string) bool {
				rest := beforeRelative(list, strings.ToLower(list.ask.ReplaceAllString(clause, " ")))
				asked = asked && !lifted(clause) && !weaker.MatchString(rest)
				return asked || list.must.MatchString(binding(lang, clause))
			}, lifted)
		}
		return boundClauses(lang, answer, func(clause string) bool {
			return list.must.MatchString(binding(lang, clause)) || toReader && list.request.MatchString(clause)
		}, lifted)
	}
	musts := boundClauses(lang, source, func(clause string) bool { return list.must.MatchString(binding(lang, clause)) }, lifted)
	content := func(text string) map[string]bool {
		return contentStems(list.must.ReplaceAllString(binding(lang, text), " "))
	}
	return len(musts) > 0 && !clausesBacked(musts, content, answers, keeps)
}

// commitmentLost reports a source sentence whose promise or obligation no
// sentence of answers keeps.
func commitmentLost(lang textlang.Lang, source string, answers []string) bool {
	return promiseDropped(lang, source, answers) || obligationLost(lang, source, answers)
}

// beforeRelative is clause up to its first relative clause. "So that" opens a
// purpose, not a relative clause, so it is kept: "so that you may return it".
func beforeRelative(list obligationWords, clause string) string {
	if list.relative == nil {
		return clause
	}
	for _, at := range list.relative.FindAllStringIndex(clause, -1) {
		words := strings.Fields(clause[:at[0]])
		if len(words) > 0 && !slices.Contains([]string{"so", "such"}, words[len(words)-1]) {
			return clause[:at[0]]
		}
	}
	return clause
}

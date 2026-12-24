// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

var (
	sentenceBreak = regexp.MustCompile(`[.!?]+(?:\s+|$)`)
	titleDot      = regexp.MustCompile(`\b(?:Mr|Mrs|Ms|Dr|Prof|Hr|Fr)\.`)
	listItem      = regexp.MustCompile(`^(?:[-*•+]|\d+[.)]|\p{L}[.)])\s`)
)

// sentencesOf splits text into sentences, keeping dots inside numbers, links and
// addresses. A hard-wrapped sentence spans its lines and comes out as one.
func sentencesOf(text string) []string {
	var sentences []string
	for _, line := range unwrapped(text) {
		masked := maskDots(line)
		start := 0
		for _, end := range sentenceBreak.FindAllStringIndex(masked, -1) {
			sentences = append(sentences, strings.TrimSpace(line[start:end[1]]))
			start = end[1]
		}
		if rest := strings.TrimSpace(line[start:]); rest != "" {
			sentences = append(sentences, rest)
		}
	}
	return slices.DeleteFunc(sentences, func(s string) bool { return s == "" })
}

// unwrapped is the text's lines, trimmed, with a hard-wrapped sentence joined
// again. A line joins the one before it when that one ends no sentence, as
// sentencesOf reads an end. The line must also start in lower case and be no list item.
func unwrapped(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if n := len(lines); n > 0 && continues(lines[n-1], line) {
			lines[n-1] += " " + line
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func continues(previous, line string) bool {
	if previous == "" || line == "" || listItem.MatchString(line) {
		return false
	}
	// Only the last word decides. previous grows with each line joined to it, so
	// reading it whole would cost the square of the text.
	ending := previous[max(0, len(previous)-len(" Prof.")):]
	if strings.ContainsAny(maskDots(ending)[len(ending)-1:], ".!?") {
		return false
	}
	first, _ := utf8.DecodeRuneInString(line)
	return unicode.IsLower(first)
}

// maskDots returns a copy of the same length without the dots that end no
// sentence. Those are the dots inside a number, a link or an address, and
// after a title.
func maskDots(line string) string {
	masked := []byte(titleDot.ReplaceAllStringFunc(line, func(s string) string { return s[:len(s)-1] + "_" }))
	for i := 1; i+1 < len(masked); i++ {
		if masked[i] == '.' && masked[i-1] != ' ' && masked[i+1] != ' ' {
			masked[i] = '_'
		}
	}
	return string(masked)
}

var stopWords = map[string]bool{
	"the": true, "and": true, "you": true, "for": true, "that": true, "this": true, "with": true, "have": true,
	"are": true, "was": true, "not": true, "can": true, "our": true, "your": true, "und": true, "der": true,
	"die": true, "das": true, "ich": true, "sie": true, "wir": true, "mit": true, "für": true, "eine": true,
	"nicht": true, "ist": true, "của": true, "cho": true, "tôi": true,
	"could": true, "would": true, "please": true, "kindly": true, "möchte": true,
}

// stems are the first five letters of each word of three or more, a key that
// survives "unsubscribe" becoming "unsubscribing".
func stems(sentence string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(sentence), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(word) >= 3 && !stopWords[word] {
			out[textcut.Runes(word, 5)] = true
		}
	}
	return out
}

// claims reports whether the answer sentence says what the source sentence
// says. More than half of the shorter one's content stems must be in the other.
// One stem is enough only when both sentences state the same facts. So "The
// offer is cancelled" does not claim "The offer is signed". A source sentence
// with no content stem is claimed by any; an answer with none claims nothing.
func claims(lang textlang.Lang, answer, source string) bool {
	a, s := stems(answer), stems(source)
	if len(s) == 0 {
		return true
	}
	if len(a) == 0 {
		return false
	}
	shorter := min(len(a), len(s))
	common := 0
	for stem := range s {
		if a[stem] {
			common++
		}
	}
	return 2*common > shorter || common > 0 && sameFacts(lang, answer, source)
}

// sameFacts reports two sentences that state the same, non-empty facts.
func sameFacts(lang textlang.Lang, a, b string) bool {
	wanted := exact(specifics.Stated(b, lang))
	return len(wanted) > 0 && factsDiffer(wanted, exact(specifics.Stated(a, lang))) == nil
}

// firstUnclaimed lines the sentences up by position and returns the first
// source sentence its answer sentence does not keep the meaning of.
func firstUnclaimed(lang textlang.Lang, source, answer []string) (string, bool) {
	sourceText, answerText := spellingsOf(strings.Join(source, "\n")), spellingsOf(strings.Join(answer, "\n"))
	for at, sentence := range source {
		if !keepsMeaning(lang, answer[at], sentence, answerText, sourceText) {
			return sentence, false
		}
	}
	return "", true
}

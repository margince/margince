// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// onlyDay is the one fact an added deadline sentence may state: a day, with
// or without its year.
var onlyDay = regexp.MustCompile(`^date:(?:\d{4}-)?\d{2}-\d{2}$`)

// judgeAdded decides whether the answer sentences at removed are ones the verb
// may write of its own.
func judgeAdded(in Input, source string, answer []string, removed []int) error {
	for _, at := range removed {
		var problem string
		switch {
		case in.Verb == VerbDeadline:
			problem = deadlineLineProblem(answer[at], in.Language, source)
		case at == 0:
			problem = addedLineProblem(answer[at], in.Language, source, 2)
		default:
			problem = addedLineProblem(answer[at], in.Language, source, 3)
		}
		if problem != "" {
			return fmt.Errorf("the added line %q %s", answer[at], problem)
		}
	}
	return nil
}

// addedLineProblem says what is wrong with a line the model wrote of its own,
// or "" when it is only warmth. A name or a sign-off with a name is no
// sentence, so a line needs minWords words.
func addedLineProblem(line string, lang textlang.Lang, source string, minWords int) string {
	switch {
	case !finished(line):
		return "is not one finished sentence; write no sign-off and no signature"
	case len(strings.Fields(line)) < minWords || signOffShape(line):
		return "is a name or a sign-off; sending adds the sender's own"
	}
	// A weak count is an article such as "einen" in "einen schönen Tag".
	facts := slices.DeleteFunc(specifics.Stated(line, lang), func(fact specifics.Specific) bool { return fact.Weak })
	if len(facts) > 0 {
		return "states " + specifics.Texts(facts) + "; a warm line states no fact"
	}
	switch {
	case promises(lang, line) > 0:
		return "makes a promise; a warm line commits to nothing"
	case inventsName(line, lang, source):
		return "names someone the words do not name"
	}
	return ""
}

// deadlineLineProblem says what is wrong with the one sentence Add a deadline
// writes. It holds one date, no other fact and no name the words do not hold.
func deadlineLineProblem(line string, lang textlang.Lang, source string) string {
	if !finished(line) {
		return "is not one finished sentence"
	}
	if promises(lang, line) > 0 {
		return "makes a promise; it only asks for an answer by a date"
	}
	facts := specifics.Stated(line, lang)
	if len(facts) != 1 || !slices.ContainsFunc(facts[0].Keys, onlyDay.MatchString) {
		return fmt.Sprintf("states %d facts; name exactly one date and nothing else", len(facts))
	}
	// The date's own month word, as in "by December 4", is no name.
	if inventsName(strings.Replace(line, facts[0].Text, " ", 1), lang, source) || addressesUnknown(line, source) {
		return "names someone the words do not name"
	}
	return ""
}

// addressesUnknown reports a deadline sentence that opens by speaking to a
// name the words do not hold: "Mallory, please reply by …". Every word of a
// capitalized run before the comma is judged, so "Mallory Smith" fails when the
// words hold only Smith. A deadline asks; it has no closing whose first word a
// comma would also follow.
func addressesUnknown(line, source string) bool {
	first, _, found := strings.Cut(strings.TrimSpace(line), ",")
	words := strings.Fields(first)
	if !found || len(words) == 0 || slices.ContainsFunc(words, func(w string) bool { return !unicode.IsUpper([]rune(w)[0]) }) {
		return false
	}
	if _, greets := salutation.Opening(first); greets {
		return false
	}
	if len(words) == 1 && discourseOpeners[strings.ToLower(first)] {
		return false
	}
	known := knownNames(source)
	return slices.ContainsFunc(words, func(w string) bool {
		w = strings.TrimRight(w, ".")
		return !known[salutation.FoldName(w)] && !salutation.IsAddressForm(w)
	})
}

// discourseOpeners lead a sentence in with a comma and speak to nobody.
var discourseOpeners = wordSetOf("certainly", "ideally", "finally", "also", "lastly", "otherwise", "meanwhile", "however",
	"please", "kindly", "sure", "so", "now", "then", "thanks", "thank", "yes", "no", "okay", "ok", "well", "great", "sorry",
	"unfortunately", "fortunately", "first", "besides", "again", "hi", "hello", "hey", "bitte", "gerne", "idealerweise",
	"abschließend", "außerdem", "übrigens", "danke", "ja", "nein", "leider", "hallo", "vâng", "dạ")

// finished reports one sentence that ends in a full stop, an exclamation or a
// question mark, which a closing quote or bracket may follow.
func finished(line string) bool {
	line = strings.TrimRightFunc(line, func(r rune) bool { return strings.ContainsRune(`"'”’»)]`, r) })
	return line != "" && !strings.Contains(line, "\n") && strings.ContainsAny(line[len(line)-1:], ".!?")
}

// signOffShape reports a short phrase, a comma and a short capitalized name:
// "Best regards, Peter." in any language, but not "Thanks, talk soon."
func signOffShape(line string) bool {
	before, after, found := strings.Cut(line, ",")
	name := strings.Fields(after)
	if !found || len(strings.Fields(before)) > 2 || len(name) > 2 {
		return false
	}
	return len(name) == 0 || unicode.IsUpper([]rune(name[0])[0])
}

// inventsName reports a capitalized word inside the sentence that the rep's
// words do not hold. German capitalizes every noun, so it has no such check.
func inventsName(line string, lang textlang.Lang, source string) bool {
	if lang == textlang.German {
		return false
	}
	known := knownNames(source)
	for i, word := range strings.Fields(line) {
		word = strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) })
		first := []rune(word)
		if i == 0 || len(first) < 2 || !unicode.IsUpper(first[0]) {
			continue
		}
		if !known[salutation.FoldName(word)] {
			return true
		}
	}
	return false
}

// checkFacts requires the sentences the answer kept to state the facts the
// source states, count for count. A vague amount is no fact, and a German
// article may be added without one. A dropped article still counts as lost.
func checkFacts(lang textlang.Lang, source, kept []string) error {
	wanted := exact(specifics.Stated(strings.Join(source, "\n"), lang))
	written := exact(specifics.Stated(strings.Join(kept, "\n"), lang))
	differ := factsDiffer(wanted, written)
	switch {
	case differ == nil:
		return nil
	case len(differ.lost) > 0:
		return fmt.Errorf("the rewrite lost %s; keep every number, date, day, link and address exactly as written", specifics.Texts(differ.lost))
	}
	return fmt.Errorf("the rewrite added %s; it may state no fact the words do not state", specifics.Texts(differ.added))
}

// difference is the facts one side states that the other does not.
type difference struct{ lost, added []specifics.Specific }

// factsDiffer matches each wanted fact to one written fact, and returns what
// is left on either side. It returns nil when none is.
func factsDiffer(wanted, written []specifics.Specific) *difference {
	written = slices.Clone(written)
	var found difference
	for _, fact := range wanted {
		at := slices.IndexFunc(written, func(other specifics.Specific) bool { return sharesKey(fact, other) })
		if at < 0 {
			found.lost = append(found.lost, fact)
			continue
		}
		written = slices.Delete(written, at, at+1)
	}
	for _, fact := range written {
		if !fact.Weak {
			found.added = append(found.added, fact)
		}
	}
	if len(found.lost) == 0 && len(found.added) == 0 {
		return nil
	}
	return &found
}

func exact(facts []specifics.Specific) []specifics.Specific {
	return slices.DeleteFunc(facts, func(fact specifics.Specific) bool {
		return strings.HasPrefix(fact.Keys[0], specifics.QuantityPrefix)
	})
}

func sharesKey(a, b specifics.Specific) bool {
	return slices.ContainsFunc(a.Keys, func(key string) bool { return slices.Contains(b.Keys, key) })
}

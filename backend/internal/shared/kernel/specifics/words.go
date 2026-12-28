// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

// The facts a sentence states in words instead of figures. They are a
// spelled-out count, a relative day, a time of day and a vague amount, in this
// product's three languages. The general word lists are written without
// diacritics and read folded text, so unaccented Vietnamese matches too. The
// Vietnamese number list vietnameseMarked is written with its marks. It reads
// a text that has marks as written, so the text must come composed (NFC).

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// foldedLetters maps each accented Latin letter of the shipped languages to
// its plain letter.
var foldedLetters = func() map[rune]rune {
	groups := map[rune]string{
		'a': "àáảãạăằắẳẵặâầấẩẫậä", 'e': "èéẻẽẹêềếểễệë", 'i': "ìíỉĩịï", 'o': "òóỏõọôồốổỗộơờớởỡợö",
		'u': "ùúủũụưừứửữựü", 'y': "ỳýỷỹỵ", 'd': "đ",
	}
	folded := map[rune]rune{}
	for plain, accented := range groups {
		for _, r := range accented {
			folded[r] = plain
		}
	}
	return folded
}()

// Fold lower-cases the text and drops its diacritics, as every word list here is written.
func Fold(text string) string {
	text = strings.ReplaceAll(strings.ToLower(text), "ß", "ss")
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if plain, ok := foldedLetters[r]; ok {
			return plain
		}
		return r
	}, text)
}

type atomKind int

const (
	atomUnit atomKind = iota
	atomTeen
	atomTens
	atomHundred
	atomThousand
	atomMillion
	atomTen
	atomConnector
)

// atom is one number word. Weak marks a word that is also an article or a
// common word, so a count of it may appear without being a fact.
type atom struct {
	kind  atomKind
	value int
	weak  bool
}

var englishAtoms = map[string]atom{
	"one": {atomUnit, 1, false}, "two": {atomUnit, 2, false}, "three": {atomUnit, 3, false}, "four": {atomUnit, 4, false},
	"five": {atomUnit, 5, false}, "six": {atomUnit, 6, false}, "seven": {atomUnit, 7, false}, "eight": {atomUnit, 8, false},
	"nine": {atomUnit, 9, false}, "ten": {atomTeen, 10, false}, "eleven": {atomTeen, 11, false}, "twelve": {atomTeen, 12, false},
	"thirteen": {atomTeen, 13, false}, "fourteen": {atomTeen, 14, false}, "fifteen": {atomTeen, 15, false},
	"sixteen": {atomTeen, 16, false}, "seventeen": {atomTeen, 17, false}, "eighteen": {atomTeen, 18, false},
	"nineteen": {atomTeen, 19, false}, "twenty": {atomTens, 20, false}, "thirty": {atomTens, 30, false},
	"forty": {atomTens, 40, false}, "fifty": {atomTens, 50, false}, "sixty": {atomTens, 60, false},
	"seventy": {atomTens, 70, false}, "eighty": {atomTens, 80, false}, "ninety": {atomTens, 90, false},
	"hundred": {atomHundred, 100, false}, "thousand": {atomThousand, 1000, false}, "million": {atomMillion, 1000000, false}, //nolint:goconst // each table spells its own language; a shared constant would hide which table a word is in
	"and": {atomConnector, 0, false},
}

var germanAtoms = map[string]atom{
	"ein": {atomUnit, 1, true}, "eins": {atomUnit, 1, true}, "eine": {atomUnit, 1, true}, "einen": {atomUnit, 1, true},
	"einem": {atomUnit, 1, true}, "einer": {atomUnit, 1, true}, "eines": {atomUnit, 1, true},
	"zwei": {atomUnit, 2, false}, "drei": {atomUnit, 3, false}, "vier": {atomUnit, 4, false}, "funf": {atomUnit, 5, false},
	"sechs": {atomUnit, 6, false}, "sieben": {atomUnit, 7, false}, "acht": {atomUnit, 8, false}, "neun": {atomUnit, 9, false},
	"zehn": {atomTeen, 10, false}, "elf": {atomTeen, 11, false}, "zwolf": {atomTeen, 12, false},
	"dreizehn": {atomTeen, 13, false}, "vierzehn": {atomTeen, 14, false}, "funfzehn": {atomTeen, 15, false},
	"sechzehn": {atomTeen, 16, false}, "siebzehn": {atomTeen, 17, false}, "achtzehn": {atomTeen, 18, false},
	"neunzehn": {atomTeen, 19, false}, "zwanzig": {atomTens, 20, false}, "dreissig": {atomTens, 30, false},
	"vierzig": {atomTens, 40, false}, "funfzig": {atomTens, 50, false}, "sechzig": {atomTens, 60, false},
	"siebzig": {atomTens, 70, false}, "achtzig": {atomTens, 80, false}, "neunzig": {atomTens, 90, false},
	"hundert": {atomHundred, 100, false}, "tausend": {atomThousand, 1000, false},
	"million": {atomMillion, 1000000, false}, "millionen": {atomMillion, 1000000, false},
	"und": {atomConnector, 0, false},
}

var vietnameseAtoms = map[string]atom{
	"mot": {atomUnit, 1, false}, "hai": {atomUnit, 2, false}, "ba": {atomUnit, 3, false}, "bon": {atomUnit, 4, false},
	"lam": {atomUnit, 5, false}, "nam": {atomUnit, 5, false}, "sau": {atomUnit, 6, false}, "bay": {atomUnit, 7, false}, //nolint:goconst // each table spells its own language; a shared constant would hide which table a word is in
	"tam": {atomUnit, 8, false}, "chin": {atomUnit, 9, false}, "muoi": {atomTen, 10, false},
	"tram": {atomHundred, 100, false}, "nghin": {atomThousand, 1000, false}, "ngan": {atomThousand, 1000, false},
	"trieu": {atomMillion, 1000000, false},
}

// vietnameseMarked is the same table spelled with its marks. Folded, "làm",
// "bà", "tạm" and "trạm" are number words; a text written with marks keeps
// them apart.
var vietnameseMarked = map[string]atom{
	"một": {atomUnit, 1, false}, "mốt": {atomUnit, 1, false}, "hai": {atomUnit, 2, false}, "ba": {atomUnit, 3, false},
	"bốn": {atomUnit, 4, false}, "năm": {atomUnit, 5, false}, "lăm": {atomUnit, 5, false}, "sáu": {atomUnit, 6, false},
	"bảy": {atomUnit, 7, false}, "bẩy": {atomUnit, 7, false}, "tám": {atomUnit, 8, false}, "chín": {atomUnit, 9, false},
	"mười": {atomTen, 10, false}, "mươi": {atomTen, 10, false}, "trăm": {atomHundred, 100, false},
	"nghìn": {atomThousand, 1000, false}, "ngàn": {atomThousand, 1000, false}, "triệu": {atomMillion, 1000000, false},
}

// Without their diacritics "sau", "nam" and "bay" are "after", "year" and
// "fly". They count as a number inside one ("hai muoi nam"), and "sau" and
// "bay" also when written with their marks or before a unit. "nam" is a year
// when it stands alone.
var (
	vietnameseNeedsContext = []string{"sau", "nam", "bay"}
	vietnameseUnits        = []string{"ngay", "tuan", "thang", "gio", "phut", "lan", "hoa", "cai", "nguoi"}
)

func standsAlone(token word, next string) bool {
	if !slices.Contains(vietnameseNeedsContext, token.folded) {
		return true
	}
	return token.folded != "nam" && (token.written != token.folded || slices.Contains(vietnameseUnits, next))
}

var germanAtomNames = sortedByLength(germanAtoms)

func sortedByLength(atoms map[string]atom) []string {
	names := make([]string, 0, len(atoms))
	for name := range atoms {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	return names
}

// word is one token as written and as folded. marked says the text it stands
// in carries diacritics anywhere, so its words are read as written.
type word struct {
	written, folded string
	marked          bool
}

func wordsOf(text string) []word {
	var out []word
	marked := false
	for _, written := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) }) {
		token := word{written: strings.ToLower(written), folded: Fold(written)}
		marked = marked || token.written != token.folded
		out = append(out, token)
	}
	for i := range out {
		out[i].marked = marked
	}
	return out
}

// atomsOf reads one token as number words. A German number is one token, so
// "einundzwanzig" splits into ein, und and zwanzig.
func atomsOf(token word, lang textlang.Lang, previous, next string) ([]atom, bool) {
	switch lang { //nolint:exhaustive // every other language reads with the English list
	case textlang.German:
		if token.folded == "und" {
			return nil, false
		}
		if at, ok := germanAtoms[token.folded]; ok {
			if at.weak && next == "paar" {
				return nil, false
			}
			return []atom{at}, true
		}
		return decomposeGerman(token.folded)
	case textlang.Vietnamese:
		table, key := vietnameseAtoms, token.folded
		if token.marked {
			table, key = vietnameseMarked, token.written
		}
		at, ok := table[key]
		return []atom{at}, ok
	}
	at, ok := englishAtoms[token.folded]
	if !ok {
		return nil, false
	}
	if token.folded == "one" && (slices.Contains(oneBefore, previous) || slices.Contains(oneAfter, next)) {
		return nil, false
	}
	return []atom{at}, true
}

// "one" is no count in "the one we sent", "no one" or "one another".
var (
	oneBefore = []string{"the", "no", "any", "every", "some", "this", "that", "which", "each"}
	oneAfter  = []string{"we", "i", "you", "they", "he", "she", "who", "that", "which", "another", "s"}
)

// decomposeGerman splits a token into number words, longest first. It decides
// each position once, from the end. "vierzehn" also reads as "vier"+"zehn", so
// trying every split is exponential in a member's text.
func decomposeGerman(token string) ([]atom, bool) {
	// head[i] is the word that starts a full split of token[i:], or "".
	head := make([]string, len(token))
	splits := func(i int) bool { return i == len(token) || head[i] != "" }
	for i := len(token) - 1; i >= 0; i-- {
		for _, name := range germanAtomNames {
			if strings.HasPrefix(token[i:], name) && splits(i+len(name)) {
				head[i] = name
				break
			}
		}
	}
	if !splits(0) {
		return nil, false
	}
	var atoms []atom
	for i := 0; i < len(token); i += len(head[i]) {
		at := germanAtoms[head[i]]
		at.weak = false
		atoms = append(atoms, at)
	}
	return atoms, true
}

// run is the number the words read so far make.
type run struct {
	total, current, pending int
	words                   []string
	atoms                   int
	weakOnly                bool
	unitFirst               bool
}

func (r *run) empty() bool { return r.atoms == 0 }

// joins reports whether the atom goes on the number read so far. Teens and
// tens only follow a full hundred, so "ten and twenty" stays two counts.
func (r *run) joins(at atom) bool {
	switch at.kind {
	case atomConnector:
		return !r.empty()
	case atomUnit:
		return r.pending == 0
	case atomTeen:
		return r.pending == 0 && r.current%100 == 0
	case atomTens:
		return r.current%100 == 0 && (r.pending == 0 || r.unitFirst)
	case atomTen:
		return r.current%100 == 0
	}
	return true
}

// take adds one atom, or reports false when the atom starts a new number.
func (r *run) take(at atom) bool {
	if !r.joins(at) {
		return false
	}
	switch at.kind {
	case atomConnector:
		return true
	case atomUnit:
		r.pending = at.value
	case atomTeen, atomTens:
		r.current += at.value
	case atomTen:
		r.current += max(r.pending, 1) * 10
		r.pending = 0
	case atomHundred:
		r.current += max(r.pending, 1) * 100
		r.pending = 0
	case atomThousand, atomMillion:
		r.total += max(r.current+r.pending, 1) * at.value
		r.current, r.pending = 0, 0
	}
	r.atoms++
	return true
}

func (r *run) value() int { return r.total + r.current + r.pending }

// spelledCounts reads every number written in words, one entry per occurrence.
func spelledCounts(text string, lang textlang.Lang) []Specific {
	tokens := wordsOf(text)
	var found []Specific
	current := run{unitFirst: lang == textlang.German}
	flush := func() {
		if !current.empty() {
			found = append(found, Specific{
				Text: strings.Join(current.words, " "),
				Keys: []string{fmt.Sprintf("num:%d", current.value())},
				Weak: current.weakOnly,
			})
		}
		current = run{unitFirst: lang == textlang.German}
	}
	for i, token := range tokens {
		previous, next := "", ""
		if i > 0 {
			previous = tokens[i-1].folded
		}
		if i+1 < len(tokens) {
			next = tokens[i+1].folded
		}
		atoms, ok := countAtoms(tokens, i, lang, previous, next, current.empty())
		if !ok {
			flush()
			continue
		}
		single := len(atoms) == 1 && atoms[0].weak
		for _, at := range atoms {
			if !current.take(at) {
				flush()
				current.take(at)
			}
		}
		current.words = append(current.words, token.written)
		current.weakOnly = single && current.atoms == 1
	}
	flush()
	return found
}

// countAtoms reads token i as part of a spelled count. A Vietnamese number word
// needs context to start a count, and a connector only joins two numbers.
func countAtoms(tokens []word, i int, lang textlang.Lang, previous, next string, fresh bool) ([]atom, bool) {
	token := tokens[i]
	atoms, ok := atomsOf(token, lang, previous, next)
	if !ok {
		return nil, false
	}
	if lang == textlang.Vietnamese && fresh && !standsAlone(token, next) {
		return nil, false
	}
	if len(atoms) == 1 && atoms[0].kind == atomConnector && (fresh || !nextIsNumber(tokens[i+1:], lang)) {
		return nil, false
	}
	return atoms, true
}

func nextIsNumber(rest []word, lang textlang.Lang) bool {
	if len(rest) == 0 {
		return false
	}
	atoms, ok := atomsOf(rest[0], lang, "", "")
	return ok && atoms[0].kind != atomConnector
}

// DayWords is the alternation of words that name a day, in every shipped
// language at once, written for Fold'ed text.
const DayWords = `today|tomorrow|tonight|yesterday|weekend|monday|tuesday|wednesday|thursday|friday|saturday|sunday|` +
	`(?:next|last|this|coming)\s+(?:week|month|year|weekend)|` +
	`heute|gestern|ubermorgen|wochenende|montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonnabend|sonntag|` +
	`(?:nachste|naechste|kommende|folgende|vorige|letzte|diese)[nmrs]?\s+(?:woche|monat|jahr|wochenende)|` +
	`hom nay|hom qua|ngay mai|tuan (?:sau|toi|nay|truoc)|thang (?:sau|toi|nay|truoc)|nam (?:sau|toi|ngoai|nay)|cuoi tuan|` +
	`thu (?:hai|ba|tu|nam|sau|bay)|chu nhat`

// The words that name a day, a time of day or a vague amount. They are matched
// on folded text in every shipped language at once. A reply may carry a foreign
// greeting, and none of the three collides with another's prose.
var (
	dayWords       = regexp.MustCompile(`\b(?:` + DayWords + `)\b`)
	germanTomorrow = regexp.MustCompile(`\bmorgen\b`)
	greetingBefore = []string{"guten", "schonen", "einen", "am", "jeden", "diesen", "den", "gut"}
	timeWords      = regexp.MustCompile(`\b(?:noon|midday|midnight|o'?clock|mittag|mitternacht|uhr|trua|nua dem)\b`)
	quantityWords  = regexp.MustCompile(`\b(?:couple|dozen|few|several|handful|paar|mehrere|einige|dutzend|vai)\b`)
)

func worded(text string) []Specific {
	text = Fold(text)
	var found []Specific
	for _, span := range dayWords.FindAllString(text, -1) {
		found = append(found, Specific{Text: span, Keys: []string{"day:" + strings.Join(strings.Fields(span), " ")}})
	}
	for _, at := range germanTomorrow.FindAllStringIndex(text, -1) {
		previous := strings.Fields(text[:at[0]])
		if len(previous) > 0 && slices.Contains(greetingBefore, previous[len(previous)-1]) {
			continue
		}
		found = append(found, Specific{Text: "morgen", Keys: []string{"day:morgen"}})
	}
	for _, span := range timeWords.FindAllString(text, -1) {
		found = append(found, Specific{Text: span, Keys: []string{"time:" + span}})
	}
	for _, span := range quantityWords.FindAllString(text, -1) {
		found = append(found, Specific{Text: span, Keys: []string{QuantityPrefix + span}})
	}
	return found
}

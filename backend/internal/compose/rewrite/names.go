// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"slices"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// keepsMeaning reports whether a kept answer sentence says what its source
// sentence says. The stems match (claims), it keeps the same names, it
// negates the same number of times, and it adds no promise and drops none. It
// keeps an obligation as binding as written (commitmentLost). answerText and
// sourceText are the whole bodies, which show a first word to be a name.
func keepsMeaning(lang textlang.Lang, answer, source string, answerText, sourceText spellings) bool {
	return claims(lang, answer, source) &&
		specifics.Negations(answer, lang) == specifics.Negations(source, lang) &&
		!promisesUnbacked(lang, answer, []string{source}) &&
		!commitmentLost(lang, source, []string{answer}) &&
		keepsNames(lang, answer, source, answerText, sourceText)
}

// keepsNames reports an answer sentence that names whom its source names. A
// first word read as a name only because a present tense follows it may stay
// unnamed, as "Budget covers it" becomes "It covers it". It may not be added.
func keepsNames(lang textlang.Lang, answer, source string, answerText, sourceText spellings) bool {
	said := nameStems(lang, answer, answerText, sourceText, true)
	sure := nameStems(lang, source, sourceText, answerText, false)
	likely := nameStems(lang, source, sourceText, answerText, true)
	return subset(sure, said) && subset(said, likely)
}

func subset(a, b map[string]bool) bool {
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

// vietnamesePronouns open a sentence before a tense marker and name nobody.
var vietnamesePronouns = wordSetOf("họ", "anh", "chị", "em", "ông", "bà", "cô", "chú", "bạn", "mình", "nó", "ai", "ta",
	"đây", "đó", "này")

// vietnameseMarkers mark tense or aspect, and follow the subject they open with.
var vietnameseMarkers = wordSetOf("đã", "sẽ", "đang", "vừa", "mới", "chưa", "từng", "sắp")

// germanStrongPast are common strong past forms, which take no "-te" ending.
var germanStrongPast = wordSetOf("kam", "ging", "rief", "schrieb", "bat", "sprach", "sah", "gab", "nahm", "fand", "blieb",
	"traf", "las", "fuhr", "flog", "lief", "stand", "saß", "hielt", "trug", "bekam", "erhielt", "verlor", "gewann",
	"entschied", "unterschrieb", "verließ", "begann", "half", "lag", "zog", "bot", "schlug", "wusste")

// englishIrregularPast are common past forms that take no "-ed" ending.
var englishIrregularPast = wordSetOf("went", "came", "saw", "took", "gave", "got", "made", "said", "told", "sent", "met",
	"left", "brought", "bought", "sold", "paid", "wrote", "spoke", "found", "kept", "held", "began", "won", "lost",
	"chose", "felt", "heard", "knew", "thought", "ran", "drove", "flew", "forgot", "stood", "became", "ate", "understood",
	"built", "caught", "taught", "meant", "spent", "sat", "led", "rang", "broke", "fell", "grew", "threw", "drew", "wore",
	"fought", "sought", "dealt", "lent", "withdrew", "forgave", "overtook", "woke", "rode", "struck")

// englishOpeners open a sentence before a verb and name nobody.
var englishOpeners = wordSetOf("the", "a", "an", "my", "your", "our", "his", "her", "its", "their", "no", "every", "each",
	"all", "some", "any", "please", "kindly", "someone", "somebody", "something", "everyone", "everybody", "everything",
	"nobody", "nothing", "anyone", "anybody", "anything", "none", "both", "many", "few", "most", "several", "another",
	"others", "one")

// germanDeterminers precede a noun, so the capitalized word after one is no name.
var germanDeterminers = wordSetOf("der", "die", "das", "den", "dem", "des", "ein", "eine", "einen", "einem", "einer",
	"eines", "mein", "meine", "meinen", "meinem", "meiner", "dein", "deine", "deinen", "deinem", "deiner", "unser",
	"unsere", "unseren", "unserem", "unserer", "euer", "eure", "kein", "keine", "keinen", "keinem", "keiner", "dieser",
	"diese", "dieses", "diesen", "diesem", "jede", "jeder", "jedes", "jeden", "zum", "zur", "im", "am", "vom", "beim",
	"ins", "ans", "viele", "alle", "einige", "mehrere", "etwas", "viel", "wenig")

// germanPronouns are capitalized by politeness and name nobody.
var germanPronouns = wordSetOf("sie", "ihnen", "ihr", "ihre", "ihren", "ihrem", "ihrer", "ihres")

// germanAdverbs open a sentence before its verb, as German puts the verb second,
// and name nobody: "Danach kam Anna".
var germanAdverbs = wordSetOf("danach", "anschließend", "dann", "gestern", "vorgestern", "heute", "morgen", "jetzt", "nun",
	"später", "zuerst", "zunächst", "damals", "vorher", "bereits", "schon", "leider", "außerdem", "deshalb", "deswegen",
	"daher", "trotzdem", "zudem", "inzwischen", "mittlerweile", "seitdem", "zuletzt", "endlich", "gerade", "kürzlich",
	"neulich", "schließlich", "plötzlich", "daraufhin", "dort", "hier", "da", "so", "auch", "noch", "erst", "bald",
	"sofort", "gleich", "hoffentlich", "vielleicht", "natürlich", "dabei", "darauf", "dafür", "somit", "also")

var germanNounEndings = []string{"ung", "keit", "heit", "schaft", "tion", "ität", "nis", "ment", "chen", "lein", "ismus", "ion", "tur"}

func wordSetOf(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}
	return set
}

// nameStems returns the stems of the names in a sentence. A capitalized word
// inside the sentence is a name, except a German noun. The first word follows
// opensWithName.
func nameStems(lang textlang.Lang, sentence string, own, other spellings, presentTense bool) map[string]bool {
	words := strings.Fields(withoutMarkup(sentence))
	names := map[string]bool{}
	for i, raw := range words {
		word := lettersOf(raw)
		runes := []rune(word)
		lower := strings.ToLower(word)
		if len(runes) < 2 || !unicode.IsUpper(runes[0]) || isAcronym(runes) || speakerI(lower) {
			continue
		}
		isName := false
		switch {
		case i == 0:
			isName = opensWithName(lang, words, own, other, presentTense)
		case lang == textlang.German:
			isName = !germanNoun(lower, words, i)
		default:
			isName = true
		}
		if isName {
			names[withoutPossessive(lower)] = true
		}
	}
	return names
}

// opensWithName reports a first word that is a name. It is one when a helper verb
// follows it, or when its own body capitalizes it inside a sentence. A past tense
// or a Vietnamese tense marker after it makes it a name too. With presentTense, an
// English present tense does as well. Neither body may write it in lower case then.
func opensWithName(lang textlang.Lang, words []string, own, other spellings, presentTense bool) bool {
	stem := withoutPossessive(strings.ToLower(lettersOf(words[0])))
	if opensWithoutName(lang, stem) {
		return false
	}
	if own.capitalizedInside[stem] || startsWithName(words[0], words) {
		return true
	}
	acts := actsAfterOpening(lang, stem, words) || presentTense && englishActsNow(lang, stem, words)
	return acts && !own.asWritten[stem] && !other.asWritten[stem]
}

func withoutPossessive(lower string) string {
	return strings.TrimSuffix(strings.TrimSuffix(lower, "'s"), "\u2019s")
}

// opensWithoutName reports a first word that names nobody whatever follows
// it: "Someone's car", "Gestern ist Anna gekommen", "Der hat angerufen".
// Vietnamese skips the English and German tables, as "An" and "My" are
// Vietnamese names.
func opensWithoutName(lang textlang.Lang, stem string) bool {
	return pronouns[stem] || discourseOpeners[stem] || lang != textlang.Vietnamese &&
		(englishOpeners[stem] || germanAdverbs[stem] || germanDeterminers[stem] || germanPronouns[stem])
}

// withoutMarkup drops a list marker and the marks before the first word, so
// "- Call Anna" and "## Next steps" open with their first word.
func withoutMarkup(sentence string) string {
	return strings.TrimLeftFunc(listItem.ReplaceAllString(sentence, ""), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// speakerI reports "I'm", "I'll" and the other forms of "I", which are
// always capitalized and name nobody.
func speakerI(lower string) bool {
	return strings.HasPrefix(lower, "i'") || strings.HasPrefix(lower, "i\u2019")
}

// inventedName returns a name the answer writes that no word of the source
// holds, in any case, or "". An unknown first word counts when a present
// tense follows it, as in "Mallory sends the offer". German capitalizes
// every noun, so there a word counts only when it looks like no noun.
func inventedName(lang textlang.Lang, source, answer string) string {
	known := knownNames(source)
	answerText, sourceText := spellingsOf(answer), spellingsOf(source)
	for _, sentence := range sentencesOf(answer) {
		for stem := range nameStems(lang, sentence, answerText, sourceText, true) {
			if !known[salutation.FoldName(stem)] && (lang != textlang.German || !germanCommonNoun(stem)) {
				return stem
			}
		}
	}
	return ""
}

// englishActsNow reports a capitalized English opener that a present tense
// follows, as in "Mallory sends". An opener with a noun ending, as in
// "Delivery takes", is none.
func englishActsNow(lang textlang.Lang, opener string, words []string) bool {
	if lang != textlang.English || len(words) < 2 || !unicode.IsUpper([]rune(words[0])[0]) {
		return false
	}
	next := words[1]
	if !unicode.IsLower([]rune(next)[0]) || len(next) < 4 || !strings.HasSuffix(next, "s") || strings.HasSuffix(next, "ss") {
		return false
	}
	return !slices.ContainsFunc(englishNounEndings, func(ending string) bool { return strings.HasSuffix(opener, ending) })
}

// englishNounEndings mark a noun and almost never a name; -er, -or and -ary
// are left out for Peter, Victor and Mary.
var englishNounEndings = []string{
	"ing", "tion", "sion", "ment", "ness", "ity", "ance", "ence", "ery", "ure", "age", "ship", "dom", "ism", "ics",
}

// germanCommonNoun reports a German noun by its ending, plural included, or a
// common noun a rewrite adds without an article: "Vielen Dank", "Bei Fragen".
func germanCommonNoun(lower string) bool {
	for _, form := range []string{lower, strings.TrimSuffix(lower, "en"), strings.TrimSuffix(lower, "n"), strings.TrimSuffix(lower, "e"), strings.TrimSuffix(lower, "s")} {
		if hasGermanNounEnding(form) || germanArticleFreeNouns[form] {
			return true
		}
	}
	return false
}

var germanArticleFreeNouns = wordSetOf("dank", "gruß", "grüß", "frage", "hilfe", "antwort", "info", "zeit", "freude",
	"interesse", "termin", "woche", "tag", "montag", "dienstag", "mittwoch", "donnerstag", "freitag", "samstag", "sonntag",
	"angebot", "vertrag", "unterlage", "rückfrage", "bescheid", "anhang", "rechnung", "preis", "kunde", "team", "herr",
	"frau", "mail", "e-mail", "nachricht", "anruf", "gespräch")

func isAcronym(runes []rune) bool {
	return !slices.ContainsFunc(runes, unicode.IsLower)
}

func hasGermanNounEnding(lower string) bool {
	return slices.ContainsFunc(germanNounEndings, func(ending string) bool { return strings.HasSuffix(lower, ending) })
}

func germanNoun(lower string, words []string, at int) bool {
	if germanPronouns[lower] || hasGermanNounEnding(lower) {
		return true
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

// spellings are the ways one body writes its words. It is read once per body:
// looking each sentence's opener up in the text would cost the square of it.
type spellings struct {
	// capitalizedInside are words, in lower case, that the body capitalizes
	// where they are not the first of their sentence. A list marker is no word.
	capitalizedInside map[string]bool
	// asWritten are the body's words as they stand. A stem is lower case, so
	// finding one here means the body writes it so.
	asWritten map[string]bool
}

func spellingsOf(text string) spellings {
	found := spellings{capitalizedInside: map[string]bool{}, asWritten: map[string]bool{}}
	for _, sentence := range sentencesOf(text) {
		for i, raw := range strings.Fields(withoutMarkup(sentence)) {
			word := lettersOf(raw)
			if i > 0 && word != "" && unicode.IsUpper([]rune(word)[0]) {
				found.capitalizedInside[withoutPossessive(strings.ToLower(word))] = true
			}
		}
	}
	for raw := range strings.FieldsSeq(text) {
		found.asWritten[lettersOf(raw)] = true
	}
	return found
}

func lettersOf(raw string) string {
	return strings.TrimFunc(raw, func(r rune) bool { return !unicode.IsLetter(r) })
}

// actsAfterOpening reports an opening word that a verb follows, as a subject
// is: "Anna joined", "Anna meldete sich", "Lan đã gọi". Only forms a language
// marks are seen, so "Lan gọi" without a marker is not.
func actsAfterOpening(lang textlang.Lang, lower string, words []string) bool {
	if len(words) < 2 {
		return false
	}
	next := strings.TrimFunc(words[1], func(r rune) bool { return !unicode.IsLetter(r) })
	if next == "" || !unicode.IsLower([]rune(next)[0]) {
		return false
	}
	switch lang {
	case textlang.English:
		return len(next) > 3 && strings.HasSuffix(next, "ed") || englishIrregularPast[next]
	case textlang.German:
		return germanActsInPast(lower, next)
	case textlang.Vietnamese:
		return vietnameseMarkers[next] && !vietnamesePronouns[lower]
	}
	return false
}

// germanActsInPast reports a German opener that a past form follows, and that
// is no noun by its ending.
func germanActsInPast(lower, next string) bool {
	weakPast := len(next) > 3 && strings.HasSuffix(next, "te") && next != "bitte"
	return (weakPast || germanStrongPast[next]) && !hasGermanNounEnding(lower)
}

// startsWithName reports an opening word that a helper verb, "and" or a
// possessive follows. A comma after it counts too, as in "Anna, please".
func startsWithName(raw string, words []string) bool {
	if strings.HasSuffix(raw, ",") || strings.HasSuffix(raw, "'s") || strings.HasSuffix(raw, "\u2019s") {
		return true
	}
	return len(words) > 1 && nameFollowers[strings.ToLower(words[1])]
}

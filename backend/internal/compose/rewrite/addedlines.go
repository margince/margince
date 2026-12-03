// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/margince/margince/backend/internal/compose/readerrendering"
	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/stateddeadline"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// What a tone verb or Add a deadline may write of its own. One answer sentence,
// in order, must claim each sentence of the rep's words. Whatever the answer
// holds beyond them is one of these:
//
//	Warmer:   one greeting word, one opening sentence right after the greeting,
//	          one closing sentence at the end.
//	Deadline: one sentence with one date.
//	More formal and every other verb: nothing.
//
// An added sentence states no fact (specifics.Stated). The facts the claimed
// sentences state are the rep's, count for count.

// languageWords guard an opt-out, a consent or a deadline, and the promises an
// added line may not make. All match on lower-cased text.
type languageWords struct {
	promise, softeners, force *regexp.Regexp
	// asks is a helper that opens a question, as in "Will you send it?". It
	// asks the reader and promises nothing. nil where word order cannot tell.
	asks *regexp.Regexp
	// functions are the prepositions, articles, conjunctions and helper verbs.
	// A changed day keeps its "on" and a changed duty its "be", so they back no
	// promise.
	functions map[string]bool
}

var wordLists = map[textlang.Lang]languageWords{
	textlang.English: {
		promise:   regexp.MustCompile(`\b(?:will|shall|won't|going to|gonna|intends? to|intending to|planning to|(?:i|we|they) plan to|promise|guarantee|commit|assure)\b|['’]ll\b`),
		softeners: regexp.MustCompile(`\b(?:when convenient|at your convenience|whenever you|when you have a moment|when you get a chance|if you have time|no rush|no hurry|when possible|if possible|when you can)\b`),
		force:     regexp.MustCompile(`unsubscrib|opt[ -]out|\bstop\b|cancel|withdraw|consent|gdpr|do not contact|immediately|\basap\b|urgent|deadline|no later than|at the latest|without delay|right away`),
		asks:      regexp.MustCompile(`\b(?:will|shall|won't|won’t)\s+(?:you|we|they|he|she|it|i)\b`),
		functions: wordSetOf("a", "an", "as", "at", "by", "from", "if", "in", "into", "of", "on", "onto", "or", "per", "to", "via",
			"am", "is", "be", "been", "being", "were", "has", "had"),
	},
	textlang.German: {
		promise:   regexp.MustCompile(`\b(?:werde|werden|wirst|werdet|verspreche|versprechen|garantiere|verpflichte)\b`),
		softeners: regexp.MustCompile(`wenn es passt|bei gelegenheit|wenn du zeit hast|wenn sie zeit haben|ohne eile|wenn möglich`),
		force:     regexp.MustCompile(`abmeld|austrag|widerruf|einwilligung|dsgvo|nicht kontaktieren|\bstopp\b|sofort|umgehend|dringend|\bfrist\b|spätestens|unverzüglich`),
		functions: wordSetOf("am", "an", "auf", "aus", "bei", "beim", "bis", "dem", "den", "des", "ein", "einem", "einen",
			"einer", "eines", "im", "in", "ins", "nach", "oder", "um", "vom", "von", "zu", "zum", "zur",
			"sein", "bin", "bist", "sind", "seid", "habe", "hast", "hat", "haben", "habt"),
	},
	textlang.Vietnamese: {
		// \b knows only ASCII letters, so it never closes after the ẽ of "sẽ".
		promise:   regexp.MustCompile(`(?:^|\P{L})sẽ(?:\P{L}|$)|\bhứa\b|đảm bảo|cam kết`),
		softeners: regexp.MustCompile(`khi tiện|khi rảnh|không vội|khi nào`),
		force:     regexp.MustCompile(`hủy đăng ký|huỷ đăng ký|ngừng|rút lại|ngay lập tức|\bgấp\b|khẩn|hạn chót|chậm nhất|\bxóa\b|\bxoá\b`),
		// "vào", "ở", "đến" and "tới" are verbs as well, so they stay content.
		functions: wordSetOf("các", "hoặc", "lúc", "những", "tại", "trong", "từ", "và", "với", "là", "đang"),
	},
}

func wordsFor(lang textlang.Lang) languageWords {
	if list, ok := wordLists[lang]; ok {
		return list
	}
	return wordLists[textlang.English]
}

func promises(lang textlang.Lang, text string) int {
	return len(wordsFor(lang).promise.FindAllString(withoutNonPromises(lang, text), -1))
}

// promiseContent is a sentence's content stems without its promise words.
// Its function words go too, as the "on" of a changed day, unless they are all
// it holds: "I will be there." is still read with "be".
func promiseContent(lang textlang.Lang, sentence string) map[string]bool {
	words := wordsFor(lang)
	said := contentStems(words.promise.ReplaceAllString(withoutNonPromises(lang, sentence), " "))
	content := maps.Clone(said)
	maps.DeleteFunc(content, func(stem string, _ bool) bool { return words.functions[stem] })
	if len(content) > 0 {
		return content
	}
	return said
}

// germanBecome is a form of "werden" and the rest of its clause.
var germanBecome = regexp.MustCompile(`\b(?:werde|werden|wirst|werdet)\b[^,.;:!?]*`)

// withoutNonPromises is text in lower case without the helpers that promise
// nothing. One opens a question: "Will you send it?". The other is a German
// passive, a "werden" whose clause ends on a past participle.
func withoutNonPromises(lang textlang.Lang, text string) string {
	lowered := strings.ToLower(text)
	if asks := wordsFor(lang).asks; asks != nil {
		lowered = asks.ReplaceAllStringFunc(lowered, func(ask string) string {
			words := strings.Fields(ask)
			return " " + words[len(words)-1]
		})
	}
	if lang == textlang.German {
		lowered = germanBecome.ReplaceAllStringFunc(lowered, func(clause string) string {
			words := strings.Fields(clause)
			if last := words[len(words)-1]; len(words) > 1 && germanParticiple(last) {
				return strings.Join(words[1:], " ")
			}
			return clause
		})
	}
	return lowered
}

// germanParticiple reports a past participle by its form: "bearbeitet",
// "verschickt", "geschrieben". An infinitive ends in -en without ge-, except
// the common verbs whose stem starts with ge-.
func germanParticiple(word string) bool {
	return strings.HasSuffix(word, "t") ||
		strings.HasPrefix(word, "ge") && strings.HasSuffix(word, "en") && len(word) > 6 && !germanGeInfinitives[word]
}

// germanGeInfinitives are the verbs whose stem starts with ge-. A weak one
// forms its participle in -t; a strong one, such as gefallen, takes "sein" and
// so has no "werden" passive.
var germanGeInfinitives = wordSetOf("genehmigen", "gewährleisten", "gewähren", "gestalten", "gewinnen", "genießen",
	"gehören", "gelingen", "gebrauchen", "gehorchen", "gestatten", "gefährden", "gewöhnen", "genügen", "gedenken",
	"gestehen", "geschehen", "gelangen", "geleiten", "gebieten", "gefallen", "geraten", "gewichten", "gebären",
	"gefrieren", "genesen", "geloben", "gebühren")

// promiseClauses are the clauses of a sentence that promise (boundClauses).
func promiseClauses(lang textlang.Lang) func(string) []string {
	return func(sentence string) []string {
		// A negated continuation stays promised: "I will send it and not charge you".
		return boundClauses(lang, sentence, func(clause string) bool { return promises(lang, clause) > 0 }, nil)
	}
}

// promisesUnbacked reports an answer sentence whose promised clauses the
// promises of source do not back by their content (clausesBacked,
// promiseContent). So "on Monday" does
// not reword "on Friday", and a promise left with no content, as "I will.", is
// backed by any promise. A plain statement stays one: "We ship on Friday"
// never becomes "We shall ship".
func promisesUnbacked(lang textlang.Lang, answer string, source []string) bool {
	bound := promiseClauses(lang)
	clauses := bound(answer)
	return len(clauses) > 0 && !clausesBacked(clauses, func(text string) map[string]bool { return promiseContent(lang, text) }, source, bound)
}

// promiseDropped reports a source sentence whose promised clauses the answers
// lose: "I will send it" never becomes "I send it". The answers' promises keep
// them as clausesBacked reads it. An answer
// promise with content also keeps it as a shorter form, when the clause holds
// most of its words. A plan counts as a promise both ways.
func promiseDropped(lang textlang.Lang, source string, answers []string) bool {
	bound := promiseClauses(lang)
	clauses := bound(source)
	content := func(text string) map[string]bool { return promiseContent(lang, text) }
	if len(clauses) == 0 || clausesBacked(clauses, content, answers, bound) {
		return false
	}
	for _, clause := range clauses {
		if !backedBy(content(clause), answers, bound) && !shortenedIn(lang, clause, answers) {
			return true
		}
	}
	return false
}

// shortenedIn reports an answer promise with content that the promised clause
// backs on its own, as "I will go." shortens "I will go to Berlin.".
func shortenedIn(lang textlang.Lang, clause string, answers []string) bool {
	for _, answer := range answers {
		for _, kept := range promiseClauses(lang)(answer) {
			content := promiseContent(lang, kept)
			if len(content) > 0 && backedBy(content, []string{clause}, asBound) {
				return true
			}
		}
	}
	return false
}

// contentStems are a text's stems as everyStem keeps them, without its
// pronouns. "She will call you" does not reword "She will ship the offer".
func contentStems(text string) map[string]bool {
	said := everyStem(text)
	maps.DeleteFunc(said, func(stem string, _ bool) bool { return pronounStem(stem) })
	return said
}

// everyStem is stems with the short words kept and the stop words dropped. A
// promise is often all short words, as "I will do it.", and stems would leave
// nothing of it to compare. A polite word such as "please" adds no content.
func everyStem(text string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !stopWords[word] {
			out[textcut.Runes(word, 5)] = true
		}
	}
	return out
}

func pronounStem(stem string) bool {
	return pronouns[stem] || germanPronouns[stem] || vietnamesePronouns[stem] || promisePronouns[stem]
}

// promisePronouns are the object and possessive pronouns, as everyStem counts
// them, which the opening pronoun sets leave out.
var promisePronouns = everyStem("me us him her them my his its their mine ours yours hers theirs mich dich uns euch " +
	"mir dir ihm ihn sich mein meine meinen meinem meiner dein deine deinen deinem deiner seine seinen seinem " +
	"seiner unser unsere unseren unserem unserer euer eure euren eurem eurer")

// aligned reports a verb whose answer is read sentence by sentence against the
// rep's words. Polish and Shorter join and split sentences freely.
func aligned(verb Verb) bool {
	return verb == VerbWarmer || verb == VerbFormal || verb == VerbDeadline
}

// checkRewordedWhole refuses a Polish or Shorter answer that names someone or
// promises something the rep's words do not. It also refuses one that drops a
// promise or an obligation they make. An aligned verb judges this sentence by sentence
// instead, in keepsMeaning. The subject and the body are read as one text, so
// a name may move from one to the other.
func checkRewordedWhole(in Input, source string, answer Reply) error {
	if aligned(in.Verb) {
		return nil
	}
	sourceSentences := sentencesOf(source)
	var answerSentences []string
	for _, section := range []string{answer.Subject, answer.Body} {
		if name := inventedName(in.Language, source, section); name != "" {
			return fmt.Errorf("the rewrite names %q, whom the words do not name", name)
		}
		answerSentences = append(answerSentences, sentencesOf(section)...)
	}
	for _, sentence := range answerSentences {
		if promisesUnbacked(in.Language, sentence, sourceSentences) {
			return fmt.Errorf("the sentence %q makes a promise the words do not make", sentence)
		}
	}
	for _, sentence := range sourceSentences {
		if commitmentLost(in.Language, sentence, answerSentences) {
			return fmt.Errorf("the rewrite weakened %q; keep each promise and each must as binding as written", sentence)
		}
	}
	return nil
}

// checkAddedLines judges the body of a tone rewrite or a deadline. It returns
// the lines the answer added, which the length bound discounts. Polish and
// Shorter are left to that bound alone.
func checkAddedLines(in Input, source, answer string) (readerrendering.Added, error) {
	if !aligned(in.Verb) {
		return readerrendering.Added{}, nil
	}
	if strings.TrimSpace(source) == "" || strings.TrimSpace(answer) == "" {
		return readerrendering.Added{}, nil
	}
	sourceGreeting, sourceRest := splitGreeting(source)
	answerRest := answer
	if sourceGreeting != "" {
		var answerGreeting string
		answerGreeting, answerRest = splitGreeting(answer)
		if err := checkGreeting(in.Language, sourceGreeting, answerGreeting); err != nil {
			return readerrendering.Added{}, err
		}
	}
	if in.Verb != VerbDeadline {
		if err := checkForce(in.Language, source, answer); err != nil {
			return readerrendering.Added{}, err
		}
	}
	return alignAndJudge(in, source, sentencesOf(sourceRest), sentencesOf(answerRest))
}

// alignAndJudge finds the way of reading the answer that fits the verb. Each
// source sentence is claimed in order by one answer sentence, and every other
// sentence is one the verb may write. The error is the most telling of the
// readings it tried.
func alignAndJudge(in Input, sourceText string, source, answer []string) (readerrendering.Added, error) {
	var countErr, lostErr, addedErr, factErr error
	for _, removed := range removalsFor(in, sourceText, len(answer)) {
		kept := without(answer, removed)
		if len(kept) != len(source) {
			countErr = countError(in.Verb, len(source), len(answer))
			continue
		}
		if lost, ok := firstUnclaimed(in.Language, source, kept); !ok {
			lostErr = fmt.Errorf("the rewrite lost or changed the sentence %q; keep what each sentence says", lost)
			continue
		}
		if err := judgeAdded(in, sourceText, answer, removed); err != nil {
			addedErr = err
			continue
		}
		if err := checkFacts(in.Language, source, kept); err != nil {
			factErr = err
			continue
		}
		added := readerrendering.Added{Sentences: len(removed)}
		for _, at := range removed {
			added.Runes += len([]rune(answer[at]))
		}
		return added, nil
	}
	return readerrendering.Added{}, errors.Join(firstError(factErr, addedErr, lostErr, countErr))
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func countError(verb Verb, source, answer int) error {
	if verb == VerbDeadline && answer == source {
		return errors.New("the rewrite adds no deadline; add one sentence that asks for an answer by a named date")
	}
	return fmt.Errorf("the rewrite has %d sentences where the words have %d; keep each sentence and %s",
		answer, source, allowanceFor(verb))
}

func allowanceFor(verb Verb) string {
	switch verb {
	case VerbWarmer:
		return "add at most one opening and one closing line"
	case VerbDeadline:
		return "add one deadline sentence and nothing else"
	}
	return "add no sentence of your own"
}

// removalsFor lists the sets of answer sentences, by position, the verb may
// have written itself, fewest first.
func removalsFor(in Input, source string, answers int) [][]int {
	none := [][]int{nil}
	switch in.Verb {
	case VerbWarmer:
		if answers < 2 {
			return none
		}
		return append(none, []int{0}, []int{answers - 1}, []int{0, answers - 1})
	case VerbDeadline:
		var one [][]int
		for at := range answers {
			one = append(one, []int{at})
		}
		switch deadlineHeld(in.Today, in.Subject+"\n"+source) {
		case heldDated:
			return none
		case heldInWords:
			return append(none, one...)
		}
		return one
	}
	return none
}

// held is how firmly a draft already asks for an answer by some time.
type held int

const (
	heldNone held = iota
	// heldInWords may be a duration the text only reports, as in "we delivered
	// within eleven days", so the answer may keep it alone or add the sentence.
	heldInWords
	heldDated
)

// deadlineHeld reads whether a draft already asks for an answer by a day that
// has not passed, or by a day or within a time it names in words. Only a day
// after a deadline word counts, so a meeting date or a past deadline leaves
// room for the added sentence.
func deadlineHeld(today time.Time, source string) held {
	sent := stateddeadline.Day{}
	if !today.IsZero() {
		sent = stateddeadline.SentDay(today, today.Location())
	}
	if due, named := stateddeadline.In(source, sent); named && (today.IsZero() || due.String() >= sent.String()) {
		return heldDated
	}
	if stateddeadline.AskedInWords(source) {
		return heldInWords
	}
	return heldNone
}

func without(sentences []string, removed []int) []string {
	var kept []string
	for at, sentence := range sentences {
		if !slices.Contains(removed, at) {
			kept = append(kept, sentence)
		}
	}
	return kept
}

// splitGreeting takes the first line off a text when it is a bare greeting
// such as "Anna," or "Hi Anna,".
func splitGreeting(text string) (greeting, rest string) {
	text = strings.TrimSpace(text)
	line, rest, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	if !strings.HasSuffix(line, ",") || len(strings.Fields(line)) > 4 || strings.ContainsAny(titleDot.ReplaceAllString(line, ""), ".!?") {
		return "", text
	}
	return line, rest
}

// checkGreeting allows up to two greeting words in front of the name, or a
// swap of the first word. It allows nothing else on the line, and the answer
// greets no name the rep's greeting does not hold.
func checkGreeting(lang textlang.Lang, source, answer string) error {
	if answer == "" {
		return errors.New("keep the greeting line on its own line")
	}
	was, now := strings.Fields(strings.ToLower(source)), strings.Fields(strings.ToLower(answer))
	var written []string
	switch {
	case slices.Equal(was, now):
		return nil
	case len(now) > len(was) && len(now) <= len(was)+2 && slices.Equal(now[len(now)-len(was):], was):
		written = now[:len(now)-len(was)]
	case len(was) > 1 && len(now) == len(was) && slices.Equal(now[1:], was[1:]):
		written = now[:1]
	default:
		return fmt.Errorf("the greeting %q may gain up to two greeting words or swap its first and change nothing else of %q", answer, source)
	}
	if facts := specifics.Stated(strings.Join(written, " "), lang); len(facts) > 0 {
		return fmt.Errorf("the greeting %q states %s; a greeting word states no fact", answer, specifics.Texts(facts))
	}
	if !greetsKnownNames(source, answer) {
		return fmt.Errorf("the greeting %q greets someone %q does not; open with a greeting word and keep the name", answer, source)
	}
	return nil
}

// greetsKnownNames reports an answer greeting that opens with a greeting word
// and greets only names the source greeting holds.
func greetsKnownNames(source, answer string) bool {
	opening, ok := salutation.Opening(answer)
	if !ok {
		return false
	}
	known := knownNames(source)
	for _, name := range opening.Names {
		if !known[name] {
			return false
		}
	}
	return true
}

// knownNames are the words of source, folded as salutation folds a name. A
// hyphen or apostrophe stays inside a name, as salutation reads it, so
// "Anna-Lena" and "O'Brien" are known whole as well as in parts.
func knownNames(source string) map[string]bool {
	known := map[string]bool{}
	for _, word := range strings.FieldsFunc(source, func(r rune) bool { return !unicode.IsLetter(r) && !nameJoiner(r) }) {
		known[salutation.FoldName(word)] = true
		for _, part := range strings.FieldsFunc(word, nameJoiner) {
			known[salutation.FoldName(part)] = true
		}
	}
	return known
}

func nameJoiner(r rune) bool { return r == '-' || r == '\'' || r == '’' }

// forceText is the text the force words are read in: lower case, with "don't"
// written out, so either spelling of an opt-out keeps it.
func forceText(text string) string {
	return strings.NewReplacer("don't", "do not", "don’t", "do not").Replace(strings.ToLower(text))
}

// checkForce refuses an answer that dropped a word that gives an opt-out, a
// consent or a deadline its force, or that softened the ask.
func checkForce(lang textlang.Lang, source, answer string) error {
	list := wordsFor(lang)
	lowered := forceText(answer)
	left := list.force.FindAllString(lowered, -1)
	for _, term := range list.force.FindAllString(forceText(source), -1) {
		at := slices.Index(left, term)
		if at < 0 {
			return fmt.Errorf("the rewrite lost %q; an opt-out, a consent and a deadline keep their force", term)
		}
		left = slices.Delete(left, at, at+1)
	}
	if list.force.MatchString(forceText(source)) && list.softeners.MatchString(lowered) {
		return errors.New("the rewrite softened an opt-out or a deadline; keep it as direct as written")
	}
	return nil
}

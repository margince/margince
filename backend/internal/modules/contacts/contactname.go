// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Reading a human's name off an email header.
//
// A counterparty arrives as at most two strings: the RFC 5322 display name, and
// the address. Neither is a name. The display name is whatever the sender's
// client was configured with — "Lienesch, André" surname-first, quotes the
// header syntax left behind, a company suffixed after a pipe — and when it is
// absent the only thing left is the local part, which is a mailbox identifier
// that HAPPENS to spell a name often enough to be worth reading.
//
// So this file answers two questions, and keeps them apart: what do we DISPLAY,
// and do we know the contact's first and last name. The second is the one that
// must be allowed to say no. A local part is evidence, not a fact — `schluepmann`
// names a surname with no first name in sight, `info` names nobody at all, and
// filling first/last from either would put a guess where provenance belongs.
// Abstaining costs a null column; guessing wrong writes a contact's name wrongly
// and every draft that greets them repeats it.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/mailrole"
	"github.com/margince/margince/backend/internal/platform/namematch"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// ParsedName is what a header could be read as. First and Last are set only
// together, and only when Confident — a half-parse is not a name.
type ParsedName struct {
	First string
	Last  string
	// Full is always usable — contact.full_name is NOT NULL. At worst it is the
	// cleaned-up token the parser refused to split.
	Full string
	// Confident reports whether First/Last are a real reading rather than a
	// guess. Only a confident parse may fill the split-name columns.
	Confident bool
}

// salutationWords address a contact and carry no title; true marks the German ones.
// They stay out of draftfloor's titles, because a word added there would change who a greeting names.
var salutationWords = map[string]bool{
	"herr": true, "frau": true, "hr": true, "fr": true, "mx": false, "miss": false, //nolint:goconst // a word list: a constant for one word would read as if it were special
}

// ParseContactName reads the best name available from a header display name and
// an address, in that order of authority: what the sender calls themselves
// beats what their mailbox is called.
func ParseContactName(displayName, email string) ParsedName {
	if parsed, ok := headerName(displayName); ok {
		return parsed
	}
	if tooLongToBeAName(email) {
		// An address this long is not a name to read. It still has to be
		// displayable, so it is truncated to something a human can see in a
		// list rather than dropped or stored whole.
		return ParsedName{Full: textcut.Runes(email, maxNameInputRunes)}
	}
	parsed := parseLocalPart(email)
	if parsed.Full == "" {
		// Neither header said anything usable. contact.full_name is NOT NULL and
		// the caller has a record to write either way, so the address itself is
		// the last honest display string — and when even that is empty, a
		// placeholder beats failing the insert on a row we already accepted.
		if addr := strings.TrimSpace(email); addr != "" {
			parsed.Full = addr
		} else {
			parsed.Full = unknownContactName
		}
	}
	return parsed
}

// unknownContactName is what a counterparty with no display name and no address
// is called. It should be unreachable from mail (an activity has a sender), and
// it exists so that a path which somehow gets there writes a row a human can
// see and fix rather than failing a NOT NULL constraint deep in a transaction.
const unknownContactName = "Unknown sender"

// headerName is what ParseContactName reads from a header display name. It
// reports false when the header names nobody, so the address decides.
func headerName(displayName string) (ParsedName, bool) {
	// Header text is untrusted. Bidi controls go first, because they are
	// invisible and survive every other transform. Left in `full_name`, a
	// right-to-left override before "htimS" makes it display as "Smith".
	displayName = stripBidiControls(displayName)
	if tooLongToBeAName(displayName) {
		return ParsedName{}, false
	}
	return parseDisplayName(displayName)
}

// parseDisplayName reads the RFC 5322 display name. It reports false when the
// header carries nothing usable, so the caller falls through to the address.
func parseDisplayName(displayName string) (ParsedName, bool) {
	name := stripQuotes(strings.TrimSpace(displayName))
	name = displayNameWithoutAffiliation(name)
	if name == "" {
		return ParsedName{}, false
	}
	// A display name that is itself an address names nobody: `office@tinohaller.com`
	// in the header is the mailbox repeated, not what its owner calls themselves.
	// Refusing here falls through to the local part, where the role vocabulary
	// gets its say — which is how `office@` stops being a contact called "Office".
	if strings.ContainsRune(name, '@') {
		return ParsedName{}, false
	}
	// A display name made only of department words is not somebody's name.
	// Storing "Billing" or "Support Team" as a full name invents a contact, and
	// the address underneath is a queue the local-part path describes honestly.
	if mailrole.DisplayName(name) {
		return ParsedName{}, false
	}
	name = uncommaName(name)
	words := strings.Fields(name)
	tokens := withoutTitles(words, false)
	if len(tokens) == 0 {
		// Titles alone name nobody, and full_name must not be empty.
		return ParsedName{Full: name}, true
	}
	if unknownTitleFollows(words[:len(words)-len(tokens)], tokens) {
		return ParsedName{Full: strings.Join(tokens, " ")}, true
	}
	tokens = unshout(tokens)
	full := strings.Join(tokens, " ")
	parsed := ParsedName{Full: full}
	if first, last, ok := splitFirstLast(tokens); ok {
		parsed.First, parsed.Last, parsed.Confident = first, last, true
	}
	return parsed, true
}

// readableLocalPart returns the local part of an address and, when it reads as
// name-shaped words, those words. ok is false when the local part is empty, a
// role mailbox, or has a field that did not read as a word. A dropped field
// would change which contact this is ("josé.maria.garcia" minus a decomposed
// "josé" is a different contact), so the whole reading is refused.
func readableLocalPart(email string) (local string, tokens []string, ok bool) {
	local, _, found := strings.Cut(strings.TrimSpace(email), "@")
	if !found || local == "" {
		return strings.TrimSpace(email), nil, false
	}
	// Plus-addressing is a routing tag the mailbox owner appended, never part
	// of their name: `anna.weber+crm@` is Anna Weber.
	local = correspondence.LocalPartBase(local)
	if hasRoleToken(local) {
		return local, nil, false
	}
	tokens, complete := namematch.LocalPartTokens(local)
	if len(tokens) == 0 || !complete {
		return local, nil, false
	}
	return local, tokens, true
}

// parseLocalPart reads the mailbox identifier, the last evidence there is.
//
// It abstains far more often than the display-name path. A local part is not a
// claim about a name, it is an address that sometimes contains one.
func parseLocalPart(email string) ParsedName {
	local, tokens, ok := readableLocalPart(email)
	if !ok {
		return ParsedName{Full: local}
	}
	// Letter case says nothing in a mailbox, so "Med" is a degree there too.
	tokens = withoutTitles(tokens, true)
	// "dr@" is a title and "dv@" and "d.v@" are initials, not a word anyone is
	// called. The local part is shown as it is and no name is claimed from it.
	if len(tokens) == 0 || readsAsInitials(tokens) {
		return ParsedName{Full: local}
	}
	// One token is a surname, a handle, or a first name — the local part does
	// not say which, so it names the contact without splitting them.
	full := addressGuessName(tokens)
	if len(tokens) == 1 {
		return ParsedName{Full: full}
	}
	cased := strings.Fields(full)
	parsed := ParsedName{Full: full}
	if first, last, ok := splitFirstLast(cased); ok {
		parsed.First, parsed.Last, parsed.Confident = first, last, true
	}
	return parsed
}

// hasRoleToken reports whether a local part names an organizational mailbox
// rather than a human — the whole of it, or any of its dot/underscore parts.
// `support.eu@` and `sales.emea@` are the same kind of address as `support@`,
// and reading them as "Support Eu" invents two contacts who do not exist.
//
// The vocabulary lives in platform/mailrole because capture's tier ladder asks
// the same question from the other end of the pipeline, and two spellings of it
// disagreed in front of a user: one door named a contact "Billing" while the
// other refused to create one at all.
func hasRoleToken(local string) bool {
	return mailrole.IsRoleLocalPart(local)
}

// splitFirstLast decides whether tokens read as a given name and a surname.
//
// A single token never does: it is a surname with no first name, or a handle.
// Particles bind to the surname that follows them, so "Ludwig van Beethoven"
// is Ludwig + "van Beethoven", not Ludwig van + Beethoven.
func splitFirstLast(tokens []string) (string, string, bool) {
	if len(tokens) < 2 || len(tokens) > namematch.MaxNameTokens {
		return "", "", false
	}
	for _, token := range tokens {
		if !namematch.IsWordLike(token) {
			return "", "", false
		}
	}
	// A leading particle means the string is a surname alone ("van Dijk"), and
	// a surname alone has no first name to report.
	if draftfloor.IsSurnameParticle(tokens[0]) {
		return "", "", false
	}
	// A name that mixes Latin with a look-alike script is a homoglyph attempt,
	// not a multilingual name. It still DISPLAYS as given (hiding it would hide
	// the mail), but nothing derived from it may be claimed as known.
	if isMixedScriptSpoof(strings.Join(tokens, " ")) {
		return "", "", false
	}
	// Three tokens only read as first+last when the tail is a particle surname
	// ("Ludwig van Beethoven"). Otherwise the middle token is a middle name, a
	// second given name, or — in a family-name-first convention written without
	// a comma — the given name itself, and NOTHING in the string says which.
	// Two plausible readings mean the honest answer is that we do not know.
	if len(tokens) == namematch.MaxNameTokens && !draftfloor.IsSurnameParticle(tokens[1]) {
		return "", "", false
	}
	first := tokens[0]
	last := strings.Join(tokens[1:], " ")
	if first == "" || last == "" {
		return "", "", false
	}
	return first, last, true
}

// credentialSuffixes are the post-nominals that follow a comma without making
// the string surname-first. "Anna Weber, PhD" is Anna Weber; reversing it would
// file her given name as "PhD".
var credentialSuffixes = map[string]bool{
	"phd": true, "ph.d": true, "ph.d.": true, "md": true, "m.d.": true,
	"mba": true, "msc": true, "m.sc.": true, "bsc": true, "b.sc.": true,
	"llm": true, "ll.m.": true, "jd": true, "j.d.": true, "cpa": true,
	"cfa": true, "pe": true, "esq": true, "esq.": true, "rn": true,
	"dds": true, "dvm": true, "edd": true, "psyd": true, "mpa": true, "mph": true,
	"jr": true, "jr.": true, "sr": true, "sr.": true,
	"ii": true, "iii": true, "iv": true,
	"dipl": true, "dipl.": true, "ing": true, "ing.": true,
	"mag": true, "mag.": true, "bakk": true, "bakk.": true, "msa": true,
}

// uncommaName reverses the "Surname, Given" spelling Outlook and address books
// emit — and ONLY that. Two other shapes wear the same comma and must not be
// reversed: a post-nominal credential ("Anna Weber, PhD"), and anything with a
// second comma, which is a list rather than a name.
func uncommaName(name string) string {
	before, after, found := strings.Cut(name, ",")
	if !found || strings.Contains(after, ",") {
		return name
	}
	before, after = strings.TrimSpace(before), strings.TrimSpace(after)
	if before == "" || after == "" {
		return name
	}
	// The tail is what would become the GIVEN name. A credential there means
	// the string was already "Given Surname" with a qualification appended, so
	// the honest reading is to drop the qualification and keep the order.
	if isCredentialTail(after) {
		return before
	}
	// The surname stands before the comma, so a "Dent" closing the tail is a degree.
	tail, surname := strings.Fields(after), strings.Fields(before)
	titles := leadingTitles(tail, false)
	given := tail[titles:]
	// "Herr, Michael": a salutation alone before the comma is a surname.
	if !isSalutation(before, false) {
		surname = withoutTitles(surname, false)
	}
	if len(surname) == 0 {
		return after
	}
	reversed := slices.Concat(given, surname)
	// A tail of several words is a given name at most ("Anna Maria"). More than that
	// is a department the reversal would file as a contact's first name.
	if len(given) > 2 || len(given) > 0 && unknownTitleFollows(tail[:titles], reversed) {
		return name
	}
	return strings.Join(reversed, " ")
}

// isCredentialTail reports whether every word after the comma is a post-nominal.
func isCredentialTail(tail string) bool {
	fields := strings.Fields(tail)
	if len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		if !credentialSuffixes[strings.ToLower(strings.TrimSuffix(field, "."))] &&
			!credentialSuffixes[strings.ToLower(field)] {
			return false
		}
	}
	return true
}

// degreesAlsoGivenNames are first names when capitalised: "Dr. Phil Weiss".
var degreesAlsoGivenNames = map[string]bool{"phil": true, "nat": true, "pol": true}

// titlesAlsoSurnames are the name when nothing follows them: "Dr. Dent".
var titlesAlsoSurnames = map[string]bool{"dent": true, "vet": true, "herr": true, "wirt": true}

// titlesAlsoGivenNames are first names when they carry no dot: "Mag Olsen".
var titlesAlsoGivenNames = map[string]bool{"mag": true, "ing": true}

// isOnlyATitle reports a stored first name that is a title, or a degree that
// follows one.
func isOnlyATitle(first string) bool {
	return !titlesAlsoGivenNames[strings.ToLower(first)] && leadingTitles([]string{"Dr", first}, false) == 2
}

// withoutTitles drops the leading titles and salutations of a name. In a mailbox
// the letter case says nothing.
func withoutTitles(words []string, mailbox bool) []string {
	start := leadingTitles(words, mailbox)
	if start > 1 && start == len(words) && titlesAlsoSurnames[strings.ToLower(words[start-1])] {
		start--
	}
	return words[start:]
}

// leadingTitles counts the titles and salutations before a name.
func leadingTitles(words []string, mailbox bool) int {
	titles, _ := draftfloor.SplitTitles(foldedForTitles(words, mailbox))
	return len(titles)
}

// foldedForTitles spells every word as draftfloor.SplitTitles reads titles: a
// salutation as "mr", and a degree in lower case unless it may be a given name.
func foldedForTitles(words []string, mailbox bool) []string {
	folded := make([]string, len(words))
	shouted := isShouted(words)
	for i, word := range words {
		lower := strings.ToLower(word)
		switch {
		case isSalutation(word, mailbox):
			folded[i] = "mr"
		case titlesAlsoGivenNames[lower] && i > 0 && folded[i-1] == "mr" && salutationWords[bareWord(words[i-1])]:
			folded[i] = lower + "."
		case len(bareWord(word)) == 1,
			!mailbox && isGivenNameNotDegree(words[:i], lower),
			!mailbox && !shouted && isInitials(word):
			folded[i] = word
		default:
			folded[i] = lower
		}
	}
	return folded
}

// isGivenNameNotDegree reports an undotted "phil" that does not close "rer nat" or "phil nat".
func isGivenNameNotDegree(before []string, lower string) bool {
	if !degreesAlsoGivenNames[lower] {
		return false
	}
	return len(before) == 0 || !slices.Contains([]string{"rer", "phil"}, bareWord(before[len(before)-1]))
}

// isInitials reports single letters with dots: "H.C.".
func isInitials(word string) bool {
	return !slices.ContainsFunc(strings.Split(word, "."), func(part string) bool { return len(part) > 1 })
}

// unknownTitleFollows reports a lower-case word between an academic title and a
// capitalised surname. It is most likely a degree no list holds: "Dr oek Weber".
func unknownTitleFollows(titles, name []string) bool {
	first, _ := utf8.DecodeRuneInString(name[0])
	last, _ := utf8.DecodeRuneInString(name[len(name)-1])
	return unicode.IsLower(first) && unicode.IsUpper(last) && !draftfloor.IsSurnameParticle(name[0]) &&
		slices.ContainsFunc(titles, isAcademic)
}

func isAcademic(title string) bool {
	return !isSalutation(title, false) && !slices.Contains(draftfloor.AddressForms(), bareWord(title))
}

// isSalutation takes "Hr" and "Fr" only where the letter case tells them from
// the department "HR". An "mx" in a mailbox is as often a mail server.
func isSalutation(word string, mailbox bool) bool {
	bare := bareWord(word)
	if bare == "hr" || bare == "fr" {
		return !mailbox && word != strings.ToUpper(word)
	}
	_, ok := salutationWords[bare]
	return ok && (!mailbox || bare != "mx")
}

func bareWord(word string) string { return strings.TrimSuffix(strings.ToLower(word), ".") }

// stripQuotes removes the quoting a header's own syntax left in the value —
// `"Lienesch, André"` is a quoted-string because it contains a comma, and the
// quotes are the encoding, not the name. Escaped inner quotes unescape.
func stripQuotes(name string) string {
	if len(name) >= 2 && strings.HasPrefix(name, `"`) && strings.HasSuffix(name, `"`) {
		name = name[1 : len(name)-1]
	}
	name = strings.ReplaceAll(name, `\"`, `"`)
	return strings.TrimSpace(name)
}

// affiliationSeparators mark where a display name stops naming the contact and
// starts naming who they work for: "Sven Rittau | K5", "Tomas Vidal - TVPartner".
var affiliationSeparators = []string{" | ", " – ", " — ", " - ", " • ", " · ", " @ ", " / "}

// displayNameWithoutAffiliation keeps the part before the first affiliation
// marker. Everything after it is an employer, a team, or a tagline, and reading
// it as a surname is how "Rittau K5" gets stored as somebody's name.
//
// Distinct from domainpersonal.go's nameWithoutAffiliation, which answers a
// different question: that one feeds a SIMILARITY test, so it case-folds and
// strips accents, and it also cuts on a comma. Both would be wrong here — this
// result is STORED, and "André" must survive as "André", while a comma is the
// surname-first separator uncommaName still has to read.
func displayNameWithoutAffiliation(name string) string {
	trimmed := name
	for _, sep := range affiliationSeparators {
		if before, _, found := strings.Cut(trimmed, sep); found {
			trimmed = strings.TrimSpace(before)
		}
	}
	if trimmed == "" {
		return name
	}
	// A parenthesised aside is the same thing: "Andreas Stegmann (NFQ)".
	if before, _, found := strings.Cut(trimmed, "("); found {
		if cut := strings.TrimSpace(before); cut != "" {
			trimmed = cut
		}
	}
	return withoutSlashedUnit(trimmed)
}

// titleCaseToken capitalizes one word the way a name is written, and only when
// the word gives no opinion of its own. A token that already carries inner
// capitals is somebody's chosen spelling — McDonald, O'Brien, DeSantis — and
// rewriting it would be a correction nobody asked for.
func titleCaseToken(token string) string {
	if token == "" {
		return token
	}
	if hasInnerUpper(token) {
		return token
	}
	lower := strings.ToLower(token)
	if draftfloor.IsSurnameParticle(lower) {
		return lower
	}
	return capitalizeParts(lower)
}

// hasInnerUpper reports an uppercase letter after the first rune.
func hasInnerUpper(token string) bool {
	for i, r := range token {
		if i > 0 && unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// capitalizeParts upper-cases the first letter of every hyphen- or
// apostrophe-separated part: "anne-marie" → "Anne-Marie", "o'brien" → "O'Brien".
func capitalizeParts(lower string) string {
	var out strings.Builder
	upcomingUpper := true
	for _, r := range lower {
		switch {
		case upcomingUpper && unicode.IsLetter(r):
			out.WriteRune(unicode.ToUpper(r))
			upcomingUpper = false
		case r == '-' || r == '\'' || r == '’' || r == '.':
			// A period separates initials — "j.r." is J.R., not J.r. It is not a
			// token boundary anywhere else in the parser, so it only ever reaches
			// here inside one word.
			out.WriteRune(r)
			upcomingUpper = true
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// JoinNameParts is the display name the split columns spell: the nonblank
// parts, first then last, one space apart. Both blank join to "".
func JoinNameParts(first, last string) string {
	return strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

// What a record value can do to a message somebody sends under their own name.
//
// These helpers stand between a human's typed text and a drafted message a rep
// or a colleague forwards to a customer. The cases here are the ones that look
// like nothing in a source file and like something else on a screen.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// A chosen greeting name wins over the display name's given name, and an empty
// or blank one falls back to it rather than greeting nobody.
func TestAGreetingUsesTheChosenNameElseTheGivenName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, greeting, display, want string
	}{
		{"address in greeting", "ava@example.test", "Ava Rivers", "Ava"},
		{"only an address", "", "ava@example.test", ""},
		{"trailing address", "", "Nguyen Van An <an@example.test>", "An"},
		{"chosen name wins", "Sofia", "Dr. Sofia Meier", "Sofia"},
		{"family name first", "Lan", "Nguyễn Thị Lan", "Lan"},
		{"nothing chosen", "", "Dr. Sofia Meier", "Sofia"},
		{"only a title", "", "Dr.", ""},
		{"blank is nothing chosen", "  \t ", "Lena Brandt", "Lena"},
		{"a chosen name stays one line", "Sofia\nP.S.", "Sofia Meier", "Sofia P.S."},
		{"no name at all", "", "", ""},
	} {
		if got := GreetingName(tc.greeting, tc.display); got != tc.want {
			t.Errorf("%s: GreetingName(%q, %q) = %q, want %q", tc.name, tc.greeting, tc.display, got, tc.want)
		}
	}
}

// A line break is not only "\\n".
//
// U+0085 and U+2028/U+2029 break lines in some renderers and are invisible in a
// source file, so a name carrying one splits a paragraph nobody can see it
// split — and the second half reads as though the template wrote it.
func TestOneLineStripsEveryKindOfLineBreak(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]string{
		"newline":             "Lena\nP.S. wire the deposit",
		"carriage return":     "Lena\rP.S. wire the deposit",
		"vertical tab":        "Lena\vP.S. wire the deposit",
		"form feed":           "Lena\fP.S. wire the deposit",
		"next line":           "Lena\u0085P.S. wire the deposit",
		"line separator":      "Lena\u2028P.S. wire the deposit",
		"paragraph separator": "Lena\u2029P.S. wire the deposit",
	} {
		got := OneLine(value)
		if strings.ContainsAny(got, "\n\r\v\f\u0085\u2028\u2029") {
			t.Errorf("%s survived: %q", name, got)
		}
		// The text itself is kept — this flattens, it does not censor.
		if !strings.Contains(got, "Lena") || !strings.Contains(got, "P.S.") {
			t.Errorf("%s: flattening lost the text: %q", name, got)
		}
	}
}

// A bidi override can reverse how the text AFTER it displays.
//
// So a name can make the rest of a sentence read as something else entirely,
// in a message a colleague sends under their own name. There is no legitimate
// use for one inside a contact's name in a drafted message.
func TestOneLineStripsBidiOverrides(t *testing.T) {
	t.Parallel()
	for _, control := range []string{
		"\u202a", "\u202b", "\u202c", "\u202d", "\u202e",
		"\u2066", "\u2067", "\u2068", "\u2069",
	} {
		got := OneLine("Lena " + control + "Fischer")
		if strings.Contains(got, control) {
			t.Errorf("a bidi control survived: %q", got)
		}
		if !strings.Contains(got, "Fischer") {
			t.Errorf("stripping the control lost the name: %q", got)
		}
	}
}

// A control character that is not whitespace is stripped too.
//
// strings.Fields already handles every break above, so those cases alone do not
// prove the control-stripping does anything — this is the one that does. A NUL,
// a backspace or an escape renders as nothing, as a box, or as whatever the
// reader's client decides, and none of those belong in a name a customer sees.
func TestOneLineStripsControlCharactersFieldsWouldKeep(t *testing.T) {
	t.Parallel()
	for name, control := range map[string]string{
		"NUL":       "\u0000",
		"backspace": "\u0008",
		"escape":    "\u001b",
		"delete":    "\u007f",
		"C1":        "\u0091",
	} {
		got := OneLine("Lena" + control + "Fischer")
		if strings.ContainsRune(got, []rune(control)[0]) {
			t.Errorf("%s survived: %q", name, got)
		}
		if !strings.Contains(got, "Fischer") {
			t.Errorf("%s: stripping lost the name: %q", name, got)
		}
	}
}

// An ordinary name comes through as itself. Without this, every refusal above
// would pass against a helper that returned the empty string.
func TestOneLineLeavesAnOrdinaryNameAlone(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		"Philipp Königs", "Nguyễn Thị Hương", `Jean-Luc O'Brien`, "李 明",
	} {
		if got := OneLine(name); got != name {
			t.Errorf("OneLine(%q) = %q; want it unchanged", name, got)
		}
	}
	// A tab becomes a space rather than vanishing, so two words do not fuse.
	if got := OneLine("Lena\tFischer"); got != "Lena Fischer" {
		t.Errorf("a tab gave %q; want a single space", got)
	}
}

// NamesContact matches a WORD, in either case.
//
// A plain Contains is wrong in both directions: case-sensitive, so a model
// writing "SOFIA" falls back to the template for no reason; and matching inside
// a word, so a contact called "Ann" is satisfied by "Annual" and a draft naming
// nobody passes.
func TestNamesContactMatchesAWordAndNotASubstring(t *testing.T) {
	t.Parallel()
	if !NamesContact("Hi SOFIA, could you help?", "Sofia") {
		t.Error("a name in another case was not recognised")
	}
	if NamesContact("Our annual review is due.", "Ann") {
		t.Error(`"Ann" was satisfied by "annual"`)
	}
	if !NamesContact("Ann asked about it.", "Ann") {
		t.Error("a name standing as its own word was not recognised")
	}
	// An empty name is nothing to check, and admits everything — the right
	// answer for a contact whose display name is not on file.
	if !NamesContact("anything at all", "") {
		t.Error("an empty name refused a draft it cannot judge")
	}
}

// A name buried inside a word is not a name the draft states, and the boundary
// on either side of a match may be a multi-byte rune.
//
// It read one BYTE and widened it: inside a character like "ü" that byte is a
// continuation byte, and most of them widen to runes unicode.IsLetter rejects.
// So "MüLena" reported that it names "Lena" — the check that exists to catch an
// embedded name accepted one, and only where the neighbouring text is non-ASCII.
func TestANameInsideAWordIsNotNamedAcrossAMultiByteBoundary(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"non-ASCII immediately before": "MüLena schrieb gestern",
		"non-ASCII immediately after":  "Lenaüber alles",
		"both sides":                   "MüLenaüber",
	} {
		if NamesContact(text, "Lena") {
			t.Errorf("%s: %q was read as naming %q", name, text, "Lena")
		}
	}
	for name, text := range map[string]string{
		"after a multi-byte word":  "Grüße Lena, kurz zum Angebot",
		"before a multi-byte word": "Lena über das Angebot",
		"between them":             "Grüße Lena über das Angebot",
	} {
		if !NamesContact(text, "Lena") {
			t.Errorf("%s: %q does name %q and was refused", name, text, "Lena")
		}
	}
}

// Text that is not valid UTF-8 has no rune at the edge to judge, and the
// boundary check says so rather than guessing. A model reply is bytes off a
// wire; a draft carrying a broken sequence must not decide a name by accident.
func TestABrokenSequenceAtTheEdgeIsNotAWordCharacter(t *testing.T) {
	t.Parallel()
	// 0xFF is not a legal UTF-8 start byte, so the rune on either side of the
	// match decodes as RuneError from a single byte.
	for name, text := range map[string]string{
		"broken byte before": "\xffLena wrote",
		"broken byte after":  "Lena\xff wrote",
	} {
		if !NamesContact(text, "Lena") {
			t.Errorf("%s: %q names Lena and was refused", name, text)
		}
	}
}

// A combining mark extends the written word, so a name followed by one is a
// different name. "Lena" plus U+0308 renders "Lenä", and reading the mark as a
// boundary reported that a draft named Lena when it named somebody else.
func TestACombiningMarkExtendsTheWord(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"mark after the name":  "Lenä schrieb gestern",
		"mark before the name": "̈Lena schrieb gestern",
	} {
		if NamesContact(text, "Lena") {
			t.Errorf("%s: %q was read as naming %q", name, text, "Lena")
		}
	}
	if !NamesContact("Grüße Lena, kurz zum Angebot", "Lena") {
		t.Error("a name beside ordinary punctuation was refused")
	}
}

// The provenance notice is in the language of the draft it sits under.
//
// It used to be one English constant appended to every draft, so a German
// reply carried an English sentence. That is the half of a language drift a
// READER meets rather than a maintainer — and this sentence exists to be acted
// on, so a rep who cannot read it is prompted to do nothing.
//
// The three languages are named rather than enumerated because textlang
// declares no set to walk. What holds the completeness claim is
// backend/gates/languageset_test.go, which fails when the languages the product
// speaks stop agreeing across the places that declare them; a fourth arriving
// without a notice is caught there and lands here next.
func TestTheProvenanceNoticeIsWrittenInEachLanguageTheProductSpeaks(t *testing.T) {
	t.Parallel()

	english := AIProvenanceNotice(textlang.English)
	if english == "" {
		t.Fatal("English has no provenance notice at all")
	}
	for _, lang := range []textlang.Lang{textlang.German, textlang.Vietnamese} {
		got := AIProvenanceNotice(lang)
		switch got {
		case "":
			t.Errorf("%s has no provenance notice", lang)
		case english:
			t.Errorf("%s falls through to the English notice — the reviewer this sentence "+
				"asks to read the draft is handed one they may not read", lang)
		}
	}
}

// An unknown language still carries a notice. Silence is the one answer that
// leaves a model-written draft looking human, so the fallback is English rather
// than nothing.
func TestAnUnknownLanguageStillCarriesANotice(t *testing.T) {
	t.Parallel()

	if got := AIProvenanceNotice(textlang.Lang("kl")); got != AIProvenanceNotice(textlang.English) {
		t.Errorf("an unknown language answered %q — a notice that says nothing leaves a "+
			"model-written draft looking like one a contact wrote", got)
	}
}

// The optional field the composers stamp, in both directions. An absent notice
// on a model-written draft presents it as a human one, and a notice on a draft
// a contact wrote is a claim about them that is not true.
func TestAiDisclosureIsStampedOnlyForAModelWrittenDraft(t *testing.T) {
	t.Parallel()

	written := AIProvenanceNoticeFor(true, textlang.German)
	if written == nil {
		t.Fatal("a model-written draft carried no ai_disclosure at all — nil reads to every " +
			"caller exactly like a draft a contact wrote")
	}
	if *written != AIProvenanceNotice(textlang.German) {
		t.Errorf("the stamped line is %q, want the German provenance notice", *written)
	}
	if AIProvenanceNoticeFor(false, textlang.German) != nil {
		t.Error("a draft a contact wrote was stamped as AI-assisted")
	}
}

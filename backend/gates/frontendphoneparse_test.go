// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// The browser reads a phone number with ParsePhone's trunk mark, separators, dial prefix, E.164 pattern and calling codes.
//
// contacturi.ts offers a messenger chat only for a number it reads as E.164. If its rules
// drift from the server's, it links numbers the server refuses, or hides the link for stored ones.
// It also spaces a stored number after its calling code, which must end where CountryCode ends it.

import (
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const frontendContactURI = "../frontend/src/format/contacturi.ts"

// tsDialPrefixRule is the 00 rule as contacturi.ts spells it: startsWith("00"), then "+" and slice(2).
var tsDialPrefixRule = regexp.MustCompile("\\.startsWith\\(\"(\\d+)\"\\)\\s*\\?\\s*`\\+\\$\\{\\w+\\.slice\\((\\d+)\\)\\}`")

func TestTheFrontendPhoneParseMatchesParsePhone(t *testing.T) {
	t.Parallel()
	raw, err := gatekit.ReadText(frontendContactURI)
	if err != nil {
		t.Fatalf("reading the frontend phone mirror: %v", err)
	}
	source := raw
	body := tsFunctionBody(t, source, "e164Digits")
	for _, use := range []string{`\.trim\(\)`, `\.replace\(\s*PHONE_SEPARATORS\s*,`, `\bE164\.(?:exec|test)\(`} {
		if !regexp.MustCompile(use).MatchString(body) {
			t.Errorf("%s: e164Digits no longer calls /%s/, so the declarations this gate compares are not the ones it runs", frontendContactURI, use)
		}
	}
	if !regexp.MustCompile(`\be164Digits\(`).MatchString(tsFunctionBody(t, source, "messengerUris")) {
		t.Errorf("%s: messengerUris no longer reads the number through e164Digits, so its links follow rules this gate does not compare", frontendContactURI)
	}

	goPattern := withoutCaptures(t, "values.E164Pattern", values.E164Pattern)
	e164Body, e164Flags := tsRegexLiteral(t, source, "E164")
	if strings.ContainsAny(e164Flags, "gy") {
		t.Errorf("%s: E164 carries flags %q; with g or y, exec keeps lastIndex and the next number is read from the middle. Drop them", frontendContactURI, e164Flags)
	}
	tsPattern := withoutCaptures(t, frontendContactURI+" E164", e164Body)
	if goPattern != tsPattern {
		t.Errorf("E.164 drifted: values.E164Pattern reads %s, %s E164 reads %s. Change the side that moved", goPattern, frontendContactURI, tsPattern)
	}

	separators, separatorFlags := tsRegexLiteral(t, source, "PHONE_SEPARATORS")
	if !strings.Contains(separatorFlags, "g") {
		t.Errorf("%s: PHONE_SEPARATORS lacks the g flag, so replace strips only the first separator and ParsePhone strips all. Add g", frontendContactURI)
	}
	compareSeparators(t, separators)
	compareDialPrefix(t, body)
	compareTrunkMark(t, source, body)
}

// TestTheFrontendCallingCodesMatchCountryCode reads every two-digit start a number can have,
// so a code missing from either side shows as a number split in the wrong place.
func TestTheFrontendCallingCodesMatchCountryCode(t *testing.T) {
	t.Parallel()
	source, err := gatekit.ReadText(frontendContactURI)
	if err != nil {
		t.Fatalf("reading the frontend phone mirror: %v", err)
	}
	one := tsQuotedList(t, source, "ONE_DIGIT_CALLING_CODES")
	two := tsQuotedList(t, source, "TWO_DIGIT_CALLING_CODES")
	codeLength := tsFunctionBody(t, source, "callingCodeLength")
	for _, name := range []string{"ONE_DIGIT_CALLING_CODES", "TWO_DIGIT_CALLING_CODES"} {
		if !strings.Contains(codeLength, name) {
			t.Errorf("%s: callingCodeLength no longer reads %s, so the list this gate compares is not the one it runs", frontendContactURI, name)
		}
	}
	if !regexp.MustCompile(`\bcallingCodeLength\(`).MatchString(tsFunctionBody(t, source, "groupedPhone")) {
		t.Errorf("%s: groupedPhone no longer splits the code off through callingCodeLength", frontendContactURI)
	}
	for start := 10; start <= 99; start++ {
		prefix := strconv.Itoa(start)
		phone, parseErr := values.ParsePhone("+" + prefix + "12345678")
		if parseErr != nil {
			t.Fatalf("ParsePhone(+%s12345678): %v", prefix, parseErr)
		}
		inTS := 3
		if slices.Contains(one, prefix[:1]) {
			inTS = 1
		} else if slices.Contains(two, prefix) {
			inTS = 2
		}
		if inGo := len(phone.CountryCode()); inGo != inTS {
			t.Errorf("a number starting +%s: CountryCode takes %d digits and %s takes %d. Change the side that moved", prefix, inGo, frontendContactURI, inTS)
		}
	}
}

// tsQuotedList is the quoted strings of the one `const name = [...]` or `new Set([...])` in source.
func tsQuotedList(t *testing.T, source, name string) []string {
	t.Helper()
	statement := regexp.MustCompile(`(?s)\bconst\s+` + regexp.QuoteMeta(name) + `\s*=\s*(?:new Set\()?\[(.*?)\]`)
	found := statement.FindAllStringSubmatch(source, -1)
	if len(found) != 1 {
		t.Fatalf("%s: found %d `const %s = [...]` statements, want 1. A rename makes this gate read nothing; rename it here too", frontendContactURI, len(found), name)
	}
	var list []string
	for _, quoted := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(found[0][1], -1) {
		list = append(list, quoted[1])
	}
	return list
}

// compareTrunkMark holds the bracketed trunk zero to one rule on both sides: the
// same anchored pattern, applied before the separators take its brackets.
func compareTrunkMark(t *testing.T, source, e164DigitsBody string) {
	t.Helper()
	for raw, want := range map[string]string{"+49 (0) 30 123456": "+4930123456", "+49 30 1234(0)56": "+49301234056"} {
		if got, err := values.ParsePhone(raw); err != nil || got.String() != want {
			t.Errorf("ParsePhone(%q) = %q, %v; want %q: only the mark right after the country code goes", raw, got, err, want)
		}
	}
	markBody, markFlags := tsRegexLiteral(t, source, "NATIONAL_TRUNK_MARK")
	if strings.ContainsAny(markFlags, "gy") {
		t.Errorf("%s: NATIONAL_TRUNK_MARK carries flags %q; the mark is anchored once at the start. Drop them", frontendContactURI, markFlags)
	}
	goMark := withoutCaptures(t, "values.NationalTrunkMarkPattern", values.NationalTrunkMarkPattern)
	if tsMark := withoutCaptures(t, frontendContactURI+" NATIONAL_TRUNK_MARK", markBody); goMark != tsMark {
		t.Errorf("trunk mark drifted: values.NationalTrunkMarkPattern reads %s, %s NATIONAL_TRUNK_MARK reads %s. Change the side that moved", goMark, frontendContactURI, tsMark)
	}
	dropped := regexp.MustCompile(`\.replace\(\s*NATIONAL_TRUNK_MARK\s*,\s*"\$1\$2"\s*\)\s*\.replace\(\s*PHONE_SEPARATORS\b`)
	if !dropped.MatchString(e164DigitsBody) {
		t.Errorf("%s: e164Digits no longer drops NATIONAL_TRUNK_MARK before PHONE_SEPARATORS, and ParsePhone does. Restore `.replace(NATIONAL_TRUNK_MARK, \"$1$2\").replace(PHONE_SEPARATORS, …)`", frontendContactURI)
	}
}

func compareSeparators(t *testing.T, tsClass string) {
	t.Helper()
	parsed, err := syntax.Parse(tsClass, syntax.Perl)
	if err != nil || parsed.Op != syntax.OpCharClass {
		t.Fatalf("%s: PHONE_SEPARATORS %q is no longer one character class (%v); the gate cannot read it", frontendContactURI, tsClass, err)
	}
	var inTS []rune
	for i := 0; i < len(parsed.Rune); i += 2 {
		for r := parsed.Rune[i]; r <= parsed.Rune[i+1]; r++ {
			inTS = append(inTS, r)
		}
	}
	var inGo []rune
	for _, separator := range values.PhoneSeparators() {
		runes := []rune(separator)
		if len(runes) != 1 {
			t.Fatalf("values.PhoneSeparators holds %q; a character class can only mirror single characters", separator)
		}
		inGo = append(inGo, runes[0])
		if got, parseErr := values.ParsePhone("+49" + separator + "30123456"); parseErr != nil || got.String() != "+4930123456" {
			t.Errorf("ParsePhone does not strip %q, which values.PhoneSeparators lists; build its replacer from that list", separator)
		}
	}
	refusesUnlistedCharacters(t, inGo)
	for _, r := range inGo {
		if !slices.Contains(inTS, r) {
			t.Errorf("separator %q: ParsePhone strips it and %s PHONE_SEPARATORS does not. Add it there or drop it from values.PhoneSeparators", r, frontendContactURI)
		}
	}
	for _, r := range inTS {
		if !slices.Contains(inGo, r) {
			t.Errorf("separator %q: %s PHONE_SEPARATORS strips it and ParsePhone does not. Drop it there or add it to values.PhoneSeparators", r, frontendContactURI)
		}
	}
}

// refusesUnlistedCharacters proves PhoneSeparators is the whole stripping rule: a second path
// would strip a character the browser mirror keeps.
func refusesUnlistedCharacters(t *testing.T, listed []rune) {
	t.Helper()
	for r := '\t'; r <= '~'; r++ {
		if unicode.IsDigit(r) || slices.Contains(listed, r) {
			continue
		}
		if _, err := values.ParsePhone("+49" + string(r) + "30123456"); err == nil {
			t.Errorf("ParsePhone strips %q, which values.PhoneSeparators does not list. Add it there, and to PHONE_SEPARATORS in %s", r, frontendContactURI)
		}
	}
}

func compareDialPrefix(t *testing.T, e164DigitsBody string) {
	t.Helper()
	prefix := values.InternationalDialPrefix
	if got, err := values.ParsePhone(prefix + "4930123456"); err != nil || got.String() != "+4930123456" {
		t.Errorf("ParsePhone no longer reads a leading %q as \"+\", and %s still does. Restore it in phone.go or drop it in e164Digits", prefix, frontendContactURI)
	}
	rule := tsDialPrefixRule.FindStringSubmatch(e164DigitsBody)
	if rule == nil {
		t.Errorf("%s: e164Digits no longer reads a leading %q as \"+\", and ParsePhone does. Restore `startsWith(%q) ? `+${x.slice(%d)}``", frontendContactURI, prefix, prefix, len(prefix))
		return
	}
	if sliced, err := strconv.Atoi(rule[2]); rule[1] != prefix || err != nil || sliced != len(prefix) {
		t.Errorf("%s: e164Digits swaps %q (slicing %s) for \"+\"; values.InternationalDialPrefix is %q", frontendContactURI, rule[1], rule[2], prefix)
	}
}

// tsRegexLiteral is the body and flags of the one `const name = /body/flags;` statement in source.
func tsRegexLiteral(t *testing.T, source, name string) (body, flags string) {
	t.Helper()
	statement := regexp.MustCompile(`(?m)^(?:export\s+)?const\s+` + regexp.QuoteMeta(name) + `\s*=\s*/(.+)/([a-z]*);\s*$`)
	found := statement.FindAllStringSubmatch(source, -1)
	if len(found) != 1 {
		t.Fatalf("%s: found %d `const %s = /…/;` statements, want 1. A rename makes this gate read nothing; rename it here too", frontendContactURI, len(found), name)
	}
	return found[0][1], found[0][2]
}

func tsFunctionBody(t *testing.T, source, name string) string {
	t.Helper()
	start := indexAfter(source, "\nfunction "+name+"(")
	if start < 0 {
		start = indexAfter(source, "\nexport function "+name+"(")
	}
	if start < 0 {
		t.Fatalf("%s no longer declares function %s; the gate cannot see how the mirror is applied", frontendContactURI, name)
	}
	end := indexAfter(source[start:], "\n}\n")
	if end < 0 {
		t.Fatalf("%s: function %s is unterminated", frontendContactURI, name)
	}
	return source[start : start+end]
}

// withoutCaptures parses pattern so `\d` and `[0-9]` compare equal, and drops the capture TS needs.
func withoutCaptures(t *testing.T, origin, pattern string) string {
	t.Helper()
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		t.Fatalf("%s: %q does not parse as a regular expression: %v", origin, pattern, err)
	}
	return flattenCaptures(parsed).String()
}

func flattenCaptures(node *syntax.Regexp) *syntax.Regexp {
	var subs []*syntax.Regexp
	for _, sub := range node.Sub {
		sub = flattenCaptures(sub)
		if node.Op == syntax.OpConcat && sub.Op == syntax.OpConcat {
			subs = append(subs, sub.Sub...)
			continue
		}
		subs = append(subs, sub)
	}
	node.Sub = subs
	if node.Op == syntax.OpCapture {
		return node.Sub[0]
	}
	return node
}

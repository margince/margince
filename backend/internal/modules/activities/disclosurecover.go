// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"html"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/platform/htmltext"
	"github.com/margince/margince/backend/internal/shared/ports/messagingrules"
)

// signatureFacts is what a sign-off states, held as whole values.
// A configured line counts as stated only when it equals a whole line, a
// delimited segment or a run of neighbouring segments.
type signatureFacts struct {
	// segments holds the folded form of each line, segment and run of segments.
	segments map[string]bool
	// emails holds each complete address the signature writes.
	emails map[string]bool
}

// segmentDelimiters separate values on one signature line.
const segmentDelimiters = "|·•;,–—\t"

func newSignatureFacts(sign SignOff) signatureFacts {
	text := sign.Text
	if sign.HTML != "" {
		rendered, _ := htmltext.Render(sign.HTML)
		text += "\n" + rendered
	}
	text = html.UnescapeString(text)
	facts := signatureFacts{segments: map[string]bool{}, emails: map[string]bool{}}
	for line := range strings.Lines(text) {
		facts.segments[foldDisclosureWords(line)] = true
		parts := strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(segmentDelimiters, r) })
		for i := range parts {
			for j := i; j < len(parts) && j < i+4; j++ {
				facts.segments[foldDisclosureWords(strings.Join(parts[i:j+1], " "))] = true
			}
		}
	}
	for _, token := range strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`<>()[]",;|`, r)
	}) {
		token = strings.TrimRight(strings.TrimPrefix(strings.ToLower(token), "mailto:"), ".:")
		if strings.Contains(token, "@") {
			facts.emails[token] = true
		}
	}
	return facts
}

// states holds when the signature writes value as a whole.
func (f signatureFacts) states(value string) bool {
	value = strings.TrimSpace(html.UnescapeString(value))
	if strings.Contains(value, "@") && !strings.ContainsAny(value, " \n\t") {
		return f.emails[strings.ToLower(value)]
	}
	folded := foldDisclosureWords(value)
	return strings.TrimSpace(folded) != "" && f.segments[folded]
}

// withoutStatedBySignature drops what the sender's signature already says from
// the disclosure lines, and reports whether it dropped anything. Preview, send
// and evidence all call it, so they agree on what the mail prints.
func withoutStatedBySignature(lines []DisclosureLine, sign SignOff) ([]DisclosureLine, bool) {
	facts := newSignatureFacts(sign)
	if len(facts.segments) == 0 {
		return lines, false
	}
	out := make([]DisclosureLine, 0, len(lines))
	trimmed := false
	for _, line := range lines {
		kept := line.Text
		if !line.Missing() {
			kept = textNotInSignature(line, facts)
		}
		if kept != line.Text {
			trimmed = true
		}
		if kept == "" && !line.Missing() {
			continue
		}
		line.Text = kept
		out = append(out, line)
	}
	return out, trimmed
}

// textNotInSignature answers the words of one stated line the signature does
// not already say.
func textNotInSignature(line DisclosureLine, facts signatureFacts) string {
	if line.Kind == string(messagingrules.ControllerIdentity) {
		return identityNotInSignature(line.Text, facts)
	}
	if facts.states(line.Text) {
		return ""
	}
	return line.Text
}

// identityNotInSignature answers the part of "legal name, then postal address"
// the signature does not state. The name counts when it is a whole value of the
// signature. The street and postcode-and-city lines count together, and only
// when both are stated. Every later line, such as a country or register entry,
// is judged on its own.
func identityNotInSignature(text string, facts signatureFacts) string {
	name, address, _ := strings.Cut(text, "\n")
	kept := []string{}
	if !facts.states(name) {
		kept = append(kept, name)
	}
	separator := "\n"
	parts := strings.Split(address, "\n")
	if len(parts) == 1 {
		parts, separator = strings.Split(address, ", "), ", "
	}
	var keptAddress []string
	for i, part := range parts {
		unit := i < 2 && len(parts) >= 2
		stated := facts.states(part)
		if unit {
			stated = facts.states(parts[0]) && facts.states(parts[1])
		}
		if !stated && strings.TrimSpace(part) != "" {
			keptAddress = append(keptAddress, part)
		}
	}
	if len(keptAddress) > 0 {
		kept = append(kept, strings.Join(keptAddress, separator))
	}
	return strings.Join(kept, "\n")
}

// foldDisclosureWords lowercases and turns every run of punctuation and space into one
// space, so "Main St. 1,\n12345 Town" and "main st 1 12345 town" agree.
func foldDisclosureWords(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck

import (
	"regexp"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const neutralSalutation = "none"

var familiarOpening = regexp.MustCompile(`(?i)^(?:hi|hey|hallo|moin|servus|liebe[r]?|grüß dich|grüss dich|xin chào|chào|thân gửi)(?:$|[^\p{L}])`)

var formalOpening = regexp.MustCompile(`(?i)^(?:sehr\s+geehrt|kính\s+(?:gửi|thưa))`)

// MatchesGreetingChoices enforces explicit choices; absent choices permit the sender’s own titles.
// Model-only title invention is checked separately by wrongSalutation.
func MatchesGreetingChoices(opening string, envelope draftfloor.Envelope, to Grounds) bool {
	if opening == envelope.Greeting(to.FirstName, to.LastName) {
		return true
	}
	greeting, ok := openingPastTitles(opening, to)
	if !ok || !greeting.Closed {
		return false
	}
	stored := greetingregister.Register(envelope.GreetingRegister)
	if stored == greetingregister.Familiar || (stored == greetingregister.Formal && strings.TrimSpace(to.LastName) == "") {
		return matchesFamiliarOpening(opening, greeting, envelope, to)
	}
	if stored == greetingregister.Formal && !matchesFormalOpening(opening, greeting, to) {
		return false
	}
	return matchesSavedSalutation(opening, envelope, to)
}

func matchesFamiliarOpening(opening string, greeting salutation.Greeting, envelope draftfloor.Envelope, to Grounds) bool {
	return greetingSalutation(opening) == "" && !formalOpening.MatchString(opening) && len(greeting.Titles) == 0 &&
		(envelope.Salutation != neutralSalutation || !genderedOpening.MatchString(opening)) &&
		!misaddressed(greeting, Grounds{FirstName: to.FirstName})
}

func matchesFormalOpening(opening string, greeting salutation.Greeting, to Grounds) bool {
	if familiarOpening.MatchString(opening) && greetingSalutation(opening) == "" && !formalOpening.MatchString(opening) && len(greeting.Titles) == 0 {
		return false
	}
	for name := range strings.FieldsSeq(salutation.FoldName(to.LastName)) {
		if !slices.Contains(greeting.Names, name) {
			return false
		}
	}
	return true
}

func matchesSavedSalutation(opening string, envelope draftfloor.Envelope, to Grounds) bool {
	switch envelope.Salutation {
	case "mr", "ms":
		title := greetingSalutation(opening)
		applies := envelope.Formal() && strings.TrimSpace(to.LastName) != "" && envelope.Lang() != textlang.Vietnamese
		return title == envelope.Salutation || (!applies && title == "")
	case neutralSalutation:
		return greetingSalutation(opening) == "" && !genderedOpening.MatchString(opening)
	default:
		return true
	}
}

// OpeningWithSavedChoices carries only the sender's own academic titles into a changed formal greeting.
func OpeningWithSavedChoices(opening string, envelope draftfloor.Envelope, to Grounds) string {
	envelope.LearnedGreeting = ""
	greeting, ok := openingPastTitles(opening, to)
	if !ok || !greeting.Closed || len(greeting.Names) == 0 || len(to.CoRecipients) > 0 || misaddressed(greeting, to) || foreign(greeting, envelope.Lang()) {
		return ""
	}
	if MatchesGreetingChoices(opening, envelope, to) {
		return opening
	}
	first, last := draftfloor.NameLine(to.FirstName), draftfloor.NameLine(to.LastName)
	if greetingregister.Register(envelope.GreetingRegister) == greetingregister.Familiar || last == "" || len(greeting.Titles) == 0 {
		return ""
	}
	envelope.GreetingRegister = string(greetingregister.Formal)
	title := strings.Join(greeting.Titles, " ")
	if envelope.Lang() != textlang.Vietnamese && (envelope.Salutation == "mr" || envelope.Salutation == "ms") {
		last = title + " " + last
	} else {
		first = strings.TrimSpace(title + " " + first)
	}
	return envelope.Greeting(first, last)
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"strings"
	"testing"
)

func TestAnOutcomeWithADateOrTimeIsNotReadAsAPhoneNumber(t *testing.T) {
	for _, outcome := range []string{
		"The kick-off moves to 2026-12-02 10:00.",
		"The kick-off moves to 12/02/2026 10:00.",
		"The site visit is now 2026-12-10 - 2026-12-15.",
	} {
		if leaksEmailText(outcome, "") {
			t.Errorf("%q was refused as a phone number", outcome)
		}
	}
}

func TestAnOutcomeWithAPhoneNumberIsStillRefused(t *testing.T) {
	for _, outcome := range []string{
		"The deadline moves; call +49 30 1234567.",
		"The deadline moves; call 030 12345678.",
		"The deadline moves; call +49 30 1234-56-78.",
		"The deadline moves; call 089 1234-56-78.",
		"The deadline moves; call 030 1234-56-78.",
		"The deadline moves; call 2026-12-02 1234567.",
	} {
		if !leaksEmailText(outcome, "") {
			t.Errorf("%q passed with a phone number", outcome)
		}
	}
}

func TestAnOutcomeCopiedInsideCurlyQuotesIsRefused(t *testing.T) {
	written := "We need the proposal deadline moved from 1 March, because legal is late."
	outcome := "The customer wrote “we need the proposal deadline moved from 1 March”."
	if !leaksEmailText(outcome, written) {
		t.Error("an outcome that copies nine words inside curly quotes passed")
	}
}

func TestAnImpossibleDateIsStillReadAsAPhoneNumber(t *testing.T) {
	if !leaksEmailText("The deadline moves; call 31/02/2026 10:00.", "") {
		t.Error("a phone number shaped like 31 February passed as a date")
	}
	if leaksEmailText("The kick-off moves to 28/02/2026 10:00.", "") {
		t.Error("a real day in February was refused as a phone number")
	}
	if leaksEmailText("The kick-off moves to 29/02/2024 10:00.", "") {
		t.Error("a leap day was refused as a phone number")
	}
	if !leaksEmailText("The deadline moves; call 29/02/2026 10:00.", "") {
		t.Error("29 February of a common year passed as a date")
	}
}

// A vowel sign is part of its word. Split at the signs, two different Hindi
// words share the same consonant fragments and read as a copy.
func TestWordsThatDifferOnlyInTheirVowelSignsAreNotACopy(t *testing.T) {
	written := strings.Repeat("किताब ", copiedRunWords)
	outcome := strings.Repeat("कुतोब ", copiedRunWords)
	if leaksEmailText(outcome, written) {
		t.Error("an outcome sharing only consonants with the message was refused as a copy")
	}
	if !leaksEmailText(written, written) {
		t.Error("an outcome copying the message word for word passed")
	}
}

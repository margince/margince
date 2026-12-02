// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import "testing"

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

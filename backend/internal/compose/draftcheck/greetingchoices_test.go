// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck_test

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/draftcheck"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestSavedChoicesOutrankIncompatibleOpeningsAndKeepCompatibleTitles(t *testing.T) {
	for _, tc := range []struct {
		name, language, register, choice, opening string
		compatible                                bool
	}{
		{"no saved choice", "de", "", "", "Guten Tag Frau Dr. Muster,", true},
		{"formal title kept", "de", "formal", "mr", "Guten Tag Herr Dr. Muster,", true},
		{"corrected gender", "de", "formal", "mr", "Guten Tag Frau Dr. Muster,", false},
		{"neutral choice", "de", "formal", "none", "Guten Tag Herr Dr. Muster,", false},
		{"neutral academic title", "de", "formal", "none", "Guten Tag Dr. Muster,", true},
		{"formal replaces familiar", "de", "formal", "", "Hallo Max,", false},
		{"formal full name", "de", "formal", "", "Hallo Max Muster,", false},
		{"familiar replaces formal", "de", "familiar", "mr", "Guten Tag Herr Dr. Muster,", false},
		{"familiar ignores salutation", "de", "familiar", "mr", "Hallo Max,", true},
		{"familiar rejects surname", "de", "familiar", "", "Hallo Max Muster,", false},
		{"familiar rejects title", "de", "familiar", "", "Hallo Dr. Max,", false},
		{"English title kept", "en", "formal", "ms", "Dear Ms Dr. Muster,", true},
		{"English corrected gender", "en", "formal", "ms", "Dear Mr Dr. Muster,", false},
		{"Ms does not mean Mrs", "en", "formal", "ms", "Dear Mrs Dr. Muster,", false},
		{"mixed honorifics", "en", "formal", "mr", "Dear Mr and Ms Muster,", false},
		{"English missing choice", "en", "formal", "mr", "Dear Max Muster,", false},
		{"English familiar", "en", "familiar", "", "Dear Max,", true},
		{"abbreviated honorific", "de", "formal", "none", "Guten Tag Hr. Dr. Muster,", false},
		{"no register familiar salutation", "de", "", "mr", "Hallo Max,", true},
		{"English no register salutation", "en", "", "mr", "Good morning Max,", true},
		{"Vietnamese saved salutation", "vi", "formal", "ms", "Kính gửi Max Muster,", true},
		{"Vietnamese formal replaces familiar", "vi", "formal", "", "Chào Max Muster,", false},
		{"German formal replaces familiar", "de", "formal", "", "Grüß dich Max Muster,", false},
		{"neutral feminine adjective", "de", "formal", "none", "Sehr geehrte Max Muster,", false},
		{"neutral Vietnamese honorific", "vi", "formal", "none", "Kính gửi ông Max Muster,", false},
		{"neutral familiar adjective", "de", "familiar", "none", "Lieber Max,", false},
		{"Vietnamese formal", "vi", "formal", "", "Kính gửi Max Muster,", true},
		{"Vietnamese familiar", "vi", "familiar", "", "Chào Max,", true},
		{"Vietnamese formal replaced", "vi", "familiar", "", "Kính gửi Max,", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope := draftfloor.Envelope{Language: tc.language, GreetingRegister: tc.register, Salutation: tc.choice}
			to := draftcheck.Grounds{FirstName: "Max", LastName: "Muster"}
			if got := draftcheck.MatchesGreetingChoices(tc.opening, envelope, to); got != tc.compatible {
				t.Fatalf("compatibility = %v, want %v", got, tc.compatible)
			}
			if !tc.compatible {
				body := tc.opening + "\n\nThe scope is agreed."
				got := draftcheck.EnsureGreeting(body, envelope, to)
				if !strings.HasPrefix(got, envelope.Greeting("Max", "Muster")+"\n\n") || !strings.HasSuffix(got, "The scope is agreed.") {
					t.Fatalf("repaired greeting = %q", got)
				}
			}
		})
	}
}

func TestEveryCanonicalGreetingAgreesWithSavedChoices(t *testing.T) {
	for _, lang := range textlang.Shipped {
		for _, register := range []string{"", "formal", "familiar"} {
			for _, salutation := range []string{"", "mr", "ms", "none"} {
				for _, name := range []draftcheck.Grounds{{}, {FirstName: "Max"}, {LastName: "Muster"}, {FirstName: "Max", LastName: "Muster"}, {FirstName: "Max", LastName: "von Muster"}} {
					envelope := draftfloor.Envelope{Language: string(lang), GreetingRegister: register, Salutation: salutation}
					opening := envelope.Greeting(name.FirstName, name.LastName)
					if !draftcheck.MatchesGreetingChoices(opening, envelope, name) {
						t.Errorf("canonical greeting %q rejected for %+v", opening, envelope)
					}
				}
			}
		}
	}
}

func TestFamiliarModelGreetingsKeepSupportedNicknames(t *testing.T) {
	for _, name := range []string{"Alexander", "Anne-Marie"} {
		opening := "Hallo Alex,"
		if name == "Anne-Marie" {
			opening = "Hallo Anne,"
		}
		body := opening + "\n\nThe scope is agreed."
		envelope := draftfloor.Envelope{Language: "de", GreetingRegister: "familiar"}
		if got := draftcheck.EnsureGreeting(body, envelope, draftcheck.Grounds{FirstName: name, LastName: "Muster"}); got != body {
			t.Errorf("nickname replaced: %q", got)
		}
	}
}

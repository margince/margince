// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck_test

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/draftcheck"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

func TestSavedChoicesKeepTheSendersCompatibleAcademicTitles(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, language, register, choice, opening, want string
	}{
		{"changed male honorific", "de", "formal", "mr", "Guten Tag Frau Dr. Muster,", "Sehr geehrter Herr Dr. Muster,"},
		{"neutral honorific", "de", "formal", "none", "Guten Tag Herr Prof. Dr. Muster,", "Guten Tag Prof. Dr. Max Muster,"},
		{"changed English honorific", "en", "formal", "ms", "Dear Mr Dr. Muster,", "Dear Ms Dr. Muster,"},
		{"own formal style without saved register", "en", "", "ms", "Dear Mr Dr. Muster,", "Dear Ms Dr. Muster,"},
		{"changed honorific before a title that closes early", "de", "formal", "mr", "Guten Tag Frau Mag. Muster,", "Sehr geehrter Herr Mag. Muster,"},
		{"compatible opening", "de", "formal", "ms", "Guten Tag Frau Dr. Muster,", "Guten Tag Frau Dr. Muster,"},
		{"unset choices", "de", "", "", "Guten Tag Frau Dr. Muster,", "Guten Tag Frau Dr. Muster,"},
		{"familiar drops formal titles", "de", "familiar", "mr", "Guten Tag Frau Dr. Muster,", ""},
		{"other recipient", "de", "formal", "mr", "Guten Tag Frau Dr. Andere,", ""},
		{"foreign opening", "en", "formal", "mr", "Guten Tag Frau Dr. Muster,", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope := draftfloor.Envelope{Language: tc.language, GreetingRegister: tc.register, Salutation: tc.choice}
			to := draftcheck.Grounds{FirstName: "Max", LastName: "Muster"}
			got := draftcheck.OpeningWithSavedChoices(tc.opening, envelope, to)
			if got != tc.want {
				t.Fatalf("opening = %q, want %q", got, tc.want)
			}
			if got != "" {
				envelope.LearnedGreeting = got
				repaired := draftcheck.EnsureGreeting("Hallo Max,\n\nThe scope is agreed.", envelope, to)
				if !strings.HasPrefix(repaired, got+"\n\n") || !strings.HasSuffix(repaired, "The scope is agreed.") {
					t.Fatalf("repair lost the resolved greeting: %q", repaired)
				}
			}
		})
	}
}

func TestGroupsAndMissingSurnamesDoNotBorrowFormalTitles(t *testing.T) {
	t.Parallel()
	envelope := draftfloor.Envelope{Language: "de", GreetingRegister: "formal", Salutation: "mr"}
	for _, to := range []draftcheck.Grounds{{FirstName: "Max"}, {FirstName: "Max", LastName: "Muster", CoRecipients: []string{"Eva"}}} {
		opening := "Guten Tag Frau Dr. Muster,"
		if to.LastName == "" {
			opening = "Guten Tag Frau Dr. Max,"
		}
		if got := draftcheck.OpeningWithSavedChoices(opening, envelope, to); got != "" {
			t.Fatalf("borrowed title: %q", got)
		}
	}
}

func TestATitledGreetingIsKeptWhole(t *testing.T) {
	t.Parallel()
	to := draftcheck.Grounds{FirstName: "Eva", LastName: "Huber"}
	for _, tc := range []struct{ language, greeting string }{
		{"de", "Guten Tag Mag. Huber,"},
		{"de", "Guten Tag Mag. Eva Huber,"},
		{"de", "Guten Tag Ing. Huber,"},
		{"vi", "Kính gửi TS. Huber,"},
		{"vi", "Kính gửi PGS.TS. Huber,"},
	} {
		for _, register := range []string{"", "formal"} {
			body := tc.greeting + "\n\nThe scope is agreed."
			envelope := draftfloor.Envelope{Language: tc.language, GreetingRegister: register}
			if got := draftcheck.EnsureGreeting(body, envelope, to); got != body {
				t.Errorf("register %q: %q became %q", register, body, got)
			}
		}
	}
}

func TestATitledGreetingIsReplacedWhole(t *testing.T) {
	t.Parallel()
	to := draftcheck.Grounds{FirstName: "Eva", LastName: "Huber"}
	for _, tc := range []struct{ register, greeting, want string }{
		{"familiar", "Guten Tag Mag. Huber,", "Hallo Eva,"},
		{"familiar", "Guten Tag Mag. Ing. Huber,", "Hallo Eva,"},
		{"familiar", "Hallo Mag. Eva,", "Hallo Eva,"},
		{"formal", "Guten Tag Mag. Andere,", "Guten Tag Eva Huber,"},
		{"formal", "Guten Tag Frau Mag. Huber,", "Guten Tag Eva Huber,"},
	} {
		envelope := draftfloor.Envelope{Language: "de", GreetingRegister: tc.register}
		got := draftcheck.EnsureGreeting(tc.greeting+"\n\nDas Angebot steht.", envelope, to)
		if want := tc.want + "\n\nDas Angebot steht."; got != want {
			t.Errorf("%s: %q became %q, want %q", tc.register, tc.greeting, got, want)
		}
	}
}

// "Ing" is a title and a first name, and a full stop may simply end the greeting.
func TestAGreetingClosedByAFullStopKeepsTheMessageAfterIt(t *testing.T) {
	t.Parallel()
	envelope := draftfloor.Envelope{Language: "en"}
	for _, message := range []string{"How are you", "Thanks for the call.", "Thanks.", "Thanks, see you."} {
		body := "Hi Ing. " + message
		if got := draftcheck.EnsureGreeting(body, envelope, draftcheck.Grounds{FirstName: "Ing", LastName: "Verhoeven"}); got != body {
			t.Errorf("%q to Ing became %q", body, got)
		}
		if got, want := draftcheck.EnsureGreeting(body, envelope, draftcheck.Grounds{FirstName: "Eva"}), "Hi Eva,\n\n"+message; got != want {
			t.Errorf("%q to Eva became %q, want %q", body, got, want)
		}
	}
}

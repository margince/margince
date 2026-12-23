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
		{"de", "Guten Tag Mag. phil. Eva Huber,"},
		{"de", "Guten Tag Mag. rer. nat. Eva Huber,"},
		{"en", "Dear Dipl. phil. Eva Huber,"},
		{"vi", "Kính gửi Mag. phil. Eva Huber,"},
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
		{"familiar", "Hallo Dr.", "Hallo Eva,"},
		{"familiar", "Guten Tag Mag. phil. Eva Huber,", "Hallo Eva,"},
		{"formal", "Guten Tag Frau Mag. Huber,", "Guten Tag Eva Huber,"},
	} {
		envelope := draftfloor.Envelope{Language: "de", GreetingRegister: tc.register}
		got := draftcheck.EnsureGreeting(tc.greeting+"\n\nDas Angebot steht.", envelope, to)
		if want := tc.want + "\n\nDas Angebot steht."; got != want {
			t.Errorf("%s: %q became %q, want %q", tc.register, tc.greeting, got, want)
		}
	}
}

// A full stop after "Ing." or "Mag." may simply end the greeting, so words that
// name no recipient stay in the message.
func TestATitleBeforeAnyOtherWordClosesTheGreeting(t *testing.T) {
	t.Parallel()
	eva := draftcheck.Grounds{FirstName: "Eva", LastName: "Huber"}
	ing := draftcheck.Grounds{FirstName: "Ing", LastName: "Verhoeven"}
	for _, tc := range []struct {
		to         draftcheck.Grounds
		body, want string
	}{
		{ing, "Hi Ing. How are you", "Hi Ing. How are you"},
		{ing, "Hi Ing. Thanks.", "Hi Ing. Thanks."},
		{ing, "Hi Ing. Thanks,\nI will call you tomorrow.", "Hi Ing. Thanks,\nI will call you tomorrow."},
		{ing, "Hi Ing. Great call,\n\nAnna agreed.", "Hi Ing. Great call,\n\nAnna agreed."},
		{eva, "Hi Ing. How are you", "Hi Eva,\n\nHow are you"},
		{eva, "Hi Ing. Thanks, see you.", "Hi Eva,\n\nThanks, see you."},
		{eva, "Hi Ing. Thanks,\nI will call you tomorrow.", "Hi Eva,\n\nThanks,\nI will call you tomorrow."},
		{eva, "Hi Ing. Great call,\n\nAnna agreed.", "Hi Eva,\n\nGreat call,\n\nAnna agreed."},
		{eva, "Hi Mag. Andere,\n\nAnna agreed.", "Hi Eva,\n\nAndere,\n\nAnna agreed."},
		{eva, "Hi Mag. phil. Andere,\n\nAnna agreed.", "Hi Eva,\n\nphil. Andere,\n\nAnna agreed."},
		{eva, "Hi Huber Mag.\n\nAnna agreed.", "Hi Eva,\n\nAnna agreed."},
		{eva, "Hi Huber Mag. All,\n\nAnna agreed.", "Hi Eva,\n\nAll,\n\nAnna agreed."},
		{eva, "Hi Mag.\n\nAnna agreed.", "Hi Eva,\n\nAnna agreed."},
	} {
		if got := draftcheck.EnsureGreeting(tc.body, draftfloor.Envelope{Language: "en"}, tc.to); got != tc.want {
			t.Errorf("%q to %s became %q, want %q", tc.body, tc.to.FirstName, got, tc.want)
		}
	}
}

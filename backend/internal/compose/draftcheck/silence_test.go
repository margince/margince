// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestDraftsNeverCountSilenceBackAtTheRecipient(t *testing.T) {
	for _, tt := range []struct {
		lang textlang.Lang
		body string
		want bool
	}{
		{textlang.English, "I haven't heard from you in 10 days.", true},
		{textlang.English, "It has been 10 days since my email.", true},
		{textlang.German, "Seit 10 Tagen habe ich nichts gehört.", true},
		{textlang.German, "Seit drei Wochen habe ich nichts gehört.", true},
		{textlang.Vietnamese, "Đã 10 ngày chưa nhận được phản hồi.", true},
		{textlang.Vietnamese, "Chưa nhận được trả lời trong 10 ngày.", true},
		{textlang.English, "Perhaps my email of 1 September got lost.", false},
		{textlang.German, "Vielleicht ist meine Mail vom 1. September untergegangen.", false},
		{textlang.Vietnamese, "Xin nhắc lại thư ngày 1 tháng 9.", false},
	} {
		t.Run(tt.body, func(t *testing.T) {
			found := false
			for _, f := range Body(tt.body, tt.lang, convstate.BandWeeks, Grounds{}) {
				if f.Rule == RuleSilenceCount {
					found = true
				}
			}
			if found != tt.want {
				t.Fatalf("silence finding = %v, want %v", found, tt.want)
			}
		})
	}
}

func TestOneFamiliarFormAmongFormalFormsIsMixed(t *testing.T) {
	for _, body := range []string{"Bitte geben Sie Bescheid. Wir danken Ihnen. Ihr Angebot liegt vor. Ich freue mich auf Dich.", "Du hast gefragt. Dein Angebot passt. Danke Dir. Bitte melden Sie sich."} {
		if !mixedRegister(body) {
			t.Fatalf("mixed register not found in %q", body)
		}
	}
	if mixedRegister("Bitte geben Sie Bescheid. Wir danken Ihnen. Ihr Angebot liegt vor.") {
		t.Fatal("formal-only mail is mixed")
	}
}

func TestLearnedGreetingIsKeptAndReplacesNeutralGreeting(t *testing.T) {
	e := draftfloor.Envelope{Language: "de", Register: "Sie", LearnedGreeting: "Guten Tag Herr Dr. Muster,"}
	to := Grounds{FirstName: "Max", LastName: "Muster"}
	for _, opening := range []string{e.LearnedGreeting, "Guten Tag Max Muster,", "Max,"} {
		got := EnsureGreeting(opening+"\n\nBitte bestätigen Sie den Termin.", e, to)
		want := e.LearnedGreeting + "\n\nBitte bestätigen Sie den Termin."
		if got != want {
			t.Fatalf("greeting = %q, want %q", got, want)
		}
	}
}

func TestLearnedGreetingKeepsANameOnlyRunOnSentence(t *testing.T) {
	e := draftfloor.Envelope{Language: "de", LearnedGreeting: "Guten Tag Herr Dr. Muster,"}
	body := "Max, könnten Sie bitte den Umfang bestätigen?\n\nDanke."
	got := EnsureGreeting(body, e, Grounds{FirstName: "Max", LastName: "Muster"})
	want := e.LearnedGreeting + "\n\nkönnten Sie bitte den Umfang bestätigen?\n\nDanke."
	if got != want {
		t.Fatalf("repair = %q, want %q", got, want)
	}
	if got := EnsureGreeting("Max,", e, Grounds{FirstName: "Max", LastName: "Muster"}); got != e.LearnedGreeting {
		t.Fatalf("empty message = %q", got)
	}
}

func TestSilenceChecksDistinguishFollowUpsFromDeliveryAndWorkDurations(t *testing.T) {
	for _, tt := range []struct {
		body string
		lang textlang.Lang
		want bool
	}{
		{"Seit einem Monat habe ich nichts von Ihnen gehört.", textlang.German, true},
		{"Seit einem Tag habe ich keine Rückmeldung.", textlang.German, true},
		{"Seit über drei Wochen habe ich nichts gehört.", textlang.German, true},
		{"Vor zwei Wochen habe ich Ihnen geschrieben.", textlang.German, true},
		{"Die Lieferung ist seit 3 Tagen unterwegs.", textlang.German, false},
		{"Wir arbeiten seit drei Monaten daran.", textlang.German, false},
		{"It's been two weeks.", textlang.English, true},
		{"I haven't heard from you in a few weeks.", textlang.English, true},
		{"I have not heard from you in over a month.", textlang.English, true},
		{"The shipment has been travelling for two weeks.", textlang.English, false},
	} {
		t.Run(tt.body, func(t *testing.T) {
			findings := statedSilence(tt.body, tt.lang)
			if (len(findings) > 0) != tt.want {
				t.Fatalf("findings = %+v", findings)
			}
			for _, f := range findings {
				if f.Phrase != "a count of the silence" {
					t.Fatal("draft words escaped into feedback")
				}
			}
		})
	}
	if findings := Body("Seit drei Wochen habe ich nichts gehört.", textlang.German, convstate.BandNone, Grounds{}); len(findings) > 0 {
		for _, f := range findings {
			if f.Rule == RuleSilenceCount {
				t.Fatal("a first touch was checked for follow-up silence")
			}
		}
	}
}

func TestGermanThirdPartyVerbsKeepTheAddressRegister(t *testing.T) {
	for _, body := range []string{"Du kennst Anna. Sie hat den Umfang bestätigt.", "Dein Team hat zugesagt. Ihr seid bereit.", "Du weißt Bescheid. Sie ist nächste Woche dabei."} {
		if mixedRegister(body) {
			t.Fatalf("third-party verb or familiar plural misread: %q", body)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package promisenames

import "testing"

func TestAColleagueIsNamedByTheirWrittenName(t *testing.T) {
	t.Parallel()
	for sentence, want := range map[string]bool{
		"Demo on the 5th with Robin.":          true,
		"Robin Weber sends it by Friday.":      true,
		"Demo with robin.":                     false,
		"Robinson sends it by Friday.":         false,
		"Demo on the 5th with Rob.":            false,
		"Mail Robin's notes to Ines on Friday": true,
	} {
		if got := NamesColleague(SentenceWords(sentence), "Robin Weber", ""); got != want {
			t.Errorf("%q names Robin Weber: %v, want %v", sentence, got, want)
		}
	}
	if !NamesColleague(SentenceWords("Danke, Lena macht das."), "Magdalena Huber", "Lena") {
		t.Error("the chosen greeting name is not read as the colleague's")
	}
	if !NamesColleague(SentenceWords("Ask Al to send it."), "Dr. Gore", "Al") {
		t.Error("a chosen greeting name that is also a particle is not read as the colleague's")
	}
}

func TestATitleIsNoPartOfAColleaguesName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		display, sentence string
		want              bool
	}{
		{"Dr. Sofia Meier", "Demo on the 5th with Sofia.", true},
		{"Dr. Sofia Meier", "Sofia Meier sends it by Friday.", true},
		{"Dr. Sofia Meier", "Dr. Sofia Meier sends it by Friday.", true},
		{"Dr. Sofia Meier", "Demo on the 5th with Dr. Weiss.", false},
		{"Dr Sofia Meier", "Demo on the 5th with Dr. Weiss.", false},
		{"Prof. Dr. Jan Weber", "Demo on the 5th with Jan.", true},
		{"Mag Olsen", "Demo on the 5th with Mag.", true},
		{"Dr. Winter", "Dr. Winter sends it by Friday.", true},
		{"Dr. Winter", "Demo im Winter.", false},
		{"Dr. Van Dijk", "Van Dijk sends it by Friday.", true},
		{"Dr. Van Dijk", "Dr. Van Dijk sends it by Friday.", true},
		{"Dr. van Dijk", "Dr. van Dijk sends it by Friday.", true},
		{"Dr. van Dijk", "Send it with van Dijk.", true},
		{"van Dijk", "Send it with van Dijk.", true},
		{"van Dijk", "Dr. van Dijk sends it by Friday.", true},
		{"van Dijk", "Dipl.-Ing. van Dijk sends it by Friday.", true},
		{"van Dijk", "Herr van Dijk sends it by Friday.", true},
		{"van Dijk", "van Dijk sends it by Friday.", true},
		{"Dr. van Dijk", "van Dijk sends it by Friday.", true},
		{"Dr. van Dijk", "Jan van Dijk sends the offer by Friday.", false},
		{"van Dijk", "Jan van Dijk sends the offer by Friday.", false},
		{"Dr. Van Dijk", "Ask Van Dijk for the offer.", true},
		{"Dr. Le Van Minh", "On Monday Le Van Minh sends the offer.", true},
		{"Dr. Al Gore", "Ask Al Gore to send it.", true},
		{"Dr. Al Gore", "Al sends it by Friday.", true},
		{"Mr. Van Nguyen", "Van will send the offer by Friday.", true},
		{"Mr. Van Nguyen", "Demo on the 5th with the van.", false},
		{"Dr. van Dijk", "Van will send the offer by Friday.", false},
		{"Jan van Dijk", "Jan van Dijk sends the offer by Friday.", true},
		{"Van Nguyen", "Ask Van Nguyen for the offer.", true},
		{"van Dijk", "Demo on the 5th with the van.", false},
		{"Dr. van Dijk", "Demo on the 5th with the van.", false},
		{"Dr.", "Demo on the 5th with Dr. Weiss.", false},
	} {
		if got := NamesColleague(SentenceWords(tc.sentence), tc.display, ""); got != tc.want {
			t.Errorf("%q names %q: %v, want %v", tc.sentence, tc.display, got, tc.want)
		}
	}
}

func TestAWriterSpeakingOfThemselvesIsTheSubject(t *testing.T) {
	t.Parallel()
	for sentence, want := range map[string]bool{
		"I'll send it with Robin.":          true,
		"I’ll send it with Robin.":          true,
		"We send it by Friday.":             true,
		"Wir schicken es bis Freitag.":      true,
		"Demo with Robin on the 5th.":       false,
		"Imagine the demo on the 5th.":      false,
		"Let's book the demo with Robin.":   true,
		"Robin will send me the pricing.":   false,
		"Robin schickt mir die Unterlagen.": false,
		"Our team sends it by Friday.":      false,
	} {
		if got := WriterIsTheSubject(sentence); got != want {
			t.Errorf("%q has the writer as the subject: %v, want %v", sentence, got, want)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

import "testing"

// first differs from given only for a Vietnamese name, whose given name comes last.
func TestAGreetingSkipsTheTitlesBeforeAName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ display, given, first string }{
		{"Dr. Sofia Meier", "Sofia", "Sofia"},
		{"Prof. Dr. Jan Weber", "Jan", "Jan"},
		{"TS. Nguyễn Thu Hà", "Hà", "Nguyễn"},
		{"PGS.TS. Nguyễn Văn An", "An", "Nguyễn"},
		{"GS.TS Trần Văn Minh", "Minh", "Trần"},
		{"Dr Sofia Meier", "Sofia", "Sofia"},
		{"DR. Sofia Meier", "Sofia", "Sofia"},
		{"Dipl.-Ing. Max Bauer", "Max", "Max"},
		{"Dr.-Ing. Max Bauer", "Max", "Max"},
		{"Dr. med. Anna Schmidt", "Anna", "Anna"},
		{"Dr. rer. nat. Jan Weber", "Jan", "Jan"},
		{"Prof. Dr. h.c. Eva Lang", "Eva", "Eva"},
		{"Mag. Eva Huber", "Eva", "Eva"},
		{"Mag Olsen", "Mag", "Mag"},
		{"Ing Verhoeven", "Ing", "Ing"},
		{"Dr. C. Weber", "C.", "C."},
		{"J. Robert Hale", "J.", "J."},
		{"Med. Anna Schmidt", "Med.", "Med."},
		{"med. Anna Schmidt", "med.", "med."},
		{"Sofia Dr. Meier", "Sofia", "Sofia"},
		{"Dr.", "", ""},
		{"Prof. Dr.", "", ""},
		{"Dr. med.", "", ""},
		{"", "", ""},
	} {
		if got := GivenName(tc.display); got != tc.given {
			t.Errorf("GivenName(%q) = %q, want %q", tc.display, got, tc.given)
		}
		if got := FirstName(tc.display); got != tc.first {
			t.Errorf("FirstName(%q) = %q, want %q", tc.display, got, tc.first)
		}
	}
	if got := GivenName("Dr. an@example.test"); got != "" {
		t.Errorf("a title beside an address greeted %q, want no name", got)
	}
}

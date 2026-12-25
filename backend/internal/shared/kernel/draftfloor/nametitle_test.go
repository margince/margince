// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

import "testing"

// first differs from given for a Vietnamese name, whose given name comes last.
// It is empty for titles alone or a surname alone.
func TestAGreetingSkipsTheTitlesBeforeAName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ display, given, first string }{
		{"Dr. Sofia Meier", "Sofia", "Sofia"},
		{"Prof. Dr. Jan Weber", "Jan", "Jan"},
		{"TS. Nguyễn Thu Hà", "Hà", "Nguyễn"},
		{"PGS.TS. Nguyễn Văn An", "An", "Nguyễn"},
		{"GS.TS Trần Văn Minh", "Minh", "Trần"},
		{"Dr Sofia Meier", "Sofia", "Sofia"},
		{"Dr. Weiss", "Weiss", ""},
		{"Priya", "Priya", "Priya"},
		{"DR. Sofia Meier", "Sofia", "Sofia"},
		{"Dr.\nSofia Meier", "Sofia", "Sofia"},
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
		{"Dr\u202e. Anna Weiss", "Anna", "Anna"},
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

func TestANameIsSplitAfterItsTitles(t *testing.T) {
	t.Parallel()
	for full, want := range map[string][3]string{
		"Dr. Anne Weiss":            {"Dr.", "Anne", "Weiss"},
		"Prof. Dr. Anne von der Au": {"Prof. Dr.", "Anne", "von der Au"},
		"Dr. Weiss":                 {"Dr.", "", "Weiss"},
		"Anne Weiss":                {"", "Anne", "Weiss"},
		"Dr\u202e. Anna Weiss":      {"Dr.", "Anna", "Weiss"},
		"  Anne \n Weiss-Konrad ":   {"", "Anne", "Weiss-Konrad"},
		"Priya":                     {"", "Priya", ""},
		"Dr.":                       {"Dr.", "", ""},
		"":                          {"", "", ""},
	} {
		if titles, first, last := SplitName(full); [3]string{titles, first, last} != want {
			t.Errorf("%q split into %q, want %q", full, [3]string{titles, first, last}, want)
		}
	}
}

func TestASurnameAfterATitleOrOpeningWithAParticleIsNoFirstName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ full, titles, first, last, given string }{
		{"Dr. van Dijk", "Dr.", "", "van Dijk", "van Dijk"},
		{"Dr. von der Au", "Dr.", "", "von der Au", "von der Au"},
		{"Dr. Van Dijk", "Dr.", "", "Van Dijk", "Van Dijk"},
		{"van Dijk", "", "", "van Dijk", "van Dijk"},
		{"von der Au", "", "", "von der Au", "von der Au"},
		{"Van Nguyen", "", "Van", "Nguyen", "Van"},
		{"Al Gore", "", "Al", "Gore", "Al"},
		{"Dr. Al Gore", "Dr.", "", "Al Gore", "Al Gore"},
		{"Dr. Jan van Dijk", "Dr.", "Jan", "van Dijk", "Jan"},
		{"Dr. Le Van Minh", "Dr.", "", "Le Van Minh", "Minh"},
		{"Dr. Le Minh", "Dr.", "", "Le Minh", "Minh"},
		{"van", "", "van", "", "van"},
		{"Dr. Van", "Dr.", "", "Van", "Van"},
		{"Dr med Weiss", "Dr med", "", "Weiss", "Weiss"},
		{"Dr rer nat Jan Weber", "Dr rer nat", "Jan", "Weber", "Jan"},
		{"Dr. Phil Weiss", "Dr.", "Phil", "Weiss", "Phil"},
		{"Dr c Weiss", "Dr", "c", "Weiss", "c"},
		{"Mag Olsen", "", "Mag", "Olsen", "Mag"},
		{"Ing Verhoeven", "", "Ing", "Verhoeven", "Ing"},
		{"TS Nguyen", "", "TS", "Nguyen", "TS"},
		{"Dipl Weber", "Dipl", "", "Weber", "Weber"},
		{"Ths Nguyen", "Ths", "", "Nguyen", "Nguyen"},
		{"Dipl Ing Weber", "Dipl Ing", "", "Weber", "Weber"},
		{"Dr Ing Weber", "Dr Ing", "", "Weber", "Weber"},
		{"Dipl Ing Anna Weber", "Dipl Ing", "Anna", "Weber", "Anna"},
		{"Dipl-Ing Anna Weber", "Dipl-Ing", "Anna", "Weber", "Anna"},
		{"PGS TS Nguyễn Văn An", "PGS TS", "Nguyễn", "Văn An", "An"},
		{"Dr. Mag Olsen", "Dr. Mag", "", "Olsen", "Olsen"},
		{"Ms Mag Olsen", "Ms", "Mag", "Olsen", "Mag"},
		{"Mr. Ing Verhoeven", "Mr.", "Ing", "Verhoeven", "Ing"},
		{"Mr phil Collins", "Mr", "phil", "Collins", "phil"},
		{"Mr Dr med Weiss", "Mr Dr med", "", "Weiss", "Weiss"},
		{"Dipl Kfm Weber", "Dipl Kfm", "", "Weber", "Weber"},
		{"Dipl Ing FH Weber", "Dipl Ing FH", "", "Weber", "Weber"},
		{"Prof Dr Ir Jansen", "Prof Dr Ir", "", "Jansen", "Jansen"},
		{"Prof Dr PD Weiss", "Prof Dr PD", "", "Weiss", "Weiss"},
		{"PD Weber", "", "PD", "Weber", "PD"},
		{"Inf. Weber", "", "Inf.", "Weber", "Inf."},
		{"Univ. Wien", "", "Univ.", "Wien", "Univ."},
		{"Univ. Bibliothek Wien", "", "Univ.", "Bibliothek Wien", "Univ."},
		{"Dipl.-Kfm. Weber", "Dipl.-Kfm.", "", "Weber", "Weber"},
		{"Dipl-Kfm Weber", "Dipl-Kfm", "", "Weber", "Weber"},
		{"Univ-Prof Weiss", "Univ-Prof", "", "Weiss", "Weiss"},
		{"Dr. Univ. Weiss", "Dr. Univ.", "", "Weiss", "Weiss"},
		{"Dr. med.univ. Anna Huber", "Dr. med.univ.", "Anna", "Huber", "Anna"},
		{"Dr. theol.habil. Weiss", "Dr. theol.habil.", "", "Weiss", "Weiss"},
		{"Ir. Jansen", "Ir.", "", "Jansen", "Jansen"},
		{"Drs Jansen", "Drs", "", "Jansen", "Jansen"},
		{"Univ.-Prof. Dr. Weiss", "Univ.-Prof. Dr.", "", "Weiss", "Weiss"},
		{"Dr med univ Anna Huber", "Dr med univ", "Anna", "Huber", "Anna"},
		{"Prof Dr theol mult Weiss", "Prof Dr theol mult", "", "Weiss", "Weiss"},
	} {
		want := [3]string{tc.titles, tc.first, tc.last}
		if titles, first, last := SplitName(tc.full); [3]string{titles, first, last} != want {
			t.Errorf("%q split into %q, want %q", tc.full, [3]string{titles, first, last}, want)
		}
		if got := FirstName(tc.full); got != tc.first {
			t.Errorf("FirstName(%q) = %q, want %q", tc.full, got, tc.first)
		}
		if got := GivenName(tc.full); got != tc.given {
			t.Errorf("GivenName(%q) = %q, want %q", tc.full, got, tc.given)
		}
	}
}

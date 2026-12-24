// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import "testing"

func TestAStoredFirstNameThatIsOnlyATitle(t *testing.T) {
	t.Parallel()
	for first, want := range map[string]bool{
		"Dr": true, "Prof": true, "med": true, "Med": true, "Herr": true, "Frau": true, "Mr": true,
		"": false, "Mag": false, "Ing": false, "mag": false, "Phil": false, "Anna": false, "Drew": false,
	} {
		if got := isOnlyATitle(first); got != want {
			t.Errorf("isOnlyATitle(%q) = %v, want %v", first, got, want)
		}
	}
}

func TestAReadingReplacesOnlyTheTitleOfTheSameName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		full, first, last, header, address string
		want                               bool
	}{
		{"Dr Weiss", "Dr", "Weiss", "Prof Dr Weiss", "w@example.com", true},
		{"Dr von Weiss", "Dr", "von Weiss", "Prof Dr von Weiss", "w@example.com", true},
		{"Dr Med", "Dr", "Med", "", "dr.med@example.com", true},
		{"Dr Weiss", "Dr", "Weiss", "", "weiss@example.com", true},
		{"Dr Weiss", "Dr", "Weiss", "", "aw@example.com", false},
		{"Dr Weiss", "Dr", "Weiss", "Anna Weiss", "w@example.com", false},
		{"Anna Weiss", "Dr", "Weiss", "Prof Dr Weiss", "w@example.com", false},
		{"Anna Weiss", "Anna", "Weiss", "Weiss", "w@example.com", false},
	} {
		stored := contactNameColumns{full: tc.full, first: &tc.first, last: &tc.last}
		if got := stored.losesOnlyItsTitle(ParseContactName(tc.header, tc.address)); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}

func TestMailsThatReadDifferentlyAgreeOnNoName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		headers []string
		want    bool
	}{
		{nil, false},
		{[]string{""}, true},
		{[]string{"Prof Dr Weiss", "Dr Weiss", ""}, true},
		{[]string{"Prof Dr Weiss", "Anna Weiss"}, false},
	} {
		if _, got := agreedReading(tc.headers, "dr.weiss@example.com"); got != tc.want {
			t.Errorf("agreedReading(%q) agreed = %v, want %v", tc.headers, got, tc.want)
		}
	}
}

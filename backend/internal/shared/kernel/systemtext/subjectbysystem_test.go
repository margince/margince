// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package systemtext

import "testing"

func TestASubjectIsTheSystemsOnlyWhenItIsItsSentenceOrItsModelsProse(t *testing.T) {
	sentence, empty := "Send Alice the offer", ""
	cases := map[string]struct {
		subject *string
		parts   []string
		want    bool
	}{
		"its own sentence":      {&sentence, nil, true},
		"prose its model wrote": {nil, []string{"subject"}, true},
		"only the body":         {nil, []string{"body"}, false},
		"an empty display":      {&empty, nil, false},
		"nothing stated":        {nil, nil, false},
	}
	for name, tc := range cases {
		if got := SubjectBySystem(tc.subject, tc.parts); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

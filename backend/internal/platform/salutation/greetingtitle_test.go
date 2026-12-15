// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package salutation

import (
	"slices"
	"testing"
)

func TestAcademicTitlesAreSeparateFromTheRecipientsName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		opening       string
		titles, names []string
	}{
		{"Guten Tag Frau Dr. Muster,", []string{"Dr."}, []string{"muster"}},
		{"Guten Tag Herr Prof. Dr. Muster,", []string{"Prof.", "Dr."}, []string{"muster"}},
		{"Guten Tag Herr Prof.Dr. Muster,", []string{"Prof.Dr."}, []string{"muster"}},
		{"Dear Professor Muster,", []string{"Professor"}, []string{"muster"}},
		{"Dear J. Muster,", nil, []string{"muster"}},
		{"Guten Tag Max Dr. Muster,", nil, []string{"max", "muster"}},
		{"Hello Max,\n\nProfessor Other writes next.", nil, []string{"max"}},
	} {
		t.Run(tc.opening, func(t *testing.T) {
			got, ok := Opening(tc.opening)
			if !ok || !got.Closed || !slices.Equal(got.Titles, tc.titles) || !slices.Equal(got.Names, tc.names) {
				t.Fatalf("opening = %+v, want titles %v and names %v", got, tc.titles, tc.names)
			}
		})
	}
}

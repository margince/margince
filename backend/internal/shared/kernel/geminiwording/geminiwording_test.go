// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package geminiwording_test

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/geminiwording"
)

func TestNotesTitleIsTheQuotedTitleInAnyLanguageAndQuoteStyle(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, subject, want string
		ok                  bool
	}{
		{"English straight", `Notes: "Quarterly Review" Nov 3, 2026`, "quarterly review", true},
		{"English curly", "Notes: “Kick-off  Review” Nov 3, 2026", "kick-off review", true},
		{"German low and high", "Notizen: „Kick-off review“ 12.11.2026", "kick-off review", true},
		{"German closing high both sides", "Notizen: ”Kick-off review” 12.11.2026", "kick-off review", true},
		{"Vietnamese", "Ghi chú: “Họp kế hoạch” 12 thg 11, 2026", "họp kế hoạch", true},
		{"French guillemets", "Notes : « Revue trimestrielle » 12 nov. 2026", "revue trimestrielle", true},
		{"single low and high", "Notizen: ‚Kick-off‘ 12.11.2026", "kick-off", true},
		{"single curly", "Notes: ‘Kick-off’ Nov 12, 2026", "kick-off", true},
		{"Japanese brackets", "メモ: 「定例会議」 2026/11/12", "定例会議", true},
		{"quote inside the title", `Notes: "He said "hi" today" Nov 3, 2026`, `he said "hi" today`, true},
		{"apostrophe inside the title", "Notes: “Ada’s review” Nov 3, 2026", "ada’s review", true},
		{"forwarded", `Fwd: Notes: "Review" Nov 3, 2026`, "", false},
		{"no prefix", `"Review" Nov 3, 2026`, "", false},
		{"no quote", `Review notes`, "", false},
		{"empty title", `Notes: "" Nov 3, 2026`, "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, ok := geminiwording.NotesTitle(test.subject)
			if got != test.want || ok != test.ok {
				t.Errorf("NotesTitle(%q) = %q, %v, want %q, %v", test.subject, got, ok, test.want, test.ok)
			}
		})
	}
}

func TestDocTitlesAreMatchedByTheirGoogleEnding(t *testing.T) {
	t.Parallel()
	for title, want := range map[string][2]bool{
		"Review - 2026/10/30 10:00 CET -  Notes by Gemini ": {true, false},
		"Review – Notizen von Gemini":                       {true, false},
		"Review - Ghi chú của Gemini":                       {true, false},
		"Review - Transcript":                               {false, true},
		"Review - Transkript":                               {false, true}, //nolint:misspell // German title
		"Agenda":                                            {false, false},
	} {
		if got := geminiwording.IsNotesDocTitle(title); got != want[0] {
			t.Errorf("IsNotesDocTitle(%q) = %v, want %v", title, got, want[0])
		}
		if got := geminiwording.IsTranscriptDocTitle(title); got != want[1] {
			t.Errorf("IsTranscriptDocTitle(%q) = %v, want %v", title, got, want[1])
		}
	}
}

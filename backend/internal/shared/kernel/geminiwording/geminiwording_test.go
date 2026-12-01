// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package geminiwording_test

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/geminiwording"
)

func TestParseNotesReadsTheQuotedTitleInAnyLanguageAndQuoteStyle(t *testing.T) {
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
		{"German forward", "WG: Notizen: \u201eReview\u201c 03.11.2026", "", false},
		{"label is a forward label", "AW: \u201eReview\u201c 03.11.2026", "", false},
		{"two labels", `Notes: Notes: "Review" Nov 3, 2026`, "", false},
		{"no prefix", `"Review" Nov 3, 2026`, "", false},
		{"no quote", `Review notes`, "", false},
		{"empty title", `Notes: "" Nov 3, 2026`, "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, ok := geminiwording.ParseNotes(test.subject)
			if got.Title != test.want || ok != test.ok {
				t.Errorf("ParseNotes(%q) = %q, %v, want %q, %v", test.subject, got.Title, ok, test.want, test.ok)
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

func TestParseNotesReadsTheDateInEveryFormGoogleWritesIt(t *testing.T) {
	t.Parallel()
	nov12 := time.Date(2026, time.November, 12, 0, 0, 0, 0, time.UTC)
	for subject, want := range map[string]time.Time{
		"Notes: \u201cX\u201d Nov 12, 2026":           nov12,
		"Notes: \u201cX\u201d 12 Nov 2026":            nov12,
		"Notes: \u201cX\u201d November 12, 2026":      nov12,
		"Notizen: \u201eX\u201c 12.11.2026":           nov12,
		"Notizen: \u201eX\u201c 12. Nov. 2026":        nov12,
		"Notizen: \u201eX\u201c 3. M\u00e4rz 2026":    time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC),
		"Notizen: \u201eX\u201c 12. Dez. 2026":        time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		"Ghi ch\u00fa: \u201cX\u201d 12 thg 11, 2026": nov12,
		"Notes: \u201cX\u201d 2026/11/12":             nov12,
		"Notes: \u201cX\u201d 2026-11-12":             nov12,
		"Notes: \u201cX\u201d 11/25/2026":             time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
		"Notes: \u201cX\u201d 25/11/2026":             time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
		"Notes: \u201cX\u201d 11/12/2026":             {},
		"Notes: \u201cX\u201d 11/11/2026":             time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC),
		"Notes: \u201cX\u201d 31.02.2026":             {},
		"Notes: \u201cX\u201d":                        {},
	} {
		got, ok := geminiwording.ParseNotes(subject)
		if !ok || !got.Date.Equal(want) {
			t.Errorf("ParseNotes(%q) date = %v, %v, want %v", subject, got.Date, ok, want)
		}
	}
}

func TestIsForwardedSubjectKnowsTheLabelsOfEveryShippedLanguage(t *testing.T) {
	t.Parallel()
	for subject, want := range map[string]bool{
		"Fwd: Notes":             true,
		"FW: Notes":              true,
		"WG: Notizen":            true,
		"AW: Notizen":            true,
		"TR : Notes":             true,
		"RV: Notas":              true,
		"I: Note":                true,
		"Re: Fwd: Notes":         true,
		"Chuyển tiếp: Ghi chú":   true,
		"Notes: \u201cX\u201d":   false,
		"Notizen: \u201eX\u201c": false,
		"No colon":               false,
	} {
		if got := geminiwording.IsForwardedSubject(subject); got != want {
			t.Errorf("IsForwardedSubject(%q) = %v, want %v", subject, got, want)
		}
	}
}

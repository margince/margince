// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/contactdraft"
	"github.com/margince/margince/backend/internal/compose/draftcore"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestLearnedOpeningNamesOnlyTheAddresseeInTheDraftLanguage(t *testing.T) {
	for _, tt := range []struct {
		body, name string
		lang       textlang.Lang
		want       string
	}{
		{"Guten Tag Herr Dr. Muster,\n\nBitte bestätigen Sie.", "Max Muster", textlang.German, "Guten Tag Herr Dr. Muster,"},
		{"From: sender@example.test\nTo: max@example.test\n\nGuten Tag Herr Mag. Muster,\r\n\r\nBitte bestätigen Sie.", "Max Muster", textlang.German, "Guten Tag Herr Mag. Muster,"},
		{"Hallo Max,\n\nDanke!", "Max Muster", textlang.German, "Hallo Max,"},
		{"Guten Tag Herr Dr. Andere,\n\nBitte bestätigen Sie.", "Max Muster", textlang.German, ""},
		{"Guten Tag Herr Dr. Muster,\n\nBitte bestätigen Sie.", "Max Muster", textlang.English, ""},
		{"Guten Tag Herr Muster und Frau Andere,\n\nHallo.", "Max Muster", textlang.German, ""},
		{"Hallo Max!\n\nDanke.", "Max Muster", textlang.German, ""},
		{"Hallo Max, bitte antworten.", "Max Muster", textlang.German, ""},
	} {
		t.Run(tt.body, func(t *testing.T) {
			if got := learnedOpening(tt.body, tt.name, tt.lang); got != tt.want {
				t.Fatalf("opening = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReplyContextKeepsBoundedDatedTurnsAndTheAnchorSeparate(t *testing.T) {
	turns := make([]draftcore.Turn, contactdraft.DraftInputActivities+2)
	for i := range turns {
		turns[i] = draftcore.Turn{At: time.Date(2026, 9, 1, 9, i, 0, 0, time.UTC), Ours: i%2 == 0, SideKnown: true, Subject: "Pricing", Text: "Discuss scope"}
	}
	thread := replyThread{evidence: turns, anchor: []draftcore.Turn{{Text: "Selected message"}}}
	got, _ := thread.context()
	if strings.Count(got, "Discuss scope") != contactdraft.DraftInputActivities || !strings.Contains(got, "2026-09-01T09:00:00Z | ours") || !strings.Contains(got, "| theirs |") || strings.Contains(got, "Selected message") {
		t.Fatalf("context = %q", got)
	}
}

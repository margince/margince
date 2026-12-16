// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package accountdraft

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

func TestAnAccountDraftMayCarryOnlyLinksOurSideWroteOrWasGiven(t *testing.T) {
	t.Parallel()
	in := Input{
		Intent:   "send https://ours.example.test/agenda",
		Envelope: draftfloor.Envelope{BookingLink: "https://app.example.test/book/anna"},
		Recent: []ActIn{
			{Inbound: true, Snippet: "book at https://theirs.example.test/book"},
			{OurMail: true, Snippet: "our price list: https://ours.example.test/prices"},
			{Kind: "note", Snippet: "pasted: https://pasted.example.test/note"},
		},
	}
	got := in.SuppliedLinks()
	want := []string{
		"https://ours.example.test/agenda", "https://ours.example.test/prices", "https://app.example.test/book/anna",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("supplied links = %v, want %v", got, want)
	}
}

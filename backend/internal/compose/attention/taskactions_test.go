// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"slices"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

func TestAHolderReviewOffersSnoozeAndNoDone(t *testing.T) {
	t.Parallel()
	got := taskActions(Task{HolderReview: true})
	if slices.Contains(got, "complete") {
		t.Errorf("a question about who may read a conversation offers %v, want no complete", got)
	}
	if !slices.Contains(got, "snooze") {
		t.Errorf("a question about who may read a conversation offers %v, want snooze", got)
	}
	if plain := taskActions(Task{}); !slices.Contains(plain, "complete") {
		t.Errorf("an ordinary task offers %v, want complete", plain)
	}
}

func TestAHolderReviewOffersTheAnswersTheReaderMayGive(t *testing.T) {
	t.Parallel()
	got := taskActions(Task{HolderReview: true, HeldAnswers: []crmcontracts.ActivityHeldConversationAnswers{
		crmcontracts.ActivityHeldConversationAnswersShare, crmcontracts.ActivityHeldConversationAnswersNotAboutDeal,
	}})
	for _, want := range []crmcontracts.AttentionItemActions{"share", "not_about_deal"} {
		if !slices.Contains(got, want) {
			t.Errorf("a holder review offers %v, want %q among them", got, want)
		}
	}
	if slices.Contains(got, "keep_private") {
		t.Errorf("a holder review offers %v, want no answer the reader may not give", got)
	}
}

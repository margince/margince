// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
)

func TestMeetingNotesAskAboutTheMeetingAndNotTheService(t *testing.T) {
	ordinary := ownerEvidence(activities.MailEvidence{Subject: "Notes", Authored: "We agreed on the price.", BodyState: "complete", Delivery: activities.MailDelivery{Direction: "inbound"}})
	notes := ordinary
	notes.Local.Flags = maileval.Signals{"meetingNotes": true}
	ask := func(x ownerInput) decision.Question {
		t.Helper()
		q, _, err := x.questions(t.Context(), maileval.DecisionStage, maileval.DecisionStage)
		if err != nil {
			t.Fatal(err)
		}
		return q.Questions[ownerWorkLabel]
	}
	if got, plain := ask(notes), ask(ordinary); got.Instructions == plain.Instructions || !strings.Contains(got.Instructions, "original language") {
		t.Errorf("work question for notes: %q", got.Instructions)
	}
	review, err := ownerReview(t.Context(), notes, maileval.ReviewStage)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.System, "assign nothing to the owner") {
		t.Error("the review can read a suggested step as the reader's task")
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactbrief

import (
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const (
	noteID     = "66666666-6666-4666-8666-666666666666"
	priorityOf = "Go-live before the fourth quarter."
	objection  = "One listed sub-processor blocks legal sign-off."
)

// otherContactID is a contact other than the page's.
const otherContactID = "77777777-7777-4777-8777-777777777777"

// noteInput holds a priority and an objection read from one conversation,
// written by the contact statedByID names.
func noteInput(statedBy, statedByID string) Input {
	in := inputFixture()
	in.Claims = []ClaimIn{
		{Kind: "priority", Body: priorityOf, Status: "open", SourceID: noteID, StatedBy: statedBy, StatedByID: statedByID},
		{Kind: "objection", Body: objection, Status: "open", SourceID: noteID, StatedBy: statedBy, StatedByID: statedByID},
	}
	return in
}

// caresSentence is the floor sentence that cites the claims' conversation.
func caresSentence(t *testing.T, in Input, lang textlang.Lang) string {
	t.Helper()
	for _, sentence := range Deterministic(briefContactID, in, string(lang)) {
		for _, cited := range sentence.Evidence {
			if cited.EntityID == noteID {
				return sentence.Text
			}
		}
	}
	t.Fatalf("the %s floor has no sentence citing the claims' conversation", lang)
	return ""
}

// A claim no contact wrote is not the contact's words, and the record does not
// say who wrote it. The floor says the record notes it, in every shipped
// language, and names no colleague.
func TestTheFloorCreditsANoteWithNoContactAuthorToTheRecord(t *testing.T) {
	t.Parallel()
	in := noteInput("", "")
	for _, lang := range textlang.Shipped {
		got := caresSentence(t, in, lang)
		want := fmt.Sprintf(floor.CaresPriorityNoted.In(lang), in.Name, priorityOf) + " " +
			fmt.Sprintf(floor.CaresObjectionNoted.In(lang), in.Name, objection)
		if got != want {
			t.Errorf("%s: a note with no contact author reads\n got: %s\nwant: %s", lang, got, want)
		}
		colleague := map[textlang.Lang]string{textlang.English: "colleague", textlang.German: "teammitglied", textlang.Vietnamese: "đồng nghiệp"}[lang]
		if strings.Contains(strings.ToLower(got), colleague) {
			t.Errorf("%s: the note names a colleague as its author, which the record does not say: %s", lang, got)
		}
	}
}

// A claim this contact wrote is told as theirs.
func TestTheFloorTellsTheContactsOwnClaimAsTheirs(t *testing.T) {
	t.Parallel()
	in := noteInput("Anna Weber", briefContactID)
	for _, lang := range textlang.Shipped {
		got := caresSentence(t, in, lang)
		want := fmt.Sprintf(floor.CaresPriority.In(lang), in.Name, priorityOf) + " " +
			fmt.Sprintf(floor.CaresObjection.In(lang), in.Name, objection)
		if got != want {
			t.Errorf("%s: the contact's own claim reads\n got: %s\nwant: %s", lang, got, want)
		}
	}
}

// A claim another contact wrote is still about this contact. The floor names
// this contact as the one it is about and the writer only as who reported it.
// A writer who shares this contact's name is still another contact.
func TestTheFloorNamesAnotherWriterOnlyAsWhoReportedTheClaim(t *testing.T) {
	t.Parallel()
	for _, writer := range []string{"Jens Berger", "Anna Weber"} {
		in := noteInput(writer, otherContactID)
		for _, lang := range textlang.Shipped {
			got := caresSentence(t, in, lang)
			want := fmt.Sprintf(floor.CaresPriorityReported.In(lang), writer, in.Name, priorityOf) + " " +
				fmt.Sprintf(floor.CaresObjectionReported.In(lang), writer, in.Name, objection)
			if got != want {
				t.Errorf("%s: a report by another %s reads\n got: %s\nwant: %s", lang, writer, got, want)
			}
		}
	}
}

// The model sees who wrote each claim, and is told what a claim without a
// writer is.
func TestThePromptCarriesWhoWroteEachClaim(t *testing.T) {
	t.Parallel()
	for _, statedBy := range []string{"", "Jens Berger"} {
		wantField := statedBy != ""
		writerID := ""
		if wantField {
			writerID = otherContactID
		}
		req := BriefRequest(noteInput(statedBy, writerID), string(textlang.English))
		if !strings.Contains(req.System, ClaimSpeakerRule) {
			t.Fatal("the contact brief prompt does not carry the claim speaker rule")
		}
		payload := req.Messages[0].Content
		if strings.Contains(payload, `"stated_by"`) != wantField || strings.Contains(payload, `"stated_by_id"`) != wantField {
			t.Errorf("stated_by %q: the payload carries stated_by and its id = %v, want %v",
				statedBy, !wantField, wantField)
		}
	}
}

// A claim another contact wrote is credited to that writer as a report, never
// to this contact as their own words.
func TestTheSpeakerRuleKeepsAReportOutOfThisContactsMouth(t *testing.T) {
	t.Parallel()
	if !strings.Contains(ClaimSpeakerRule, "never that this contact said, promised or objected to it") {
		t.Error("the claim speaker rule lets a report by another contact read as this contact's words")
	}
}

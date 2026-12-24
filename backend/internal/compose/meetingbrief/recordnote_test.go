// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
)

// noteID is the conversation the claims under test were read from, so a line
// built on one of them is the line that cites it.
const noteID = "0198f000-0000-7000-8000-000000000009"

const statusDone = string(contactsapi.ConversationClaimStatusDone)

// notedByTheRecord reports a line that says the record holds the claim.
func notedByTheRecord(language, line string) bool {
	return strings.Contains(strings.ToLower(line), map[string]string{"en": "the record", "de": "unterlagen", "vi": "hồ sơ"}[language])
}

// namesAColleague reports a line that credits a colleague of the reader.
func namesAColleague(language, line string) bool {
	return strings.Contains(strings.ToLower(line), map[string]string{"en": "colleague", "de": "teammitglied", "vi": "đồng nghiệp"}[language])
}

// voicedClaims are the claims whose lines say what the contact said, asked,
// promised or objected to. A promise of ours and a decision name the contact
// as the other party, not as a speaker, so they are not here.
func voicedClaims() []ClaimIn {
	shapes := []struct{ kind, status string }{
		{kindObjection, statusOpen},
		{kindObjection, statusDone},
		{kindDecisionProcess, statusOpen},
		{kindSuccessCriterion, statusOpen},
		{kindPriority, statusOpen},
		{kindCommitmentTheirs, statusOpen},
		{kindCommitmentTheirs, statusDone},
		{kindOpenQuestion, statusOpen},
	}
	out := make([]ClaimIn, 0, len(shapes))
	for _, shape := range shapes {
		out = append(out, ClaimIn{
			ContactName: "Ana Roth", Kind: shape.kind, Status: shape.status, Body: "the cure period",
			SourceID: noteID, OccurredAt: new(instantOn(7)),
		})
	}
	return out
}

// claimLines collects the lines the brief and the plan write on one claim, read
// as the lines that cite its conversation. The brief runs twice, because a claim the
// what-changed section takes is not read again by the goal or the talking
// points.
func claimLines(claim ClaimIn, language string) []string {
	in := fullInput()
	in.Language = language
	in.Commitments = []ClaimIn{claim}
	var lines []string
	cites := func(evidence []Evidence, texts ...string) {
		if slices.ContainsFunc(evidence, func(one Evidence) bool { return one.EntityID == noteID }) {
			lines = append(lines, texts...)
		}
	}
	for _, spoke := range []*Occurred{nil, new(instantOn(5))} {
		in.LastSpokeAt = spoke
		for _, section := range Deterministic(in) {
			for _, sentence := range section.Sentences {
				cites(sentence.Evidence, sentence.Text)
			}
		}
	}
	plan := DeterministicPlanFor(in)
	if plan.Objective != nil {
		cites(plan.Objective.Sentence.Evidence, plan.Objective.Sentence.Text)
	}
	if risk := plan.TopRisk; risk != nil {
		cites(risk.Text.Evidence, risk.Text.Text, risk.Response.Say, risk.Response.Avoid)
	}
	for _, ask := range plan.LikelyAsks {
		cites(ask.Basis.Evidence, ask.Question, ask.Basis.Text)
	}
	for _, question := range plan.Questions {
		cites(question.Evidence, question.Ask, question.Why)
	}
	return lines
}

// A claim with no known buyer-side author may come from a colleague, a sending
// system or nobody on record. Every line on it that names the contact says the
// record notes it. No line names a colleague as its author or quotes it back
// as the contact's words. The objective may still name the contact as the one
// to ask, which credits them with nothing.
func TestANoteWithNoBuyerAuthorNeverCreditsTheContactWithItsWords(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		said := briefCopyFor(language)
		theirWords := []string{
			fmt.Sprintf(said.Say(questionWords.Changed), "the cure period"),
			fmt.Sprintf(said.Say(questionWords.Objection), "the cure period"),
			fmt.Sprintf(said.Say(objectiveWords.Acknowledge), "the cure period"),
			said.Say(objectiveWords.AvoidArgument),
		}
		toAsk := []string{
			fmt.Sprintf(said.Say(objectiveWords.Answer), "Ana Roth", "the cure period"),
			fmt.Sprintf(said.Say(objectiveWords.Priority), "Ana Roth", "the cure period"),
		}
		for _, claim := range voicedClaims() {
			lines := claimLines(claim, language)
			if len(lines) == 0 {
				t.Fatalf("%s %s/%s: no line cites the claim, so this test reads nothing", language, claim.Kind, claim.Status)
			}
			for _, line := range lines {
				noted := notedByTheRecord(language, line)
				if strings.Contains(line, "Ana Roth") && !noted && !slices.Contains(toAsk, line) {
					t.Errorf("%s %s/%s credits the contact with the record's note: %q", language, claim.Kind, claim.Status, line)
				}
				if namesAColleague(language, line) {
					t.Errorf("%s %s/%s names a colleague as the note's author, which the record does not say: %q",
						language, claim.Kind, claim.Status, line)
				}
				if slices.Contains(theirWords, line) {
					t.Errorf("%s %s/%s quotes the record's note as their words: %q", language, claim.Kind, claim.Status, line)
				}
			}
		}
	}
}

// A claim a buyer-side contact wrote names that writer as its speaker, even
// when the claim was filed for someone else in the room. A promise is the
// exception: TestAReportedPromiseNamesTheContactWhoOwesIt.
func TestABuyersOwnClaimNamesTheContactWhoWroteIt(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		said := briefCopyFor(language)
		for _, claim := range voicedClaims() {
			if claim.Kind == kindCommitmentTheirs {
				continue
			}
			claim.StatedBy = "Bea Writer"
			toAsk := []string{
				fmt.Sprintf(said.Say(objectiveWords.Answer), "Ana Roth", claim.Body),
				fmt.Sprintf(said.Say(objectiveWords.Priority), "Ana Roth", claim.Body),
			}
			named := false
			for _, line := range claimLines(claim, language) {
				if notedByTheRecord(language, line) {
					t.Errorf("%s %s/%s calls the buyer's own words the record's note: %q", language, claim.Kind, claim.Status, line)
				}
				if strings.Contains(line, "Ana Roth") && !slices.Contains(toAsk, line) {
					t.Errorf("%s %s/%s credits the contact it was filed for, not its writer: %q", language, claim.Kind, claim.Status, line)
				}
				named = named || strings.Contains(line, "Bea Writer")
			}
			if !named {
				t.Errorf("%s %s/%s names nobody as its writer", language, claim.Kind, claim.Status)
			}
		}
	}
}

// A buyer who writes that someone else in the room promised something reports
// that contact's promise. Every line names the contact who owes it, in the
// buyer's own voice, and never names its writer as the one who owes it.
func TestAReportedPromiseNamesTheContactWhoOwesIt(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		for _, status := range []string{statusOpen, statusDone} {
			claim := ClaimIn{
				ContactName: "Ana Roth", Kind: kindCommitmentTheirs, Status: status, Body: "the cure period",
				SourceID: noteID, OccurredAt: new(instantOn(7)), StatedBy: "Bea Writer",
			}
			lines := claimLines(claim, language)
			if !slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(line, "Ana Roth") }) {
				t.Errorf("%s %s: no line names the contact who owes the promise: %q", language, status, lines)
			}
			for _, line := range lines {
				if strings.Contains(line, "Bea Writer") {
					t.Errorf("%s %s names the writer as the one who owes the promise: %q", language, status, line)
				}
				if notedByTheRecord(language, line) {
					t.Errorf("%s %s calls a buyer's report the record's note: %q", language, status, line)
				}
			}
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// What they are likely to ask, and what to ask them.
//
// THE RULE THAT MATTERS HERE. A question must name something only this account
// would produce — a contact, a promise, a subject somebody actually wrote. A
// question that would read identically on any other prospect is not a prepared
// question, it is a questionnaire, and printing five of them is how a
// preparation surface teaches a rep it has nothing to say. So a template that
// cannot be filled with a real fact is not emitted at all: fewer, specific
// questions beat five generic ones, and an empty list is honest.

import (
	"fmt"
	"strings"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
)

// questionCap is what a rep can hold walking into the room.
const questionCap = 3

// askCap bounds the hypotheses about what THEY will ask.
const askCap = 5

func hasClaimKind(in Input, kind string) bool {
	for _, claim := range in.Commitments {
		if claim.Kind == kind {
			return true
		}
	}
	return false
}

// likelyAsksFor is what THEY are likely to put to US.
//
// Every one is grounded in something they actually said: an open question they
// asked, a promise we made them. A hypothesis with no record behind it is a
// guess, and a guess printed beside cited facts borrows their credibility.
func likelyAsksFor(in Input, ranked *rankedClaims) []Ask {
	said := in.words()
	var out []Ask
	for _, claim := range ranked.all(openOfKind(kindOpenQuestion, kindCommitmentOurs, kindObjection)) {
		if len(out) == askCap {
			break
		}
		question, prepare := said.askLines(claim)
		if question == "" {
			continue
		}
		out = append(out, Ask{
			Question: question,
			Basis: Sentence{
				Text:     said.askBasis(claim),
				Nature:   natureAssessment,
				Evidence: []Evidence{{EntityType: citeActivity, EntityID: claim.SourceID}},
			},
			Relevance: activitiesapi.MeetingPlanTierMeetingPlanTierHigh,
			Prepare:   prepare,
		})
	}
	return out
}

func (said briefCopy) askLines(claim ClaimIn) (string, string) {
	switch claim.Kind {
	case kindOpenQuestion:
		return fmt.Sprintf("%q", claim.Body),
			said.Say(questionWords.Answer)
	case kindCommitmentOurs:
		// The body is a whole sentence, so it is quoted without its own full
		// stop rather than spliced into ours.
		return fmt.Sprintf(said.Say(questionWords.Progress), strings.TrimRight(claim.Body, ". ")),
			said.Say(questionWords.Prepare)
	case kindObjection:
		phrase, _ := said.voice(claim, questionWords.Objection, questionWords.ObjectionNoted)
		return fmt.Sprintf(phrase, claim.Body), said.Say(questionWords.Evidence)
	default:
		return "", ""
	}
}

func (said briefCopy) askBasis(claim ClaimIn) string {
	if claim.Kind == kindCommitmentOurs {
		return fmt.Sprintf(said.Say(questionWords.PromiseOpen), said.whom(claim))
	}
	phrase, who := said.voice(claim, questionWords.RaisedOpen, questionWords.RaisedOpenNoted)
	return fmt.Sprintf(phrase, who)
}

// questionsFor is what to ask THEM.
//
// The buyer's request first, then their claims, then what the record does not
// hold. Only a request scopesRequest admits is pressed into scoped work.
func questionsFor(in Input, intent *Intent, typ MeetingType, ranked *rankedClaims) []Question {
	said := in.words()
	var out []Question
	if !scopesRequest(intent, typ) {
		intent = nil // the request is not scoped here, so its claim is asked as well
	}
	if intent != nil {
		out = said.intentQuestions(intent)
	}
	for _, claim := range ranked.all(func(claim ClaimIn) bool {
		return ofKind(kindPriority, kindSuccessCriterion)(claim) || openOfKind(kindOpenQuestion)(claim)
	}) {
		if len(out) == questionCap {
			return out
		}
		if restatesIntent(intent, claim) {
			continue
		}
		ask, _ := said.voice(claim, questionWords.Changed, questionWords.ChangedNoted)
		why, who := said.voice(claim, questionWords.Named, questionWords.NamedNoted)
		out = append(out, Question{
			Ask:       fmt.Sprintf(ask, claim.Body),
			Why:       fmt.Sprintf(why, who),
			ListenFor: said.Say(questionWords.ListenPriority),
			Evidence:  []Evidence{{EntityType: citeActivity, EntityID: claim.SourceID}},
		})
	}
	for _, gap := range gapQuestions(in, typ) {
		if len(out) == questionCap {
			return out
		}
		out = append(out, gap)
	}
	return out
}

// gapQuestions ask about what the record does not hold: why they booked, who
// decides, and in a meeting about terms, what work is funded. Each names this
// account, or it is not asked.
func gapQuestions(in Input, typ MeetingType) []Question {
	said := in.words()
	anchor := accountAnchor(in)
	if anchor == "" {
		return nil
	}
	cite := []Evidence{{EntityType: citeActivity, EntityID: in.ActivityID}}
	var out []Question
	if typ.Value == activitiesapi.MeetingPlanTypeValueMeetingPlanTypeUnknown {
		out = append(out, Question{
			Ask: said.Say(questionWords.Intent), Why: fmt.Sprintf(said.Say(questionWords.WhyIntent), anchor),
			ListenFor: said.Say(questionWords.ListenProblem), Evidence: cite, asksIntent: true,
		})
	}
	if !hasClaimKind(in, kindDecisionProcess) {
		out = append(out, Question{
			Ask: said.Say(questionWords.Approvers), Why: fmt.Sprintf(said.Say(questionWords.WhyDecision), anchor),
			ListenFor: said.Say(questionWords.ListenRoles), Evidence: cite,
		})
	}
	if in.Deal == nil && commercialRoom(typ) {
		out = append(out, Question{
			Ask: said.Say(questionWords.Funding), Why: fmt.Sprintf(said.Say(questionWords.WhyDeal), anchor),
			ListenFor: said.Say(questionWords.ListenContact), Evidence: cite,
		})
	}
	return out
}

// accountAnchor is the one thing this plan can name that no other account
// would produce: the company, or failing that the lead attendee.
func accountAnchor(in Input) string {
	if in.Company != "" {
		return in.Company
	}
	if lead, ok := in.lead(); ok {
		return lead.FullName
	}
	return ""
}

func commercialRoom(typ MeetingType) bool {
	return typ.Value == activitiesapi.MeetingPlanTypeValueMeetingPlanTypeCommercial ||
		typ.Value == activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDecision
}

// intentQuestions turn the buyer's request into the two things a first call
// must settle: what the first piece of work is, and who owns it.
func (said briefCopy) intentQuestions(intent *Intent) []Question {
	who := said.asker(intent)
	cite := intent.Sentence.Evidence
	whyFirst := fmt.Sprintf(said.Say(intentWords.WhyFirst), who)
	if intent.Author == "" {
		// Only the fallback is ours to capitalise; a name keeps the case it was typed in.
		whyFirst = upperFirst(whyFirst)
	}
	return []Question{
		{
			Ask: said.Say(intentWords.AskFirst), Why: whyFirst,
			ListenFor: said.Say(intentWords.ListenFirst), Evidence: cite,
		},
		{
			Ask: said.Say(intentWords.AskOwner), Why: fmt.Sprintf(said.Say(intentWords.WhyOwner), who),
			ListenFor: said.Say(intentWords.ListenOwner), Evidence: cite,
		},
	}
}

// restatesIntent reports a claim the intent was read from, which the intent
// questions already ask about. For an intent read from a claim, another
// priority from the same message is not.
func restatesIntent(intent *Intent, claim ClaimIn) bool {
	return intent != nil && ofKind(kindPriority, kindSuccessCriterion)(claim) &&
		claim.SourceID == intent.Sentence.Evidence[0].EntityID &&
		(intent.claimBody == "" || intent.claimBody == claim.Body)
}

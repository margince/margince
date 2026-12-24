// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The three things at the top of a plan: what to earn, how to open, and the one
// thing that can change the conversation.
//
// Each is keyed on the meeting's kind, because the same account facts imply
// different moves in different rooms. The open promise that makes a commercial
// meeting's objective "close this out" makes a relationship coffee's objective
// "do not spend the hour on it".

import (
	"fmt"
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
)

func (said briefCopy) caveatFor(typ MeetingType) string {
	switch typ.Value {
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeRelationship:
		return said.Say(objectiveWords.CaveatRelationship)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeFirstDiscovery, activitiesapi.MeetingPlanTypeValueMeetingPlanTypeFollowupDiscovery:
		return said.Say(objectiveWords.CaveatDiscovery)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeCommercial, activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDecision:
		return said.Say(objectiveWords.CaveatCommercial)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDelivery, activitiesapi.MeetingPlanTypeValueMeetingPlanTypeRenewalRisk:
		return said.Say(objectiveWords.CaveatDelivery)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDemo:
		return said.Say(objectiveWords.CaveatDemo)
	default:
		return said.Say(objectiveWords.CaveatUnknown)
	}
}

// objectiveFor is the outcome to earn. It reads the goal section's sharpest
// open claim from the same ranked set, so the two aim at one thing. Else the
// buyer's request leads (scopesRequest). Else the meeting's kind decides,
// cited to the meeting itself.
func objectiveFor(in Input, typ MeetingType, intent *Intent, ranked *rankedClaims) *Objective {
	caveat := in.words().caveatFor(typ)
	if ask, ok := ranked.take(openOfKind(kindCommitmentOurs, kindOpenQuestion, kindDecision)); ok {
		return &Objective{
			Sentence: Sentence{
				Text:     in.words().objectiveLine(ask, typ, in.Now),
				Nature:   natureRecommendation,
				Evidence: []Evidence{{EntityType: citeActivity, EntityID: ask.SourceID}},
			},
			Caveat: caveat,
		}
	}
	if scopesRequest(intent, typ) {
		return &Objective{
			Sentence: Sentence{
				Text:     fmt.Sprintf(in.words().Say(intentWords.Objective), in.words().asker(intent)),
				Nature:   natureRecommendation,
				Evidence: intent.Sentence.Evidence,
			},
			Caveat: caveat,
		}
	}
	text := objectiveByType(typ, in)
	if text == "" {
		return nil
	}
	return &Objective{
		Sentence: Sentence{
			Text:     text,
			Nature:   natureRecommendation,
			Evidence: []Evidence{{EntityType: citeActivity, EntityID: in.ActivityID}},
		},
		Caveat: caveat,
	}
}

// objectiveLine turns the sharpest claim into an outcome, softened where the
// room is not the place to press it.
func (said briefCopy) objectiveLine(ask ClaimIn, typ MeetingType, now time.Time) string {
	if relationshipRoom(typ) {
		return fmt.Sprintf(
			said.Say(objectiveWords.Priority),
			said.whom(ask), ask.Body)
	}
	if deadline.Passed(ask.DueAt, now) {
		return fmt.Sprintf(
			said.Say(objectiveWords.Overdue),
			said.whom(ask), said.dates.Day(*ask.DueAt), ask.Body)
	}
	return fmt.Sprintf(said.Say(objectiveWords.Answer), said.whom(ask), ask.Body)
}

func objectiveByType(typ MeetingType, in Input) string {
	said := in.words()
	switch typ.Value {
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeUnknown:
		return said.Say(objectiveWords.Unknown)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeFirstDiscovery:
		return said.Say(objectiveWords.Discovery)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeRelationship:
		return said.Say(objectiveWords.Relationship)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDelivery:
		if in.Project != nil {
			return said.projectGoalLine(*in.Project)
		}
		return said.Say(objectiveWords.Delivery)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeCommercial:
		return said.Say(objectiveWords.Commercial)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDecision:
		return said.Say(objectiveWords.Decision)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeRenewalRisk:
		return said.Say(objectiveWords.Renewal)
	case activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDemo:
		return said.Say(objectiveWords.Demo)
	default:
		return said.Say(objectiveWords.Next)
	}
}

// openingFor is the first thing to say. A buyer request leads over a prior
// meeting, because it is why the meeting was booked (scopesRequest). An opener
// names something real, such as the last meeting. With nothing real to name, it
// opens by asking.
func openingFor(in Input, typ MeetingType, intent *Intent) *Sentence {
	said := in.words()
	if scopesRequest(intent, typ) {
		return &Sentence{
			Text:     fmt.Sprintf(said.Say(intentWords.Opening), said.asker(intent)),
			Nature:   natureRecommendation,
			Evidence: intent.Sentence.Evidence,
		}
	}
	if len(in.PriorMeetings) > 0 {
		prior := in.PriorMeetings[0]
		return &Sentence{
			Text: fmt.Sprintf(
				said.Say(objectiveWords.Prior),
				prior.Subject, said.dates.CalendarDay(prior.StartsAt.date(in.Zone))),
			Nature:   natureRecommendation,
			Evidence: []Evidence{{EntityType: citeActivity, EntityID: prior.ID}},
		}
	}
	text := said.Say(objectiveWords.Opening)
	if typ.Value != activitiesapi.MeetingPlanTypeValueMeetingPlanTypeUnknown && in.LastTouchAt != nil {
		text = said.Say(objectiveWords.Changed)
	}
	return &Sentence{
		Text:     text,
		Nature:   natureRecommendation,
		Evidence: []Evidence{{EntityType: citeActivity, EntityID: in.ActivityID}},
	}
}

// topRiskFor is the one watch-out worth rehearsing, with what to do about it.
//
// One, not a list: a rep walking into a room can hold one thing they must not
// get wrong. The response is keyed on what KIND of risk it is, because an
// unanswered objection and a promise we broke need opposite openings — one
// needs answering, the other needs owning.
func topRiskFor(in Input, ranked *rankedClaims) *Risk {
	said := in.words()
	claim, ok := ranked.take(func(candidate ClaimIn) bool {
		_, isRisk := said.riskLine(candidate, in.Now)
		return isRisk
	})
	if !ok {
		return nil
	}
	text, _ := said.riskLine(claim, in.Now)
	return &Risk{
		Text: Sentence{
			Text:     text,
			Nature:   natureAssessment,
			Evidence: []Evidence{{EntityType: citeActivity, EntityID: claim.SourceID}},
		},
		Response: responseFor(claim, in),
	}
}

func responseFor(claim ClaimIn, in Input) Response {
	said := in.words()
	if claim.Kind == kindObjection {
		acknowledge, _ := said.voice(claim, objectiveWords.Acknowledge, objectiveWords.AcknowledgeNoted)
		avoid, _ := said.voice(claim, objectiveWords.AvoidArgument, objectiveWords.AvoidArgumentNoted)
		return Response{
			Say:   fmt.Sprintf(acknowledge, claim.Body),
			Show:  said.Say(objectiveWords.ShowAnswer),
			Avoid: avoid,
		}
	}
	return Response{
		Say: fmt.Sprintf(
			said.Say(objectiveWords.OwnDelay),
			said.whom(claim), claim.Body),
		Show:  said.Say(objectiveWords.ShowReady),
		Avoid: said.Say(objectiveWords.AvoidDate),
	}
}

// scopesRequest reports whether the plan turns the request into work: only the
// buyer's own words, and never in a relationship meeting. A note with no
// buyer-side author is shown, and the lines built on a request would credit
// the buyer with it.
func scopesRequest(intent *Intent, typ MeetingType) bool {
	return intent != nil && !intent.recordNoted && !relationshipRoom(typ)
}

// relationshipRoom is a meeting that keeps a relationship warm, where turning
// a request into scoped work is the wrong move to press.
func relationshipRoom(typ MeetingType) bool {
	return typ.Value == activitiesapi.MeetingPlanTypeValueMeetingPlanTypeRelationship
}

// asker names who made the request, or "the buyer" when the sender matched
// nobody. The fallback reads in every slot the request lines put it.
func (said briefCopy) asker(intent *Intent) string {
	if intent.Author == "" {
		return said.Say(moveWords.Buyer)
	}
	return intent.Author
}

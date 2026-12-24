// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The plan, rendered onto the wire and grounded on the way.
//
// Every sentence goes through the same filter the sections use: a claim citing
// a record this caller cannot open, or citing nothing, is dropped whole. A
// likely ask that fails vanishes from its list; an objective that fails leaves
// the plan without one.

import (
	"github.com/margince/margince/backend/internal/compose/claims"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// wirePlan renders the plan, dropping what is not grounded.
//
// `known` is the same allowlist the sections are filtered against: the records
// this input actually carried. Parsing a citation as a UUID is not grounding —
// it proves the string is an id, not that it names a record this caller can
// open — and every field below is checked against the set rather than against
// the syntax.
func wirePlan(plan Plan, in Input) activitiesapi.MeetingPlan {
	known := knownRecords(in)
	out := activitiesapi.MeetingPlan{
		// Overwritten by the caller with what actually wrote this plan. The
		// floor is the honest default: a plan nobody told us about is one the
		// deterministic builders produced.
		GeneratedBy: commonapi.WrittenByDeterministic,
		MeetingType: activitiesapi.MeetingPlanType{
			Value:      plan.Type.Value,
			Confidence: plan.Type.Confidence,
		},
		LikelyAsks: wireAsks(plan.LikelyAsks, known),
		Questions:  wireQuestions(plan.Questions, known),
		CompanyArc: wireArc(plan.Arc, known),
	}
	if plan.Intent != nil {
		if sentence, ok := groundedSentence(plan.Intent.Sentence, known); ok {
			out.Intent = &activitiesapi.MeetingPlanIntent{Sentence: sentence}
		}
	}
	if plan.Objective != nil {
		if sentence, ok := groundedSentence(plan.Objective.Sentence, known); ok {
			out.Objective = &activitiesapi.MeetingPlanObjective{
				Sentence: sentence,
				Caveat:   plan.Objective.Caveat,
			}
		}
	}
	if plan.Opening != nil {
		if sentence, ok := groundedSentence(*plan.Opening, known); ok {
			out.Opening = &sentence
		}
	}
	if plan.TopRisk != nil {
		if sentence, ok := groundedSentence(plan.TopRisk.Text, known); ok {
			out.TopRisk = &activitiesapi.MeetingPlanRisk{
				Text: sentence,
				ResponsePlan: activitiesapi.MeetingPlanResponse{
					Say:   plan.TopRisk.Response.Say,
					Show:  plan.TopRisk.Response.Show,
					Avoid: plan.TopRisk.Response.Avoid,
				},
			}
		}
	}
	// Readiness is decided on what survived grounding, not on what was built.
	out.Readiness = wireReadiness(out)
	return out
}

func wireReadiness(out activitiesapi.MeetingPlan) activitiesapi.MeetingPlanReadiness {
	aimed := out.Intent != nil || out.Objective != nil
	if aimed && (len(out.Questions) > 0 || len(out.LikelyAsks) > 0) {
		return activitiesapi.MeetingPlanReadinessMeetingPlanReadinessPrepared
	}
	return activitiesapi.MeetingPlanReadinessMeetingPlanReadinessOutline
}

// groundedSentence renders one sentence, refusing it unless every record it
// cites is one this input carried.
//
// Two checks, and both are load-bearing. claims.Grounded asks whether the
// citation names a record the reader can open; wireSentences asks whether the
// id parses at all. Either alone admits something: a syntactically valid UUID
// for a record in another workspace passes the second, and the first cannot run
// on a string the wire layer will later reject.
func groundedSentence(
	sentence Sentence, known map[Evidence]string,
) (commonapi.CompanyBriefSentence, bool) {
	if !claims.Grounded(sentence, known) {
		return commonapi.CompanyBriefSentence{}, false
	}
	wired := wireSentences([]Sentence{sentence})
	if len(wired) == 0 {
		return commonapi.CompanyBriefSentence{}, false
	}
	return wired[0], true
}

// groundedEvidence is the same rule for a field that carries citations without
// prose of its own.
func groundedEvidence(
	cited []Evidence, known map[Evidence]string,
) ([]commonapi.CompanyBriefEvidence, bool) {
	for _, one := range cited {
		if _, ok := known[Evidence{EntityType: one.EntityType, EntityID: one.EntityID}]; !ok {
			return nil, false
		}
	}
	return wireEvidence(cited)
}

func wireAsks(asks []Ask, known map[Evidence]string) []activitiesapi.MeetingPlanAsk {
	out := make([]activitiesapi.MeetingPlanAsk, 0, len(asks))
	for _, ask := range asks {
		basis, ok := groundedSentence(ask.Basis, known)
		if !ok {
			continue
		}
		out = append(out, activitiesapi.MeetingPlanAsk{
			Question:  ask.Question,
			Basis:     basis,
			Relevance: ask.Relevance,
			Prepare:   ask.Prepare,
		})
	}
	return out
}

func wireQuestions(questions []Question, known map[Evidence]string) []activitiesapi.MeetingPlanQuestion {
	out := make([]activitiesapi.MeetingPlanQuestion, 0, len(questions))
	for _, question := range questions {
		evidence, ok := groundedEvidence(question.Evidence, known)
		if !ok {
			continue
		}
		out = append(out, activitiesapi.MeetingPlanQuestion{
			Ask:       question.Ask,
			Why:       question.Why,
			ListenFor: question.ListenFor,
			Evidence:  evidence,
		})
	}
	return out
}

func wireArc(arc []ArcSentence, known map[Evidence]string) []activitiesapi.MeetingPlanArcMoment {
	out := make([]activitiesapi.MeetingPlanArcMoment, 0, len(arc))
	for _, moment := range arc {
		summary, ok := groundedSentence(moment.Summary, known)
		if !ok {
			continue
		}
		out = append(out, activitiesapi.MeetingPlanArcMoment{
			From:    moment.Moment.From.At,
			To:      moment.Moment.To.At,
			Title:   moment.Moment.Title,
			Summary: summary,
		})
	}
	return out
}

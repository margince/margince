// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The plan, rendered onto the wire and grounded on the way.
//
// Every sentence goes through the same filter the sections use: a claim citing
// a record this caller cannot open, or citing nothing, is dropped whole. What
// differs is what a drop MEANS for each field. A likely ask that fails simply
// vanishes from its list. An objective that fails leaves the plan without one,
// which is honest. The advance cannot vanish — the contract requires all three
// legs — so a leg that fails falls back to the meeting-cited floor rather than
// leaving a reader with two ways to close and no third.

import (
	"github.com/margince/margince/backend/internal/compose/claims"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// wirePlan renders the plan, dropping what is not grounded.
//
// `known` is the same allowlist the sections are filtered against: the records
// this input actually carried. Parsing a citation as a UUID is not grounding —
// it proves the string is an id, not that it names a record this caller can
// open — and every field below is checked against the set rather than against
// the syntax.
func wirePlan(plan Plan, in Input) crmcontracts.MeetingPlan {
	known := knownRecords(in)
	out := crmcontracts.MeetingPlan{
		// Overwritten by the caller with what actually wrote this plan. The
		// floor is the honest default: a plan nobody told us about is one the
		// deterministic builders produced.
		GeneratedBy: crmcontracts.WrittenByDeterministic,
		MeetingType: crmcontracts.MeetingPlanType{
			Value:      plan.Type.Value,
			Confidence: plan.Type.Confidence,
		},
		LikelyAsks: wireAsks(plan.LikelyAsks, known),
		Questions:  wireQuestions(plan.Questions, known),
		Scenarios:  wireScenarios(plan.Scenarios, known),
		CompanyArc: wireArc(plan.Arc, known),
		Advance:    wireAdvance(plan.Advance, in, known),
		Unknowns:   wireUnknowns(plan.Unknowns),
	}
	if plan.Intent != nil {
		if sentence, ok := groundedSentence(plan.Intent.Sentence, known); ok {
			out.Intent = &crmcontracts.MeetingPlanIntent{Sentence: sentence, SenderUnmatched: plan.Intent.Unmatched}
		}
	}
	if plan.Objective != nil {
		if sentence, ok := groundedSentence(plan.Objective.Sentence, known); ok {
			out.Objective = &crmcontracts.MeetingPlanObjective{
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
			out.TopRisk = &crmcontracts.MeetingPlanRisk{
				Text: sentence,
				ResponsePlan: crmcontracts.MeetingPlanResponse{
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

func wireReadiness(out crmcontracts.MeetingPlan) crmcontracts.MeetingPlanReadiness {
	aimed := out.Intent != nil || out.Objective != nil
	if aimed && (len(out.Questions) > 0 || len(out.LikelyAsks) > 0) {
		return crmcontracts.MeetingPlanReadinessMeetingPlanReadinessPrepared
	}
	return crmcontracts.MeetingPlanReadinessMeetingPlanReadinessOutline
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
) (crmcontracts.CompanyBriefSentence, bool) {
	if !claims.Grounded(sentence, known) {
		return crmcontracts.CompanyBriefSentence{}, false
	}
	wired := wireSentences([]Sentence{sentence})
	if len(wired) == 0 {
		return crmcontracts.CompanyBriefSentence{}, false
	}
	return wired[0], true
}

// groundedEvidence is the same rule for a field that carries citations without
// prose of its own.
func groundedEvidence(
	cited []Evidence, known map[Evidence]string,
) ([]crmcontracts.CompanyBriefEvidence, bool) {
	for _, one := range cited {
		if _, ok := known[Evidence{EntityType: one.EntityType, EntityID: one.EntityID}]; !ok {
			return nil, false
		}
	}
	return wireEvidence(cited)
}

func wireAsks(asks []Ask, known map[Evidence]string) []crmcontracts.MeetingPlanAsk {
	out := make([]crmcontracts.MeetingPlanAsk, 0, len(asks))
	for _, ask := range asks {
		basis, ok := groundedSentence(ask.Basis, known)
		if !ok {
			continue
		}
		out = append(out, crmcontracts.MeetingPlanAsk{
			Question:  ask.Question,
			Basis:     basis,
			Relevance: ask.Relevance,
			Prepare:   ask.Prepare,
		})
	}
	return out
}

func wireQuestions(questions []Question, known map[Evidence]string) []crmcontracts.MeetingPlanQuestion {
	out := make([]crmcontracts.MeetingPlanQuestion, 0, len(questions))
	for _, question := range questions {
		evidence, ok := groundedEvidence(question.Evidence, known)
		if !ok {
			continue
		}
		out = append(out, crmcontracts.MeetingPlanQuestion{
			Ask:       question.Ask,
			Why:       question.Why,
			ListenFor: question.ListenFor,
			Evidence:  evidence,
		})
	}
	return out
}

func wireScenarios(scenarios []Scenario, known map[Evidence]string) []crmcontracts.MeetingPlanScenario {
	out := make([]crmcontracts.MeetingPlanScenario, 0, len(scenarios))
	for _, scenario := range scenarios {
		evidence, ok := groundedEvidence(scenario.Evidence, known)
		if !ok {
			continue
		}
		out = append(out, crmcontracts.MeetingPlanScenario{
			Label: scenario.Label, Play: scenario.Play, Evidence: evidence,
		})
	}
	return out
}

func wireArc(arc []ArcSentence, known map[Evidence]string) []crmcontracts.MeetingPlanArcMoment {
	out := make([]crmcontracts.MeetingPlanArcMoment, 0, len(arc))
	for _, moment := range arc {
		summary, ok := groundedSentence(moment.Summary, known)
		if !ok {
			continue
		}
		out = append(out, crmcontracts.MeetingPlanArcMoment{
			From:    moment.Moment.From.At,
			To:      moment.Moment.To.At,
			Title:   moment.Moment.Title,
			Summary: summary,
		})
	}
	return out
}

// wireAdvance renders the three legs, replacing any that failed grounding.
//
// The contract requires all three, so a dropped leg cannot simply vanish. The
// replacement cites the meeting — a move whose only support is that this
// meeting is happening, which is true of every advance and is why the floor
// legs cite it in the first place.
func wireAdvance(advance Advance, in Input, known map[Evidence]string) crmcontracts.MeetingPlanAdvance {
	said := in.words()
	return crmcontracts.MeetingPlanAdvance{
		Minimum:  advanceLeg(advance.Minimum, in, known, said.Say(advanceWords.GroundedMinimum)),
		Best:     advanceLeg(advance.Best, in, known, said.Say(advanceWords.GroundedBest)),
		Fallback: advanceLeg(advance.Fallback, in, known, said.Say(advanceWords.GroundedFallback)),
	}
}

func advanceLeg(
	leg Sentence, in Input, known map[Evidence]string, floor string,
) crmcontracts.CompanyBriefSentence {
	if wired, ok := groundedSentence(leg, known); ok {
		return wired
	}
	wired, ok := groundedSentence(Sentence{
		Text:     floor,
		Nature:   natureRecommendation,
		Evidence: []Evidence{{EntityType: citeActivity, EntityID: in.ActivityID}},
	}, known)
	if !ok {
		// The meeting's own id did not ground, which means this brief should
		// not have been assembled at all. An EMPTY leg rather than an uncited
		// one: the contract requires three legs, and "cited or dropped" is the
		// stronger rule of the two — a sentence shown without its receipts is
		// the one thing this surface must never do.
		return crmcontracts.CompanyBriefSentence{}
	}
	return wired
}

func wireUnknowns(unknowns []Unknown) []crmcontracts.MeetingPlanUnknown {
	out := make([]crmcontracts.MeetingPlanUnknown, 0, len(unknowns))
	for _, unknown := range unknowns {
		out = append(out, crmcontracts.MeetingPlanUnknown{
			Kind: unknown.Kind, Question: unknown.Question,
		})
	}
	return out
}

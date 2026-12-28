// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The plan, mapped from the wire into the agent's vocabulary.

import (
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// agentMeetingPlan maps the plan, keeping every citation.
func agentMeetingPlan(plan *activitiesapi.MeetingPlan) *agents.MeetingPlanResult {
	if plan == nil {
		return nil
	}
	out := &agents.MeetingPlanResult{
		Readiness:  string(plan.Readiness),
		Type:       string(plan.MeetingType.Value),
		Confidence: string(plan.MeetingType.Confidence),
	}
	if plan.Intent != nil {
		line := agentBriefLine(plan.Intent.Sentence)
		out.Intent = &line
	}
	if plan.Objective != nil {
		line := agentBriefLine(plan.Objective.Sentence)
		out.Objective = &line
		out.Caveat = plan.Objective.Caveat
	}
	if plan.Opening != nil {
		line := agentBriefLine(*plan.Opening)
		out.Opening = &line
	}
	if plan.TopRisk != nil {
		out.TopRisk = &agents.MeetingPlanRiskPart{
			Text:  agentBriefLine(plan.TopRisk.Text),
			Say:   plan.TopRisk.ResponsePlan.Say,
			Show:  plan.TopRisk.ResponsePlan.Show,
			Avoid: plan.TopRisk.ResponsePlan.Avoid,
		}
	}
	for _, ask := range plan.LikelyAsks {
		out.LikelyAsks = append(out.LikelyAsks, agents.MeetingPlanAskPart{
			Question:  ask.Question,
			Basis:     agentBriefLine(ask.Basis),
			Relevance: string(ask.Relevance),
			Prepare:   ask.Prepare,
		})
	}
	for _, question := range plan.Questions {
		out.Questions = append(out.Questions, agents.MeetingPlanAskLine{
			Ask:       question.Ask,
			Why:       question.Why,
			ListenFor: question.ListenFor,
			Evidence:  agentCites(question.Evidence),
		})
	}
	for _, moment := range plan.CompanyArc {
		out.Arc = append(out.Arc, agents.MeetingPlanMoment{
			From:    moment.From.UTC().Format(time.RFC3339),
			To:      moment.To.UTC().Format(time.RFC3339),
			Title:   moment.Title,
			Summary: agentBriefLine(moment.Summary),
		})
	}
	out.Coaching = agentCoaching(plan.ManagerCoaching)
	return out
}

func agentCites(evidence []commonapi.CompanyBriefEvidence) []agents.MeetingBriefCite {
	out := make([]agents.MeetingBriefCite, 0, len(evidence))
	for _, cited := range evidence {
		out = append(out, agents.MeetingBriefCite{
			RecordType: string(cited.EntityType),
			RecordID:   ids.UUID(cited.EntityId),
		})
	}
	return out
}

// agentCoaching maps the coaching layer. Its own function because it is its own
// concept — a reading of the REP rather than of the account — and because the
// plan mapping beside it is already as long as a reader should have to hold.
func agentCoaching(coaching *activitiesapi.MeetingPlanCoaching) *agents.MeetingPlanCoachingPart {
	if coaching == nil {
		return nil
	}
	part := &agents.MeetingPlanCoachingPart{
		Focus:       coaching.Focus,
		FailureMode: coaching.FailureMode,
		ListenFor:   coaching.ListenFor,
		WatchFor:    coaching.WatchFor,
		InterveneIf: coaching.InterveneIf,
	}
	return part
}

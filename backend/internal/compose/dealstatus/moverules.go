// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
)

type moveRule string

const (
	rulePrepareMeeting  moveRule = "prepare_meeting"
	ruleOpenTask        moveRule = "open_task"
	ruleOpenReview      moveRule = "open_review"
	ruleRequestReminder moveRule = "request_reminder"
	ruleRequestReplied  moveRule = "request_replied"
	ruleAcceptRequest   moveRule = "accept_request"
	ruleFarMeeting      moveRule = "future_meeting"
	ruleFirstOutreach   moveRule = "first_outreach"
	ruleNextStep        moveRule = "next_step"
	ruleMeetingRequest  moveRule = "meeting_request"
	ruleBringInManager  moveRule = "bring_in_manager"
)

type moveRuleDefinition struct {
	action   string
	validate func(dealsapi.DealStatusCardMove, dealsapi.DealStatusCardMove) bool
}

var moveRules = map[moveRule]moveRuleDefinition{
	rulePrepareMeeting:  {ActionOpenMeetingBrief, sameCurrentBasis},
	ruleOpenTask:        {ActionOpenTask, sameCurrentBasis},
	ruleOpenReview:      {ActionOpenTask, sameCurrentBasis},
	ruleRequestReminder: {ActionDraftEmail, sameCurrentBasis},
	ruleRequestReplied:  {ActionOpenTask, sameCurrentBasis},
	ruleAcceptRequest:   {ActionCreateTask, sameCurrentBasis},
	ruleFarMeeting:      {ActionOpenMeetingBrief, sameCurrentBasis},
	ruleFirstOutreach:   {ActionDraftEmail, sameCurrentBasis},
	ruleNextStep:        {ActionCreateTask, sameCurrentBasis},
	ruleMeetingRequest:  {ActionCreateTask, sameCurrentBasis},
	ruleBringInManager:  {ActionBringInManager, sameCurrentBasis},
}

func ruleMove(rule moveRule, reason string, args map[string]any, evidence ...dealsapi.DealNextBestActionEvidence) dealsapi.DealStatusCardMove {
	definition, registered := moveRules[rule]
	if !registered || definition.validate == nil {
		return dealsapi.DealStatusCardMove{Action: ActionNone}
	}
	out := move(definition.action, reason, args, evidence...)
	out.Recommendation = &commonapi.RecommendationReceipt{Rule: string(rule)}
	return out
}

func sameCurrentBasis(stored, current dealsapi.DealStatusCardMove) bool {
	a, b := stored.Recommendation, current.Recommendation
	return a != nil && b != nil && a.Rule == b.Rule && stored.Action == current.Action &&
		a.PolicyVersion == b.PolicyVersion && a.DealId == b.DealId &&
		a.BasisFingerprint == b.BasisFingerprint && a.BasisFingerprint != ""
}

// Receipt metadata cannot change the action a reader chose to set aside.
func semanticArguments(args map[string]any) map[string]any {
	out := make(map[string]any, len(args))
	for key, value := range args {
		if key != "recommendation" {
			out[key] = value
		}
	}
	return out
}

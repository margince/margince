// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

// homeLeadRow is one due lead as the finished row Home draws.
func homeLeadRow(entry homeLeadEntry, rank int, day homeLeadDay) briefapi.HomeLeadRow {
	lead := entry.lead
	summary := leadSummary(entry)
	row := briefapi.HomeLeadRow{
		Id: summary.Id, Version: lead.Version, Name: summary.Name, Company: summary.Company,
		State: entry.state, Rank: rank, Unassigned: lead.OwnerID == nil, Score: summary.Score,
		ScoreHidden: summary.ScoreHidden, ScoreReason: summary.ScoreReason, ScoreOverrideReason: summary.ScoreOverrideReason,
		AssessmentStatus: summary.AssessmentStatus, AssessmentReason: summary.AssessmentReason, LeadIntent: summary.LeadIntent, LeadEngagement: summary.LeadEngagement, SuggestDeal: entry.decision.SuggestDeal,
		ArrivedAt: lead.CreatedAt, LastInboundAt: summary.LastInboundAt, LastInboundPrecision: summary.LastInboundPrecision,
		NewSinceBrief: day.brief != nil && (lead.CreatedAt.After(*day.brief) || entry.fresh != nil && entry.fresh.After(*day.brief)),
		Channels:      briefapi.HomeLeadChannels{Email: lead.HasEmail, Call: lead.HasPhone},
		Action:        briefapi.HomeLeadAction{Kind: homeLeadAction(*lead)},
	}
	if len(lead.InboundIDs) > 0 {
		row.LastInboundId = new(openapi_types.UUID(lead.InboundIDs[0]))
	}
	if outsideSales(summary.LeadIntent) || (entry.decision.Why != "" && lead.NextTaskDueAt == nil) {
		row.Action.Kind = briefapi.HomeLeadActionKindOpenLead
	}
	if lead.Phone != "" {
		row.Channels.Phone = new(lead.Phone)
	}
	row.Source.Channel, row.Source.Origin, row.Source.OriginLabelKey = lead.Source, lead.Origin, lead.OriginLabelKey
	if lead.Deadline != nil && lead.SLAState != nil {
		row.Reply = &briefapi.HomeLeadReply{SlaDeadlineAt: *lead.Deadline, State: briefapi.HomeLeadReplyState(*lead.SLAState)}
	}
	if lead.WroteAgain() {
		row.WroteAgain = new(true)
	}
	var instructions map[string]*string
	if entry.state == briefapi.HomeLeadRowStateAttemptDue {
		// A delivery failure can need attention before the next scheduled task.
		if _, due := taskState(*lead, day); lead.NextTaskDueAt != nil && !due {
			return row
		}
		instructions = day.instructions
	}
	row.NextAttempt = homeLeadAttempt(lead, instructions)
	return row
}

// homeLeadAction is the one main action: write when an address is on file,
// else call, else open the lead.
func homeLeadAction(lead contacts.HomeLead) briefapi.HomeLeadActionKind {
	switch {
	case contacts.LeadNotice(commonapi.LeadAssessmentStatus(lead.AssessmentStatus)):
		return briefapi.HomeLeadActionKindOpenLead
	case lead.HasEmail:
		return briefapi.HomeLeadActionKindEmail
	case lead.HasPhone:
		return briefapi.HomeLeadActionKindCall
	}
	return briefapi.HomeLeadActionKindOpenLead
}

func homeLeadAttempt(lead *contacts.HomeLead, instructions map[string]*string) *briefapi.HomeLeadAttempt {
	if lead.NextTaskDueAt == nil && lead.NextTaskSubject == nil {
		return nil
	}
	attempt := &briefapi.HomeLeadAttempt{At: lead.NextTaskDueAt, HasTime: lead.NextTaskHasTime, Subject: lead.NextTaskSubject}
	if lead.NextTaskSubject != nil {
		attempt.SubjectBySystem = new(lead.NextTaskBySystem)
		if lead.NextTaskID != nil && !lead.NextTaskBySystem {
			attempt.Instructions = instructions[lead.NextTaskID.String()]
		}
	}
	return attempt
}

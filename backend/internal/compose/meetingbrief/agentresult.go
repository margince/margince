// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The brief, mapped from the wire into the agent tool's vocabulary, so the
// contact page and prep_for_meeting read one answer.

import (
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// AgentResult maps the wire brief into the tool surface's own shape. Every
// sentence keeps its citations, so an agent can open the records behind it.
func AgentResult(brief activitiesapi.MeetingBrief) agents.MeetingBriefResult {
	out := agents.MeetingBriefResult{
		ActivityID:      ids.UUID(brief.ActivityId),
		GeneratedAt:     brief.GeneratedAt.UTC().Format(time.RFC3339),
		GeneratedBy:     string(brief.GeneratedBy),
		DurationSeconds: brief.DurationSeconds,
	}
	if brief.StartsAt != nil {
		out.StartsAt = brief.StartsAt.UTC().Format(time.RFC3339)
	}
	if brief.StartsPrecision != nil {
		out.StartsPrecision = string(*brief.StartsPrecision)
	}
	for _, section := range brief.Sections {
		part := agents.MeetingBriefPart{Kind: string(section.Kind)}
		for _, sentence := range section.Sentences {
			part.Sentences = append(part.Sentences, agentBriefLine(sentence))
		}
		out.Sections = append(out.Sections, part)
	}
	out.Plan = agentMeetingPlan(brief.Plan)
	if brief.Omitted != nil {
		for _, left := range *brief.Omitted {
			out.Omitted = append(out.Omitted, agents.MeetingBriefOmission{Source: left.Source, Reason: left.Reason})
		}
	}
	return out
}

func agentBriefLine(sentence commonapi.CompanyBriefSentence) agents.MeetingBriefLine {
	line := agents.MeetingBriefLine{Text: sentence.Text}
	if sentence.Nature != nil {
		line.Nature = string(*sentence.Nature)
	}
	for _, cited := range sentence.Evidence {
		line.Evidence = append(line.Evidence, agents.MeetingBriefCite{
			RecordType: string(cited.EntityType),
			RecordID:   ids.UUID(cited.EntityId),
		})
	}
	return line
}

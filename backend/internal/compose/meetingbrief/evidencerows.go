// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"time"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// meetingCitations is every citation in a finished brief: the sections' prose
// and each part of the plan that cites a record. Email summaries and record
// names are both attached through this one walk. A citation it misses is a bare
// "activity" chip with nothing behind it.
//
// Held by: TestEveryCitationInTheBriefIsWalked (backend/internal/compose/meetingbrief/evidencerows_test.go)
func meetingCitations(brief *activitiesapi.MeetingBrief) []*commonapi.CompanyBriefEvidence {
	var out []*commonapi.CompanyBriefEvidence
	cite := func(evidence []commonapi.CompanyBriefEvidence) {
		for i := range evidence {
			out = append(out, &evidence[i])
		}
	}
	for i := range brief.Sections {
		for j := range brief.Sections[i].Sentences {
			cite(brief.Sections[i].Sentences[j].Evidence)
		}
	}
	plan := brief.Plan
	if plan == nil {
		return out
	}
	if plan.Intent != nil {
		cite(plan.Intent.Sentence.Evidence)
	}
	if plan.Opening != nil {
		cite(plan.Opening.Evidence)
	}
	if plan.Objective != nil {
		cite(plan.Objective.Sentence.Evidence)
	}
	if plan.TopRisk != nil {
		cite(plan.TopRisk.Text.Evidence)
	}
	for i := range plan.CompanyArc {
		cite(plan.CompanyArc[i].Summary.Evidence)
	}
	for i := range plan.LikelyAsks {
		cite(plan.LikelyAsks[i].Basis.Evidence)
	}
	for i := range plan.Questions {
		cite(plan.Questions[i].Evidence)
	}
	return out
}

func emailTargets(citations []*commonapi.CompanyBriefEvidence) []briefevidence.Target {
	var targets []briefevidence.Target
	for _, cited := range citations {
		targets = append(targets, briefevidence.FromEvidenceRef(cited)...)
	}
	return targets
}

// citedActivity is one cited activity as the brief's input states it. The
// time is kept only when the row has one, not just a day.
type citedActivity struct {
	subject string
	kind    string
	at      *time.Time
	// day is the stored day of a row that has a day and no time.
	day *time.Time
}

// citedActivities reads names and dates off the rows the brief was written
// from. Every row there already passed this reader's content gate; a history
// row outside their audience is skipped, because its subject is the audience's.
func citedActivities(in Input) map[string]citedActivity {
	out := map[string]citedActivity{}
	add := func(id, kind, subject string, when Occurred) {
		row := out[id]
		if row.subject == "" {
			row.subject = subject
		}
		if row.kind == "" {
			row.kind = kind
		}
		if row.at == nil && !when.DateOnly && !when.At.IsZero() {
			at := when.At.UTC()
			row.at = &at
		}
		if row.day == nil && when.DateOnly && !when.At.IsZero() {
			day := when.At
			row.day = &day
		}
		out[id] = row
	}
	add(in.ActivityID, kindMeeting, in.Subject, Occurred{At: in.StartsAt, DateOnly: in.StartsDateOnly})
	for _, act := range in.Recent {
		add(act.ID, act.Kind, act.Subject, Occurred{At: act.At, DateOnly: act.DateOnly})
	}
	for _, prior := range in.PriorMeetings {
		add(prior.ID, kindMeeting, prior.Subject, prior.StartsAt)
	}
	for _, row := range in.History {
		if !row.Withheld {
			add(row.ID, row.Kind, row.Subject, Occurred{At: row.At, DateOnly: row.DateOnly})
		}
	}
	for _, topic := range in.CompanyHistory {
		add(topic.ID, "", topic.Subject, topic.At)
	}
	for _, kept := range in.LooksKept {
		add(kept.SourceID, "", "", Occurred{})
	}
	for _, claim := range in.Commitments {
		var when Occurred
		if claim.OccurredAt != nil {
			when = *claim.OccurredAt
		}
		add(claim.SourceID, "", claim.SourceLabel, when)
	}
	return out
}

// nameCitations names each citation the way a reader knows the record. A
// conversation goes by its subject, or by its kind and day when it has none.
// A contact and a deal go by their names.
func nameCitations(citations []*commonapi.CompanyBriefEvidence, in Input) {
	known := citedActivities(in)
	said := in.words()
	for _, cited := range citations {
		if cited.Name != nil {
			continue
		}
		var name string
		switch cited.EntityType {
		case commonapi.CompanyBriefEvidenceEntityTypeActivity:
			row, ok := known[cited.EntityId.String()]
			if !ok {
				continue
			}
			if cited.At == nil {
				cited.At = row.at
			}
			name = said.activityName(row)
		case commonapi.CompanyBriefEvidenceEntityTypeContact, commonapi.CompanyBriefEvidenceEntityTypeLead:
			name = attendeeName(in, Evidence{EntityType: string(cited.EntityType), EntityID: cited.EntityId.String()})
		case commonapi.CompanyBriefEvidenceEntityTypeDeal:
			if in.Deal != nil && in.Deal.ID == cited.EntityId.String() {
				name = in.Deal.Name
			}
		}
		if name != "" {
			cited.Name = &name
		}
	}
}

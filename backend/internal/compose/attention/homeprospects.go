// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

func quietPriority(entry homeLeadEntry) int {
	d := entry.decision
	if reviewedProspect(entry) {
		return 0
	}
	if contacts.LeadNotice(crmcontracts.LeadAssessmentStatus(entry.lead.AssessmentStatus)) || (d.LeadIntent != nil && *d.LeadIntent == crmcontracts.LeadIntentSpam) {
		return 4
	}
	if d.LeadEngagement != nil {
		switch *d.LeadEngagement {
		case crmcontracts.LeadEngagementRejection, crmcontracts.LeadEngagementIrrelevant:
			return 4
		}
	}
	// An unanswered review must not put a recent booking behind a title alone.
	l := entry.lead
	if l.ScoreReason != nil && l.ScoreOverrideReason == nil && l.Score > 0 && !outsideSales(d.LeadIntent) && colleagueLeadRank(d) == 0 {
		switch *l.ScoreReason {
		case "meeting_booked", "meeting_held", "reply":
			return 1
		}
	}
	if d.Why == "" {
		return 3
	}
	return 2
}

func colleagueLeadRank(d crmcontracts.HomeDecision) int {
	if d.LeadEngagement != nil && *d.LeadEngagement == crmcontracts.LeadEngagementColleague {
		return 1
	}
	return 0
}

func previewBasis(entry homeLeadEntry) *crmcontracts.HomeQuietLeadPreviewBasis {
	switch entry.preview {
	case 0:
		return nil
	case sharedThreadPriority:
		return new(crmcontracts.HomeQuietLeadPreviewBasisShared)
	case 3:
		if entry.lead.UpcomingMeeting != nil {
			return new(crmcontracts.HomeQuietLeadPreviewBasisMeeting)
		}
		return new(crmcontracts.HomeQuietLeadPreviewBasisTask)
	default:
		return new(crmcontracts.HomeQuietLeadPreviewBasisInquiry)
	}
}

// A title may add potential. Only a reviewed commercial conversation
// can suggest a return to a quiet lead.
func reviewedProspect(entry homeLeadEntry) bool {
	l, d := entry.lead, entry.decision
	return entry.preview == 0 && l.OwnerID != nil && l.Name != "" && (l.HasEmail || l.HasPhone) &&
		l.AssessmentStatus == "review" && l.LastActivityAt != nil && d.Why != "" &&
		d.Action == crmcontracts.HomeDecisionActionRoutine && !outsideSales(d.LeadIntent) &&
		d.LeadEngagement != nil && *d.LeadEngagement == crmcontracts.LeadEngagementCommercial
}

func reviewedProspects(folded []homeLeadEntry, loc *time.Location) *[]crmcontracts.HomeQuietLead {
	var rows []crmcontracts.HomeQuietLead
	for _, entry := range folded {
		if !reviewedProspect(entry) {
			continue
		}
		row := leadSummary(entry)
		row.Title = entry.lead.Title
		row.ActivityYear = new(entry.lead.LastActivityAt.In(loc).Year())
		rows = append(rows, row)
		if len(rows) == 3 {
			break
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return &rows
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

func quietPriority(entry homeLeadEntry) int {
	d := entry.decision
	if reviewedProspect(entry) {
		return 0
	}
	if contacts.LeadNotice(commonapi.LeadAssessmentStatus(entry.lead.AssessmentStatus)) || (d.LeadIntent != nil && *d.LeadIntent == commonapi.LeadIntentSpam) {
		return 4
	}
	if d.LeadEngagement != nil {
		switch *d.LeadEngagement {
		case commonapi.LeadEngagementRejection, commonapi.LeadEngagementIrrelevant:
			return 4
		}
	}
	// An unanswered review must not put a recent booking behind a title alone.
	l := entry.lead
	if entry.engaged && !outsideSales(d.LeadIntent) && colleagueLeadRank(d) == 0 {
		if l.VerifiedBuyer() {
			return 0
		}
		return 1
	}
	if d.Why == "" {
		return 3
	}
	return 2
}

func colleagueLeadRank(d briefapi.HomeDecision) int {
	if d.LeadEngagement != nil && *d.LeadEngagement == commonapi.LeadEngagementColleague {
		return 1
	}
	return 0
}

func previewBasis(entry homeLeadEntry) *briefapi.HomeQuietLeadPreviewBasis {
	switch entry.preview {
	case 0:
		return nil
	case sharedThreadPriority:
		return new(briefapi.HomeQuietLeadPreviewBasisShared)
	case 3:
		if entry.lead.UpcomingMeeting != nil {
			return new(briefapi.HomeQuietLeadPreviewBasisMeeting)
		}
		return new(briefapi.HomeQuietLeadPreviewBasisTask)
	default:
		return new(briefapi.HomeQuietLeadPreviewBasisInquiry)
	}
}

// A title may add potential. Only a reviewed commercial conversation
// can suggest a return to a quiet lead.
func reviewedProspect(entry homeLeadEntry) bool {
	l, d := entry.lead, entry.decision
	return entry.preview == 0 && l.OwnerID != nil && l.Name != "" && (l.HasEmail || l.HasPhone) &&
		l.AssessmentStatus == "review" && l.LastActivityAt != nil && d.Why != "" &&
		d.Action == briefapi.HomeDecisionActionRoutine && !outsideSales(d.LeadIntent) &&
		d.LeadEngagement != nil && *d.LeadEngagement == commonapi.LeadEngagementCommercial
}

func reviewedProspects(folded []homeLeadEntry, loc *time.Location) *[]briefapi.HomeQuietLead {
	var rows []briefapi.HomeQuietLead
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

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"slices"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

// Keep only the best candidates even when an import has thousands of rows.
type prospectList [3]*contacts.HomeLead

func (p *prospectList) consider(lead *contacts.HomeLead, d crmcontracts.HomeDecision) {
	if lead.OwnerID == nil || lead.Name == "" || (!lead.HasEmail && !lead.HasPhone) ||
		lead.AssessmentStatus == "waiting" || contacts.LeadNotice(crmcontracts.LeadAssessmentStatus(lead.AssessmentStatus)) ||
		outsideSales(d.LeadIntent) || d.Action == crmcontracts.HomeDecisionActionSkip || d.Action == crmcontracts.HomeDecisionActionWait {
		return
	}
	for i, other := range p {
		if other == nil || compareProspects(lead, other) < 0 {
			copy(p[i+1:], p[i:])
			p[i] = lead
			return
		}
	}
}

func compareProspects(a, b *contacts.HomeLead) int {
	return cmp.Or(cmp.Compare(b.Score, a.Score), newestFirst(a.LastActivityAt, b.LastActivityAt), b.CreatedAt.Compare(a.CreatedAt), slices.Compare(a.ID[:], b.ID[:]))
}

func (p prospectList) cards(loc *time.Location) *[]crmcontracts.HomeQuietLead {
	if p[0] == nil {
		return nil
	}
	rows := make([]crmcontracts.HomeQuietLead, 0, len(p))
	for _, l := range p {
		if l == nil {
			break
		}
		row := leadSummary(homeLeadEntry{lead: *l})
		row.Title = l.Title
		if l.LastActivityAt != nil {
			row.ActivityYear = new(l.LastActivityAt.In(loc).Year())
		}
		rows = append(rows, row)
	}
	return &rows
}

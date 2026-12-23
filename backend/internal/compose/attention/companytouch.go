// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The company pass: a row about an account says which side wrote last, as the
// contact pass does for a row about a human. One read for every company the
// page names, after the page is cut, for the reason the contact pass gives.

import (
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func applyCompanyTouches(rows []crmcontracts.WorklistItem, moments map[ids.UUID]TouchMoments) {
	for i := range rows {
		company := rows[i].Company
		if company == nil {
			continue
		}
		touch, known := moments[ids.UUID(company.Id)]
		if !known {
			continue
		}
		company.Touch = touch.wire()
	}
}

// companiesOn sets Company on every row about a company and gathers those
// companies without repeats, in the order they were met.
func companiesOn(rows []crmcontracts.WorklistItem) []ids.UUID {
	var named []ids.UUID
	seen := map[ids.UUID]bool{}
	for i := range rows {
		subject := rows[i].Subject
		if subject == nil || subject.Type != subjectCompany {
			continue
		}
		rows[i].Company = &crmcontracts.WorklistCompanyFacts{Id: subject.Id}
		id := ids.UUID(subject.Id)
		if seen[id] {
			continue
		}
		seen[id] = true
		named = append(named, id)
	}
	return named
}

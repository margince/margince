// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The deal pass: a row about a deal names the deal's company, so every list
// draws the company's mark. One read for every deal the page names.

import (
	"context"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CompanyName is a company as the reader may see it.
type CompanyName struct {
	ID   ids.UUID
	Name string
}

// dealsOn gathers the deals the rows are about, each once, as first met.
func dealsOn(rows []briefapi.WorklistItem) []ids.UUID {
	var named []ids.UUID
	seen := map[ids.UUID]bool{}
	for _, row := range rows {
		if row.Subject == nil || row.Subject.Type != subjectDeal {
			continue
		}
		id := ids.UUID(row.Subject.Id)
		if seen[id] {
			continue
		}
		seen[id] = true
		named = append(named, id)
	}
	return named
}

// nameDealCompanies is the deal pass for rows added after the page's own batch.
func (s *Service) nameDealCompanies(ctx context.Context, rows []briefapi.WorklistItem) error {
	named := dealsOn(rows)
	if s.rowBatch == nil || len(named) == 0 {
		return nil
	}
	facts, err := s.rowBatch(ctx, RowRequest{Deals: named})
	if err != nil {
		return fmt.Errorf("attention: naming the companies of the reviewed deals: %w", err)
	}
	applyDealCompanies(rows, facts.DealCompanies)
	return nil
}

func applyDealCompanies(rows []briefapi.WorklistItem, companies map[ids.UUID]CompanyName) {
	for i := range rows {
		subject := rows[i].Subject
		if subject == nil || subject.Type != subjectDeal {
			continue
		}
		if company, known := companies[ids.UUID(subject.Id)]; known {
			rows[i].DealCompany = &briefapi.WorklistDealCompany{Id: openapi_types.UUID(company.ID), Name: company.Name}
		}
	}
}

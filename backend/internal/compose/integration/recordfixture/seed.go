// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordfixture

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// SeedDeal creates a deal owned by the given user, acting as admin.
func (e *Env) SeedDeal(t *testing.T, name string, pipeline ids.PipelineID, stage ids.StageID, owner *ids.UUID) ids.UUID {
	t.Helper()
	d, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Source: provenance.RecordSourceManual,
		Name:   name, PipelineID: pipeline, StageID: stage, OwnerID: contactenv.UserIDPtr(owner),
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(d.Id)
}

// SeedOpenDealOn creates an open deal on a company, in the default pipeline,
// acting as admin.
func (e *Env) SeedOpenDealOn(t *testing.T, name string, company ids.UUID) ids.UUID {
	t.Helper()
	pipeline, open, _ := DealFixture(t, e)
	companyID := ids.From[ids.CompanyKind](company)
	d, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Source: provenance.RecordSourceManual,
		Name:   name, PipelineID: pipeline, StageID: open, CompanyID: &companyID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(d.Id)
}

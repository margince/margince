// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package recordfixture binds stores for tests that do not exercise record merging.
package recordfixture

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/installseam/dealseam"
	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/database"
)

// Env holds the stores needed for deal and project writes.
type Env struct {
	contactenv.Env
	Deals    *deals.Store
	Projects *projects.Store
}

// Setup uses the production deal and project links without the merge edges,
// so a deal merge through it is refused.
func Setup(t *testing.T) *Env {
	t.Helper()
	return SetupWith(t, dealseam.Deals())
}

// SetupWith builds the deal store on inst. A suite that merges deals passes
// installseam.Deals(), and so imports the modules a merge reaches.
func SetupWith(t *testing.T, inst deals.Installation) *Env {
	t.Helper()
	records := contactenv.Setup(t)
	db := records.DB()
	return &Env{
		Env:      *records,
		Deals:    deals.NewStore(db, inst),
		Projects: ProjectsStore(db),
	}
}

// ProjectsStore keeps the company and deal edges required by project writes.
func ProjectsStore(db *database.DB) *projects.Store {
	return projects.NewStore(db).
		WithCompanyEdges(contacts.AttachCompanyToProjectTx, projects.CompaniesFrom(contacts.CompaniesOnProjectTx), contacts.FirstCustomersOnProjectsTx).
		WithDealLink(dealseam.ProjectDealLink(deals.NewStore(db, dealseam.Deals())))
}

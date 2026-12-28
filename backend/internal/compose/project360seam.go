// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The seam behind read_project_360. It delegates to the SAME service the
// HTTP page is assembled by (compose/project360) rather than reimplementing
// any section: one assembly, read by two transports, so the tool and
// GET /projects/{id}/360 cannot disagree about what this caller may see.

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/project360"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/customfields"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// newProject360Service is the page's own service, built over the same
// field-catalog-bearing stores the handler set uses. The tool, the handoff and
// the page all read through it.
func newProject360Service(pool *pgxpool.Pool) *project360.Service {
	catalog := customfields.NewService(pool, nil)
	return project360.NewService(
		pool,
		deals.NewStore(InstallationDB(pool), DealsInstallation()).WithFieldCatalog(catalog),
		ProjectsStore(pool),
		contacts.NewStore(InstallationDB(pool)).WithFieldCatalog(catalog),
		contracts.NewStore(InstallationDB(pool), ContractFreezeRate(pool), ContractTimezone()).WithFieldCatalog(catalog),
		activities.NewStore(InstallationDB(pool)).WithFieldCatalog(catalog),
		clockNow,
	)
}

// project360Reader binds the tool to the page's own service.
func project360Reader(pool *pgxpool.Pool) agents.Project360Reader {
	svc := newProject360Service(pool)
	return func(ctx context.Context, projectID ids.UUID) (projectsapi.Project360, error) {
		return svc.Assemble(ctx, ids.From[ids.ProjectKind](projectID))
	}
}

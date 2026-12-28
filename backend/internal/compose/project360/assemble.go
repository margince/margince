// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package project360

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/standingline"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// sectionLimit is how many rows of a nested collection one 360 carries.
// The section is a summary with a "there is more" flag, not a paging
// surface: follow-up pages come from the endpoint that owns the collection.
const sectionLimit = 25

// SectionLimit is sectionLimit for a reader that composes this read, so the
// page and the handoff cut every list at the same row.
const SectionLimit = sectionLimit

// sectionDocuments names the documents section, which the contract's
// sections_omitted vocabulary does not carry because it has no omission case.
const sectionDocuments projectsapi.Project360Section = "documents"

// Reading says which parts of the page one caller wants. The zero value is the
// whole page.
type Reading struct {
	// Only limits the optional sections that are read. Empty reads them all.
	Only []projectsapi.Project360Section
	// ExcludeSystemMinted leaves the clock's own reminders out of the open
	// commitments. The page lists them, because they are on the project; a
	// reader that lists promises somebody made sets this.
	ExcludeSystemMinted bool
}

func (r Reading) wants(section projectsapi.Project360Section) bool {
	return len(r.Only) == 0 || slices.Contains(r.Only, section)
}

// Result is one read of the page. Page is the wire shape. Tasks are the open
// tasks its commitments section was cut from, for a reader that carries more of
// each task than the page does.
type Result struct {
	Page  projectsapi.Project360
	Tasks []activities.OpenTask
}

// Service assembles the project page from the module stores it composes.
type Service struct {
	pool       *pgxpool.Pool
	deals      *deals.Store
	projects   *projects.Store
	contacts   *contacts.Store
	contracts  *contracts.Store
	activities *activities.Store
	now        func() time.Time
}

// NewService binds the composite read to its module stores. now is the
// injected clock: the phase durations and the overdue flag are duration
// comparisons against "now", and a test pins the instant so neither can
// flake between seeding and reading.
func NewService(
	pool *pgxpool.Pool,
	dealStore *deals.Store,
	projectStore *projects.Store,
	contactsStore *contacts.Store,
	contractStore *contracts.Store,
	activityStore *activities.Store,
	now func() time.Time,
) *Service {
	return &Service{
		pool: pool, deals: dealStore, projects: projectStore, contacts: contactsStore,
		contracts: contractStore, activities: activityStore, now: now,
	}
}

// catalogs is what the page reads ABOVE its transaction: each custom-field
// catalog opens a connection of its own, and the page holds the only
// connection its sections have for as long as it runs.
//
// The company catalog is NOT here: reading it takes company:read,
// and a refusal above the transaction would fail the whole page for a caller
// who may read the project but not its company. The company section
// reads it itself, so that refusal lands as an omission.
type catalogs struct {
	project projects.CustomColumns
	deal    deals.CustomColumns
	// company is here for the same reason as the two above and was
	// missing: the company section read the catalog itself, from inside
	// the page's transaction, which is a second connection taken while this
	// one is held. Under a loaded pool that waits on the connection it is
	// already inside — a deadlock Postgres cannot break, because it sees two
	// unrelated sessions rather than one goroutine waiting on itself.
	company contacts.CustomColumns
	// activity fills the timeline section's custom-field values.
	activity activities.CustomColumns
}

func (s *Service) readCatalogs(ctx context.Context) (catalogs, error) {
	var c catalogs
	var err error
	if c.project, err = s.projects.ActiveProjectColumns(ctx); err != nil {
		return catalogs{}, err
	}
	if c.deal, err = s.deals.ActiveDealColumns(ctx); err != nil {
		return catalogs{}, err
	}
	if c.activity, err = s.activities.ActiveActivityColumns(ctx); err != nil {
		return catalogs{}, err
	}
	// The company catalog is read HERE like the two above, and a caller
	// without the company grant is not refused the page for it.
	//
	// That read is gated on company:read — the same grant the section
	// itself is gated on — so a refusal here is not news: readCompany
	// still asks, still refuses, and the assembly still omits the section and
	// names it. Propagating it would turn a NARROWED page into a refused one
	// for every reader who may see the project and not its company.
	//
	// Only a denial is swallowed. Any other failure is a real one, and empty
	// columns handed to a caller who does hold the grant would silently drop
	// the company's custom fields from the page.
	switch c.company, err = s.contacts.ActiveCompanyColumns(ctx); {
	case err == nil, errors.Is(err, apperrors.ErrPermissionDenied):
	default:
		return catalogs{}, err
	}
	return c, nil
}

// Assemble reads the whole project page inside ONE workspace transaction.
// The project read is mandatory and its refusal is the whole read's
// refusal; every other section is attempted, and a section refused for
// lack of a grant is omitted and named rather than returned empty.
func (s *Service) Assemble(ctx context.Context, projectID ids.ProjectID) (projectsapi.Project360, error) {
	res, err := s.Read(ctx, projectID, Reading{})
	return res.Page, err
}

// Read is Assemble for a reader that wants part of the page, or its tasks.
func (s *Service) Read(ctx context.Context, projectID ids.ProjectID, reading Reading) (Result, error) {
	// The object question at the entry point, not only inside GetProjectTx.
	// This page is reached from an MCP tool as well as a browser, so the seam
	// that admits the caller is worth being able to read here.
	if err := auth.Require(ctx, "project", principal.ActionRead); err != nil {
		return Result{}, err
	}
	now := s.now().UTC()
	out := projectsapi.Project360{AsOf: now, SectionsOmitted: []projectsapi.Project360Section{}}
	cats, err := s.readCatalogs(ctx)
	if err != nil {
		return Result{}, err
	}
	var tasks []activities.OpenTask
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		project, err := s.projects.GetProjectTx(ctx, tx, projectID, storekit.LiveOnly, cats.project)
		if err != nil {
			return err
		}
		out.Project = project
		a := &assembly{
			svc: s, ctx: ctx, tx: tx, projectID: projectID, now: now, cats: cats, out: &out,
			reading: reading,
		}
		err = a.sections()
		tasks = a.tasks
		if err != nil {
			return err
		}
		return standingline.AttachTx(ctx, tx, standingline.KindProject, projectID.UUID, &out.StandingLine)
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Page: out, Tasks: tasks}, nil
}

// assembly is one 360's working state. The activity facts feed two sections
// (coverage and rollups), so they are read once here and shared rather than
// counted twice at two instants.
type assembly struct {
	svc       *Service
	ctx       context.Context
	tx        pgx.Tx
	projectID ids.ProjectID
	now       time.Time
	cats      catalogs
	out       *projectsapi.Project360
	reading   Reading

	facts     activities.ProjectActivityFacts
	factsRead bool
	// tasks are the open tasks the commitments section was cut from.
	tasks []activities.OpenTask
}

// sections runs each optional section behind its own grant, in a fixed
// order so two reads of the same project produce the same sections_omitted
// list. A section that refuses with apperrors.ErrPermissionDenied is
// omitted and named; any other error fails the whole read, because a
// section that broke for a real reason must never be reported as one the
// caller may not see.
func (a *assembly) sections() error {
	each := []struct {
		name projectsapi.Project360Section
		read func() error
	}{
		{projectsapi.Project360SectionCompany, a.readCompany},
		{projectsapi.Project360SectionPhaseHistory, a.readPhaseHistory},
		{projectsapi.Project360SectionDeals, a.readDeals},
		{projectsapi.Project360SectionStakeholders, a.readStakeholders},
		{projectsapi.Project360SectionHealth, a.readHealth},
		{projectsapi.Project360SectionContracts, a.readContracts},
		{projectsapi.Project360SectionCommitments, a.readCommitments},
		{projectsapi.Project360SectionActivities, a.readTimeline},
		{projectsapi.Project360SectionCoverage, a.readCoverage},
		{projectsapi.Project360SectionRollups, a.readRollups},
	}
	for _, section := range each {
		if !a.reading.wants(section.name) {
			continue
		}
		err := section.read()
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			a.out.SectionsOmitted = append(a.out.SectionsOmitted, section.name)
			continue
		}
		if err != nil {
			return fmt.Errorf("project 360 section %q: %w", section.name, err)
		}
	}
	// Documents ride the project grant, which the anchor read already held,
	// so the section is present whenever the page is — and it runs after
	// the loop because it has no omission case to name.
	if !a.reading.wants(sectionDocuments) {
		return nil
	}
	return a.readDocuments()
}

// activityFacts reads the timeline's counts once per request.
func (a *assembly) activityFacts() (activities.ProjectActivityFacts, error) {
	if a.factsRead {
		return a.facts, nil
	}
	facts, err := a.svc.activities.ProjectActivityFactsTx(a.ctx, a.tx, a.projectID, a.now)
	if err != nil {
		return activities.ProjectActivityFacts{}, err
	}
	a.facts, a.factsRead = facts, true
	return facts, nil
}

// pageInfo carries a store page onto the wire shape, cursor included: page
// two comes from the endpoint that owns the collection, and that endpoint
// needs this section's edge to continue from it. A section that said "more"
// without saying where made the record page fetch page one again and show
// every row twice.
func pageInfo(p storekit.Page) commonapi.PageInfo {
	info := commonapi.PageInfo{HasMore: p.HasMore}
	if p.NextCursor != "" {
		info.NextCursor = &p.NextCursor
	}
	return info
}

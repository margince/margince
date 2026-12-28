// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The project read paths: single-row get, the filtered keyset list, and
// the one column list + scanner every project read shares.

package projects

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// GetProject resolves one project under the caller's row scope.
func (s *Store) GetProject(ctx context.Context, id ids.ProjectID, archived storekit.ArchivedFilter) (projectsapi.Project, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionRead); err != nil {
		return projectsapi.Project{}, err
	}
	var out projectsapi.Project
	err := s.Tx(ctx, func(tx pgx.Tx) (err error) {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		if err := auth.EnsureVisible(ctx, tx, projectObject, id.UUID); err != nil {
			return err
		}
		p, err := readProject(ctx, tx, id, archived, active)
		if err != nil {
			return err
		}
		out, err = s.maskProjectForCaller(ctx, tx, p)
		return err
	})
	return out, err
}

// ActiveProjectColumns is the caller-side half of GetProjectTx. A caller that
// opens the transaction itself reads this first and threads the answer in.
// The read takes a connection of its own. It takes
// project:read, as contacts's ActiveCompanyColumns takes company:read:
// which columns a record type carries is a fact about that record type.
func (s *Store) ActiveProjectColumns(ctx context.Context) (CustomColumns, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionRead); err != nil {
		return CustomColumns{}, err
	}
	cols, err := s.catalogColumns(ctx)
	if err != nil {
		return CustomColumns{}, err
	}
	return CustomColumns{cols: cols}, nil
}

// GetProjectTx is GetProject inside a caller-opened transaction — the
// composite record read, whose anchor must be read at the same instant as
// every section under it. Same gate, same row scope, same field mask.
func (s *Store) GetProjectTx(ctx context.Context, tx pgx.Tx, id ids.ProjectID, archived storekit.ArchivedFilter, active CustomColumns) (projectsapi.Project, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionRead); err != nil {
		return projectsapi.Project{}, err
	}
	if err := auth.EnsureVisible(ctx, tx, projectObject, id.UUID); err != nil {
		return projectsapi.Project{}, err
	}
	p, err := readProject(ctx, tx, id, archived, active.cols)
	if err != nil {
		return projectsapi.Project{}, err
	}
	return s.maskProjectForCaller(ctx, tx, p)
}

// ListProjectsInput is one filtered, sorted, cursor-paginated list read.
type ListProjectsInput struct {
	Cursor    *string
	Offset    *int
	Limit     *int
	Query     *string
	CompanyID *ids.CompanyID
	OwnerID   *ids.UserID
	// OwnerTeamID and Unassigned are the other two owner dials; with OwnerID
	// they are one predicate, storekit.OwnershipClause.
	OwnerTeamID     *ids.TeamID
	Unassigned      *bool
	Phase           *string
	Key             *string
	IncludeArchived bool
	// Sort is the contract's sort spec, validated against the core
	// vocabulary below plus the workspace's active cf_ columns.
	Sort *string
	// CustomFilters carries the request's cf_* query parameters —
	// equality matches against active custom columns (storekit listquery).
	CustomFilters map[string]string
}

// projectQuickFindExpr is the quick-find substring target. A human looking
// for a project reaches for its name OR the handle they write in subject
// lines, so both are folded into one expression — the weighted search_tsv
// the same clause matches already indexes the pair.
const projectQuickFindExpr = `(coalesce(name,'') || ' ' || coalesce(key,''))`

// projectNameField is the column a project sorts by name on. Spelled here
// rather than borrowed from another module's constant of the same value: the
// two are equal by coincidence, not by rule.
const projectNameField = "name"

// The two columns the list draws that it did not sort by.
const (
	projectPhaseColumn   = "phase"
	projectCompanyColumn = "company_id"
)

// projectListFields is the project list's core sortable vocabulary.
var projectListFields = map[string]storekit.SortField{
	"created_at":        storekit.Column(storekit.KindTimestamp),
	"updated_at":        storekit.Column(storekit.KindTimestamp),
	"last_activity_at":  storekit.Column(storekit.KindTimestamp),
	projectNameField:    storekit.Column(fieldcatalog.TypeText),
	targetEndDateColumn: storekit.Column(fieldcatalog.TypeDate),
	filterOwnerID:       storekit.OwnerNameSort(projectObject),
	// The Phase header, by how LIVE the work is rather than by the word.
	// phaseRank is the account page's own arrangement, read here so the two
	// surfaces cannot disagree about which phase comes first.
	projectPhaseColumn: {Kind: fieldcatalog.TypeNumber, Expr: orderByPhase},
	// The Company header. A project names one account and the reader may not
	// see every account, so the same rule the deals list applies holds here:
	// ordering by a name is reading it, and a company outside this caller's
	// scope orders the page by nothing.
	projectCompanyColumn: {Kind: fieldcatalog.TypeText, Expr: orderByReadableCompany},
}

// orderByPhase arranges projects the way the account page already arranges
// them (phaseRank), rather than by the phase word.
func orderByPhase(context.Context, func(any) int) (string, error) {
	return phaseRank("project"), nil
}

// orderByReadableCompany orders by the name of the company company_id names,
// and by nothing where the row masks it.
//
// Ordering by a value is reading it, so it takes the same bounds as the row's
// company_id. A withheld first customer answers NULL and sorts last; a later
// visible customer never stands in for it.
func orderByReadableCompany(ctx context.Context, arg func(any) int) (string, error) {
	customer, err := auth.ProjectCustomerSQL(ctx, "project.id", arg)
	if err != nil {
		return "", err
	}
	return `(SELECT company_sort.display_name FROM company company_sort
	          WHERE company_sort.id = ` + customer.Readable + `)`, nil
}

// ListProjects answers one page under the caller's row scope.
func (s *Store) ListProjects(ctx context.Context, in ListProjectsInput) ([]projectsapi.Project, storekit.Page, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	var (
		out  []projectsapi.Project
		page storekit.Page
	)
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		pre, err := storekit.BuildListPrelude(ctx, projectObject, "projects", projectListFields, active,
			in.Sort, in.Limit, in.Cursor, in.CustomFilters)
		if err != nil {
			return err
		}
		if err := pre.Skip(in.Offset); err != nil {
			return err
		}
		terms := func(arg func(any) int) ([]string, error) { return appendProjectFilters(ctx, nil, in, arg) }
		own, err := terms(pre.Arg)
		if err != nil {
			return err
		}
		pre.Count(terms)
		where := append(pre.Where(), own...)
		out, page, err = storekit.RunListPageTx(ctx, tx, pre, projectObject, projectColumns, active, where, scanProjectPage,
			func(p projectsapi.Project) (time.Time, ids.UUID) { return p.CreatedAt, ids.UUID(p.Id) },
			func(tx pgx.Tx, page []projectsapi.Project) error {
				return maskProjects(ctx, tx, page, s.projectCustomers)
			})
		return err
	})
	return out, page, err
}

// scanProjectPage drains one list query's rows: each project plus, under a
// non-default sort, the row's cursor key.
func scanProjectPage(rows pgx.Rows, active []fieldcatalog.Column, sorted *storekit.ListSort) ([]projectsapi.Project, []*string, error) {
	var projects []projectsapi.Project
	var cursorKeys []*string
	for rows.Next() {
		var key *string
		extra := []any{}
		if sorted != nil {
			extra = append(extra, &key)
		}
		p, err := scanProject(rows, active, extra...)
		if err != nil {
			return nil, nil, err
		}
		projects = append(projects, p)
		cursorKeys = append(cursorKeys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return projects, cursorKeys, nil
}

// appendProjectFilters translates the caller's list filters into WHERE
// clauses (the cf_ filters and the keyset cursor stay in ListProjects).
func appendProjectFilters(ctx context.Context, where []string, in ListProjectsInput, arg func(any) int) ([]string, error) {
	if !in.IncludeArchived {
		where = append(where, "archived_at IS NULL")
	}
	if q, ok := storekit.QuickFindQuery(in.Query); ok {
		where = append(where, storekit.QuickFindClause(arg(q), projectQuickFindExpr))
	}
	if in.CompanyID != nil {
		// Any of the project's live companies, not the legacy anchor column.
		// A project is work several companies do together.
		// Narrowing the list to a partner must show the deliveries that partner is on.
		// A match discloses the project-company pair.
		// A caller who may not read the edges is refused the filter, as the company page's project list is.
		edges, err := auth.ProjectCompanyEdgesSQL(ctx, arg)
		if err != nil {
			return nil, err
		}
		if !edges.Readable {
			return nil, apperrors.ErrPermissionDenied
		}
		where = append(where, storekit.SQLf("EXISTS (SELECT 1 %s AND %s = project.id AND %s = $%d)",
			edges.Source, auth.ProjectEdgeProject, auth.ProjectEdgeCompany, arg(*in.CompanyID)))
	}
	ownership, err := storekit.OwnershipClause(in.OwnerID, in.OwnerTeamID, in.Unassigned, arg)
	if err != nil {
		return nil, err
	}
	if ownership != "" {
		where = append(where, ownership)
	}
	if in.Phase != nil {
		where = append(where, storekit.SQLf("phase = $%d", arg(*in.Phase)))
	}
	// The key is matched case-insensitively because that is how its
	// uniqueness index is built — a lookup that disagreed with the
	// constraint would report "not found" for a key that cannot be created.
	if in.Key != nil {
		where = append(where, storekit.SQLf("lower(key) = lower($%d)", arg(*in.Key)))
	}
	return where, nil
}

// A var rather than a const: the seat-name subselect is built by a function.
var projectColumns = `id, name, key, company_id, owner_id, phase, closed_reason,
	description, started_at, target_end_date, ended_at, last_activity_at, ` + LastActivityDaySQL(projectObject) + `,
	source, captured_by,
	source_system, source_author_id, source_author_name,
	` + sourceAuthorSeatNameSQL("project") + `,
	version, created_at, updated_at, archived_at, legal_hold`

// readProject resolves one project row; active names the custom-field
// columns to carry alongside the core ones — nil for internal decision
// reads whose result never reaches the wire.
func readProject(ctx context.Context, tx pgx.Tx, id ids.ProjectID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (projectsapi.Project, error) {
	q := `SELECT ` + projectColumns + storekit.SelectSuffix(active) + ` FROM project WHERE id = $1`
	if archived == storekit.LiveOnly {
		q += liveRowsClause
	}
	p, err := scanProject(tx.QueryRow(ctx, q, id), active)
	if errors.Is(err, pgx.ErrNoRows) {
		return projectsapi.Project{}, apperrors.ErrNotFound
	}
	return p, err
}

// scanProject scans core + active custom columns; extra receives any
// trailing expressions the caller's SELECT appended.
func scanProject(row pgx.Row, active []fieldcatalog.Column, extra ...any) (projectsapi.Project, error) {
	var p projectsapi.Project
	var id, companyID ids.UUID
	var ownerID *ids.UUID
	var phase string
	var startedAt, targetEnd, endedAt *time.Time
	var version int64
	var lastActivityDay bool
	var sourceSystem, authorName, authorSeatName *string
	var authorID *ids.UUID

	dests := []any{
		&id, &p.Name, &p.Key, &companyID, &ownerID, &phase, &p.ClosedReason,
		&p.Description, &startedAt, &targetEnd, &endedAt, &p.LastActivityAt, &lastActivityDay,
		&p.Source, &p.CapturedBy,
		&sourceSystem, &authorID, &authorName, &authorSeatName,
		&version, &p.CreatedAt, &p.UpdatedAt, &p.ArchivedAt, &p.LegalHold,
	}
	cf := storekit.ScanDests(active)
	if err := row.Scan(append(append(dests, cf...), extra...)...); err != nil {
		return p, err
	}
	if values := storekit.ExtractValues(active, cf); len(values) > 0 {
		p.AdditionalProperties = values
	}

	p.Id = openapi_types.UUID(id)
	anchor := openapi_types.UUID(companyID)
	p.CompanyId = &anchor
	p.OwnerId = (*openapi_types.UUID)(ownerID)
	projectPhase := projectsapi.ProjectPhase(phase)
	p.Phase = &projectPhase
	if startedAt != nil {
		p.StartedAt = &openapi_types.Date{Time: *startedAt}
	}
	if targetEnd != nil {
		p.TargetEndDate = &openapi_types.Date{Time: *targetEnd}
	}
	if endedAt != nil {
		p.EndedAt = &openapi_types.Date{Time: *endedAt}
	}
	p.Version = &version
	p.LastActivityPrecision = occurredday.ClockPrecision[commonapi.OccurredPrecision](p.LastActivityAt, lastActivityDay)
	p.Author = sourceAuthorOf(authorID, authorSeatName, authorName, sourceSystem)
	return p, nil
}

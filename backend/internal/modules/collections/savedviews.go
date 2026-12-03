// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package collections

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/recordkinds"
)

// Saved views belong to one user. Reads enforce ownership and workspace RLS.

const savedViewColumns = `id, owner_id, resource, name, query, version, created_at, updated_at, archived_at`

// The one key inside a saved view's `query` that carries a filter tree, and the
// wire field a refusal of it names. Spelled once so the create/update gate and
// the export path cannot look under different keys.
const (
	viewFilterKey  = "filter"
	viewQueryField = "query"
)

// maxViewQueryBytes bounds a saved view's query as JSON. Every list of the
// owner's views carries each query whole.
const maxViewQueryBytes = 64 << 10

func checkViewQuerySize(query map[string]any) error {
	encoded, err := json.Marshal(query)
	if err != nil {
		return fmt.Errorf("encode saved view query: %w", err)
	}
	if len(encoded) > maxViewQueryBytes {
		return &BadInputError{Field: viewQueryField, Code: "too_large", Reason: fmt.Sprintf(
			"a saved view's query holds at most %d bytes as JSON; this one has %d", maxViewQueryBytes, len(encoded))}
	}
	return nil
}

// selectSavedView is the shared projection prefix for every saved_view read —
// one spelling so the columns can't drift between the list, get, and delete paths.
const selectSavedView = "SELECT " + savedViewColumns + " FROM saved_view WHERE "

type savedViewRow struct {
	ID         ids.SavedViewID
	OwnerID    ids.UserID
	Resource   string
	Name       string
	Query      map[string]any
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	ArchivedAt *time.Time
}

func wireSavedView(v savedViewRow) crmcontracts.SavedView {
	return crmcontracts.SavedView{
		Id:         openapi_types.UUID(v.ID.UUID),
		OwnerId:    openapi_types.UUID(v.OwnerID.UUID),
		Resource:   v.Resource,
		Name:       v.Name,
		Query:      v.Query,
		Version:    v.Version,
		CreatedAt:  &v.CreatedAt,
		UpdatedAt:  &v.UpdatedAt,
		ArchivedAt: v.ArchivedAt,
	}
}

func scanSavedView(r pgx.Row) (savedViewRow, error) {
	var v savedViewRow
	err := r.Scan(&v.ID, &v.OwnerID, &v.Resource,
		&v.Name, &v.Query, &v.Version, &v.CreatedAt, &v.UpdatedAt, &v.ArchivedAt)
	return v, err
}

// viewOwner resolves the human whose personal view state a call may touch:
// the acting user, or — for an agent/passport call — the human it acts on
// behalf of ("agent ≤ human"). A principal with no human identity (the
// system actor) cannot own a personal view.
func viewOwner(ctx context.Context) (ids.UserID, error) {
	p, err := storekit.Actor(ctx)
	if err != nil {
		return ids.UserID{}, err
	}
	// The principal carries the human identity as an untyped platform-seam
	// UUID; a saved view's owner is a user, so it is asserted as such here.
	switch {
	case !p.UserID.IsZero():
		return ids.From[ids.UserKind](p.UserID), nil
	case !p.OnBehalfOf.IsZero():
		return ids.From[ids.UserKind](p.OnBehalfOf), nil
	default:
		return ids.UserID{}, fmt.Errorf("a saved view needs a human owner: %w", apperrors.ErrPermissionDenied)
	}
}

func (s *Store) ListSavedViews(ctx context.Context, resource *string, archived storekit.ArchivedFilter) ([]savedViewRow, bool, error) {
	if err := auth.Require(ctx, "saved_view", principal.ActionRead); err != nil {
		return nil, false, err
	}
	owner, err := viewOwner(ctx)
	if err != nil {
		return nil, false, err
	}
	var out []savedViewRow
	truncated := false
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var args []any
		arg := func(v any) int { args = append(args, v); return len(args) }
		where := []string{fmt.Sprintf("owner_id = $%d", arg(owner))}
		if resource != nil {
			where = append(where, fmt.Sprintf("resource = $%d", arg(*resource)))
		}
		if archived != storekit.IncludeArchived {
			where = append(where, "archived_at IS NULL")
		}
		query := selectSavedView + strings.Join(where, " AND ") +
			fmt.Sprintf(" ORDER BY name, id LIMIT $%d", arg(catalogCap+1))
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			v, err := scanSavedView(rows)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(out) > catalogCap {
			out = out[:catalogCap]
			truncated = true
		}
		return nil
	})
	return out, truncated, err
}

type CreateSavedViewInput struct {
	Resource string
	Name     string
	Query    map[string]any
}

func (s *Store) CreateSavedView(ctx context.Context, in CreateSavedViewInput) (savedViewRow, error) {
	if err := auth.Require(ctx, "saved_view", principal.ActionCreate); err != nil {
		return savedViewRow{}, err
	}
	owner, err := viewOwner(ctx)
	if err != nil {
		return savedViewRow{}, err
	}
	name, err := httperr.RequireNonBlank("name", in.Name)
	if err != nil {
		return savedViewRow{}, err
	}
	in.Name = name
	if _, err := httperr.RequireNonBlank("resource", in.Resource); err != nil {
		return savedViewRow{}, err
	}
	if kindUnavailable(ctx, in.Resource) {
		return savedViewRow{}, &BadInputError{Field: "resource", Reason: fmt.Sprintf(
			"%q is not a record kind you can read; read GET /v1/record-kinds for the kinds there are", in.Resource)}
	}
	if in.Resource == "" {
		return savedViewRow{}, &BadInputError{Field: "resource", Code: codeRequired, Reason: "a view needs the kind of record it lists"}
	}
	if in.Query == nil {
		return savedViewRow{}, &BadInputError{Field: viewQueryField, Code: codeRequired, Reason: "a view needs a query"}
	}
	if err := checkViewQuerySize(in.Query); err != nil {
		return savedViewRow{}, err
	}
	if err := s.validateViewFilter(ctx, in.Resource, in.Query); err != nil {
		return savedViewRow{}, err
	}
	var out savedViewRow
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			INSERT INTO saved_view (owner_id, resource, name, query)
			VALUES ($1, $2, $3, $4)
			RETURNING `+savedViewColumns,
			owner, in.Resource, in.Name, in.Query)
		var err error
		if out, err = scanSavedView(row); err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "create", "saved_view", out.ID.UUID, nil, map[string]any{
			"resource": out.Resource, "name": out.Name,
		})
		return err
	})
	return out, savedViewNameError(err)
}

func (s *Store) GetSavedView(ctx context.Context, id ids.SavedViewID) (savedViewRow, error) {
	if err := auth.Require(ctx, "saved_view", principal.ActionRead); err != nil {
		return savedViewRow{}, err
	}
	owner, err := viewOwner(ctx)
	if err != nil {
		return savedViewRow{}, err
	}
	var out savedViewRow
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanSavedView(tx.QueryRow(ctx,
			selectSavedView+"id = $1 AND owner_id = $2", id, owner))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Another user's view (or none) reads as absent — existence-hiding.
		return savedViewRow{}, apperrors.ErrNotFound
	}
	return out, err
}

// validateViewFilter proves a saved view's filter state is evaluable against
// its resource's closed vocabulary before the view is stored — the same proof
// CreateList runs over a dynamic list's definition, and for the same reason:
// otherwise the first thing that ever checks the filter is an export, so the
// author learns their view is unusable from a surface they reached much later
// rather than from the one that accepted it.
//
// Three states are legitimately unvalidatable and pass through:
//
//   - A view with NO filter state. A saved view is columns, sort and grouping
//     as much as it is a filter.
//   - A filter of `null`, which is how a client spells "cleared" — the same
//     answer as absent, and read the same way at export.
//   - A resource with no segment engine (activities, partners are not
//     predicate-leaf resources). There is no vocabulary to check against; the
//     export path refuses such a view outright on its own grounds.
func (s *Store) validateViewFilter(ctx context.Context, resource string, query map[string]any) error {
	rawFilter, present := query[viewFilterKey]
	if !present || rawFilter == nil {
		return nil
	}
	engineKey, filterable := viewResourceToEngine[resource]
	if recordkinds.IsExtensionName(resource) {
		engineKey, filterable = resource, true
	}
	if !filterable {
		return nil
	}
	filterMap, isTree := rawFilter.(map[string]any)
	if !isTree {
		return &BadInputError{Field: viewQueryField, Reason: "filter state must be a filter tree"}
	}
	if kindUnavailable(ctx, engineKey) {
		return &BadInputError{Field: viewQueryField, Reason: "the records of this view are unavailable"}
	}
	engine, ok, err := s.SegmentEngine(ctx, engineKey)
	if err != nil {
		return err
	}
	if !ok {
		// viewResourceToEngine named an engine key that segmentEngines does not
		// carry — the two maps have drifted, which is ours to fix rather than
		// the caller's to work around.
		return fmt.Errorf("saved view resource %q maps to %q, which has no segment engine", resource, engineKey)
	}
	return compileForValidation(engine, filterMap, viewQueryField)
}

type UpdateSavedViewInput struct {
	Name      *string
	Query     *map[string]any
	IfVersion *int64
}

func (s *Store) UpdateSavedView(ctx context.Context, id ids.SavedViewID, in UpdateSavedViewInput) (savedViewRow, error) {
	if err := auth.Require(ctx, "saved_view", principal.ActionUpdate); err != nil {
		return savedViewRow{}, err
	}
	owner, err := viewOwner(ctx)
	if err != nil {
		return savedViewRow{}, err
	}
	// A replaced filter is checked too, or the create-time gate is a formality
	// one PATCH walks around. Resolved BEFORE the write transaction opens:
	// SegmentEngine reads the custom-field catalogue on its own pool
	// connection, and a second acquire while holding a transaction is the
	// deadlock shape the sibling seams spell out.
	//
	// Through GetSavedView, which means replacing a query needs saved_view:read
	// as well as :update. That coupling is deliberate rather than incidental:
	// this operation ANSWERS with the view (the handler writes wireSavedView
	// as its 200 body), so a principal who may PATCH it is already shown it —
	// update-without-read is not a coherent grant for this resource. The
	// alternative, a private read that skips the object gate, would be a path
	// returning a record without the gate every other read carries, which is a
	// worse thing to own than a grant combination no seeded role has.
	if in.Query != nil {
		if err := checkViewQuerySize(*in.Query); err != nil {
			return savedViewRow{}, err
		}
		current, err := s.GetSavedView(ctx, id)
		if err != nil {
			return savedViewRow{}, err
		}
		// An archived view takes no edit, so its filter is not judged either.
		if current.ArchivedAt != nil {
			return savedViewRow{}, auth.Archived("saved_view")
		}
		// The stored resource, never a caller-supplied one: a view's resource is
		// immutable (this input carries no Resource), so the vocabulary a filter
		// is checked against is the one it will actually be evaluated with.
		if err := s.validateViewFilter(ctx, current.Resource, *in.Query); err != nil {
			return savedViewRow{}, err
		}
	}
	var out savedViewRow
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		current, err := ownedSavedView(ctx, tx, id, owner)
		if err != nil {
			return err
		}
		if err := auth.RefuseArchived(ctx, tx, "saved_view", id.UUID); err != nil {
			return err
		}
		p := storekit.NewPatch()
		if in.Name != nil {
			name, err := httperr.RequireNonBlank("name", *in.Name)
			if err != nil {
				return err
			}
			p.Set("name", current.Name, name)
		}
		if in.Query != nil {
			p.Set("query", current.Query, *in.Query)
		}
		if p.Empty() {
			if err := storekit.EnsureIfMatch(ctx, tx, "saved_view", id.UUID, in.IfVersion); err != nil {
				return err
			}
			out = current
			return nil
		}
		if err := p.ApplyGuarded(ctx, tx, "saved_view", id.UUID, in.IfVersion); err != nil {
			return fmt.Errorf("apply saved_view patch: %w", err)
		}
		if _, err := storekit.Audit(ctx, tx, "update", "saved_view", id.UUID, p.Before(), p.After()); err != nil {
			return err
		}
		out, err = scanSavedView(tx.QueryRow(ctx,
			selectSavedView+"id = $1", id))
		return err
	})
	return out, savedViewNameError(err)
}

func (s *Store) ArchiveSavedView(ctx context.Context, id ids.SavedViewID) (savedViewRow, error) {
	if err := auth.Require(ctx, "saved_view", principal.ActionDelete); err != nil {
		return savedViewRow{}, err
	}
	owner, err := viewOwner(ctx)
	if err != nil {
		return savedViewRow{}, err
	}
	var out savedViewRow
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = archiveSavedViewTx(ctx, tx, id, owner)
		return err
	})
	return out, err
}

// ownedSavedView reads one of the caller's views, archived or live. Another
// user's view is ErrNotFound.
func ownedSavedView(ctx context.Context, tx pgx.Tx, id ids.SavedViewID, owner ids.UserID) (savedViewRow, error) {
	out, err := scanSavedView(tx.QueryRow(ctx, selectSavedView+"id = $1 AND owner_id = $2", id, owner))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, apperrors.ErrNotFound
	}
	return out, err
}

// archiveSavedViewTx archives one of owner's views. The owner match is the
// row's whole scope, and the row lock makes a retry read the first archive.
func archiveSavedViewTx(ctx context.Context, tx pgx.Tx, id ids.SavedViewID, owner ids.UserID) (savedViewRow, error) {
	current, err := scanSavedView(tx.QueryRow(ctx, selectSavedView+"id = $1 AND owner_id = $2 FOR UPDATE", id, owner))
	if errors.Is(err, pgx.ErrNoRows) {
		return current, apperrors.ErrNotFound
	}
	if err != nil || current.ArchivedAt != nil {
		return current, err
	}
	row := tx.QueryRow(ctx,
		"UPDATE saved_view SET archived_at = now() WHERE id = @id AND owner_id = @owner AND archived_at IS NULL RETURNING "+savedViewColumns,
		pgx.StrictNamedArgs{"id": id, "owner": owner})
	out, err := scanSavedView(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, apperrors.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	_, err = storekit.Audit(ctx, tx, "archive", "saved_view", id.UUID, nil, nil)
	return out, err
}

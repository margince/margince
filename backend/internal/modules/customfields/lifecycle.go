// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package customfields

// Update and Retire are the two catalog-only lifecycle mutations. Neither
// runs DDL, so both stay on the workspace-bound app pool inside
// database.WithTx. Only Create and SetOptions need the schema
// pool's one-transaction owner-ALTER shape (create.go, options.go).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	customfieldsapi "github.com/margince/margince/backend/internal/contracts/customfields"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// lockedField is the FOR UPDATE snapshot that Update, Retire and SetOptions
// decide from. The lock is taken before any decision read, so the snapshot
// cannot go stale under a concurrent writer.
type lockedField struct {
	Object        string
	ColumnName    string
	Type          string
	Status        string
	Label         string
	OptionsRaw    []byte
	ShowInCreate  bool
	Reportable    bool
	ActivityKinds []string
	PipelineIDs   []ids.UUID
	Version       int64
	// The label and each option in further UI languages.
	LabelTranslations  map[string]string
	OptionTranslations map[string]map[string]string
}

// mutable is the status gate on the two catalog mutations a retired field no
// longer accepts: the settings update (Update) and the options edit
// (lockPicklistField). Retirement is terminal, so the settings and options are
// frozen while the row stays fetchable. The gate is not inside lockField
// because Retire needs the retired row to answer a repeat retire unchanged.
func (f lockedField) mutable() error {
	if f.Status == statusRetired {
		return ErrFieldRetired
	}
	return nil
}

// lockField takes FOR UPDATE on one catalog row. The custom_field catalog
// is installation-wide admin config with no owner_id — the object grant is
// the whole authority question (the pipeline precedent), so there is no
// row-scope probe to add. A missing row answers ErrNotFound.
func lockField(ctx context.Context, tx pgx.Tx, id ids.UUID) (lockedField, error) {
	var f lockedField
	err := tx.QueryRow(ctx,
		`SELECT object, column_name, type, status, label, options, show_in_create, reportable, activity_kinds, pipeline_ids, version,
		        label_translations, option_translations
		   FROM custom_field WHERE id = $1 FOR UPDATE`,
		id).Scan(&f.Object, &f.ColumnName, &f.Type, &f.Status, &f.Label, &f.OptionsRaw, &f.ShowInCreate, &f.Reportable,
		&f.ActivityKinds, &f.PipelineIDs, &f.Version, &f.LabelTranslations, &f.OptionTranslations)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedField{}, apperrors.ErrNotFound
	}
	if err != nil {
		return lockedField{}, fmt.Errorf("customfields: locking catalog row: %w", err)
	}
	return f, nil
}

// readField re-reads the full row after a mutation, inside the same
// transaction, so the response carries the trigger-bumped version.
func readField(ctx context.Context, tx pgx.Tx, id ids.UUID) (customfieldsapi.CustomField, error) {
	out, err := scanCustomField(tx.QueryRow(ctx,
		`SELECT `+catalogColumns+` FROM custom_field WHERE id = $1`, id))
	if err != nil {
		return customfieldsapi.CustomField{}, fmt.Errorf("customfields: reading catalog row: %w", err)
	}
	return out, nil
}

// FieldPatch is the merge-PATCH of the settings a live field may change. A nil
// member is left as it is, and an empty ActivityKinds or PipelineIDs means every
// kind or pipeline again.
type FieldPatch struct {
	Label         *string
	ShowInCreate  *bool
	Reportable    *bool
	ActivityKinds *[]string
	PipelineIDs   *[]ids.UUID
	// LabelTranslations and OptionTranslations replace the stored maps when
	// set; nil leaves them as they are.
	LabelTranslations  map[string]string
	OptionTranslations map[string]map[string]string
}

// validate refuses a patch that changes nothing or blanks the label. An empty
// patch answers the same label-required refusal a rename always gave, so a
// client that only ever renames sees no new error.
func (p FieldPatch) validate() error {
	if p.ShowInCreate == nil && p.Label == nil && p.Reportable == nil && p.ActivityKinds == nil && p.PipelineIDs == nil &&
		p.LabelTranslations == nil && p.OptionTranslations == nil {
		return &ValidationError{Errors: []FieldError{{Field: fieldLabel, Code: codeRequired}}}
	}
	if p.Label != nil && strings.TrimSpace(*p.Label) == "" {
		return &ValidationError{Errors: []FieldError{{Field: fieldLabel, Code: codeRequired}}}
	}
	if p.Label != nil {
		return requireLabelWithin(*p.Label)
	}
	return nil
}

// Update changes the catalog label, the create-dialog setting, or both
// (CUSTOM-FIELDS-WIRE-3). Slug, column_name, object and type never move, so
// the physical column identity is stable across rename. A retired field
// refuses (ErrFieldRetired, 409). If-Match is the contract's optional CAS: a
// stale version answers ErrVersionSkew, and without one the held row lock
// still serializes concurrent writers.
func (s *Service) Update(ctx context.Context, id ids.UUID, patch FieldPatch, ifVersion *int64) (customfieldsapi.CustomField, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionUpdate); err != nil {
		return customfieldsapi.CustomField{}, err
	}
	if err := patch.validate(); err != nil {
		return customfieldsapi.CustomField{}, err
	}

	var out customfieldsapi.CustomField
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := lockField(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := f.mutable(); err != nil {
			return err
		}
		if ifVersion != nil && *ifVersion != f.Version {
			return apperrors.ErrVersionSkew
		}
		next, err := patch.apply(ctx, tx, id, f)
		if err != nil {
			return err
		}
		before, after := patch.auditDiff(f, next)
		if moved, _ := storekit.ChangedColumns(before, after); len(moved) == 0 {
			out, err = readField(ctx, tx, id)
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE custom_field SET label = $1, show_in_create = $2, reportable = $3, activity_kinds = $4,
			        pipeline_ids = $5, label_translations = $6, option_translations = $7 WHERE id = $8`,
			next.Label, next.ShowInCreate, next.Reportable, storedKinds(next.ActivityKinds), next.PipelineIDs,
			next.LabelTranslations, next.OptionTranslations, id); err != nil {
			return fmt.Errorf("customfields: updating settings: %w", err)
		}
		forgetActiveColumns(tx, f.Object)
		if out, err = readField(ctx, tx, id); err != nil {
			return err
		}
		if _, err := storekit.Audit(ctx, tx, "update", rbacObject, id, before, after); err != nil {
			return fmt.Errorf("customfields: audit write: %w", err)
		}
		return nil
	})
	if err != nil {
		return customfieldsapi.CustomField{}, err
	}
	return out, nil
}

// apply answers the locked row as the patch leaves it, refusing a setting the
// field cannot take. A label change takes the schema lock first, so the label
// collision check cannot race a create.
func (p FieldPatch) apply(ctx context.Context, tx pgx.Tx, id ids.UUID, f lockedField) (lockedField, error) {
	next := f
	if p.Label != nil {
		next.Label = *p.Label
		if err := serializeSchemaChange(ctx, tx, f.Object); err != nil {
			return lockedField{}, err
		}
		if err := refuseTakenLabel(ctx, tx, f.Object, id, next.Label); err != nil {
			return lockedField{}, err
		}
	}
	if p.ShowInCreate != nil {
		next.ShowInCreate = *p.ShowInCreate
	}
	if p.Reportable != nil {
		if *p.Reportable && !reportable(f) {
			return lockedField{}, &ValidationError{Errors: []FieldError{{Field: fieldReport, Code: codeUnsupportedType}}}
		}
		next.Reportable = *p.Reportable
	}
	if p.ActivityKinds != nil {
		if errs := checkActivityKinds(f.Object, *p.ActivityKinds); len(errs) > 0 {
			return lockedField{}, &ValidationError{Errors: errs}
		}
		next.ActivityKinds = storedKinds(*p.ActivityKinds)
	}
	if p.PipelineIDs != nil {
		if errs := checkPipelineScope(f.Object, *p.PipelineIDs); len(errs) > 0 {
			return lockedField{}, &ValidationError{Errors: errs}
		}
		next.PipelineIDs = storedPipelines(*p.PipelineIDs)
		added := slices.DeleteFunc(slices.Clone(next.PipelineIDs), func(id ids.UUID) bool { return slices.Contains(f.PipelineIDs, id) })
		if err := livePipelines(ctx, tx, added); err != nil {
			return lockedField{}, err
		}
	}
	return p.applyTranslations(f, next)
}

// applyTranslations answers the row with the patch's label and option names
// in further languages, refusing a language or option the field cannot take.
func (p FieldPatch) applyTranslations(f, next lockedField) (lockedField, error) {
	if p.LabelTranslations != nil {
		label, err := labeltranslation.Normalize(fieldLabelTranslations, p.LabelTranslations)
		if err != nil {
			return lockedField{}, err
		}
		next.LabelTranslations = label
	}
	if p.OptionTranslations != nil {
		options, err := unmarshalOptions(f.OptionsRaw)
		if err != nil {
			return lockedField{}, err
		}
		named, err := labeltranslation.NormalizeOptions(fieldOptionTranslations, p.OptionTranslations, options)
		if err != nil {
			return lockedField{}, err
		}
		next.OptionTranslations = named
	}
	return next, nil
}

// auditDiff names only the settings the patch carried, so the trail of a
// rename does not claim the create-dialog setting moved, and the other way.
func (p FieldPatch) auditDiff(was, now lockedField) (before, after map[string]any) {
	before, after = map[string]any{}, map[string]any{}
	if p.Label != nil {
		before[fieldLabel], after[fieldLabel] = was.Label, now.Label
	}
	if p.ShowInCreate != nil {
		before[fieldShow], after[fieldShow] = was.ShowInCreate, now.ShowInCreate
	}
	if p.Reportable != nil {
		before[fieldReport], after[fieldReport] = was.Reportable, now.Reportable
	}
	if p.ActivityKinds != nil {
		before[fieldKinds], after[fieldKinds] = was.ActivityKinds, now.ActivityKinds
	}
	if p.PipelineIDs != nil {
		before[fieldPipelines], after[fieldPipelines] = was.PipelineIDs, now.PipelineIDs
	}
	if p.LabelTranslations != nil {
		before[fieldLabelTranslations], after[fieldLabelTranslations] = was.LabelTranslations, now.LabelTranslations
	}
	if p.OptionTranslations != nil {
		before[fieldOptionTranslations], after[fieldOptionTranslations] = was.OptionTranslations, now.OptionTranslations
	}
	return before, after
}

// reportable is the fields a report can group by: a deal's, and a company's,
// which deal reports reach through the deal's company. The migration CHECK
// custom_field_reportable_type_check states the same rule. One value per record
// keeps a total from counting a record twice, which rules out a multiselect.
func reportable(f lockedField) bool {
	return (f.Object == string(datasource.EntityDeal) || f.Object == string(datasource.EntityCompany)) &&
		(f.Type == TypePicklist || f.Type == TypeBoolean || (f.Object == string(datasource.EntityDeal) && f.Type == TypeRecord))
}

// Retire flips status to retired (CUSTOM-FIELDS-WIRE-4/AC-13): the field
// disappears from record payloads and the sort/filter vocabulary while
// the physical column and every value in it are preserved — never a
// DROP, and archived_at stays null (retire is a status flip on a
// still-fetchable row, not an archive). Retiring an already-retired
// field is a no-op that returns the row unchanged: nothing changed, so
// nothing is written to the audit trail.
func (s *Service) Retire(ctx context.Context, id ids.UUID) (customfieldsapi.CustomField, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionUpdate); err != nil {
		return customfieldsapi.CustomField{}, err
	}

	var out customfieldsapi.CustomField
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := lockField(ctx, tx, id)
		if err != nil {
			return err
		}
		if f.Status == statusRetired {
			out, err = readField(ctx, tx, id)
			return err
		}
		// A retired field leaves reports, so it stops claiming to be in them.
		if _, err := tx.Exec(ctx,
			`UPDATE custom_field SET status = $1, reportable = false WHERE id = $2`, statusRetired, id); err != nil {
			return fmt.Errorf("customfields: updating status: %w", err)
		}
		forgetActiveColumns(tx, f.Object)
		if out, err = readField(ctx, tx, id); err != nil {
			return err
		}
		before, after := map[string]any{fieldStatus: f.Status}, map[string]any{fieldStatus: statusRetired}
		if f.Reportable {
			before[fieldReport], after[fieldReport] = true, false
		}
		if _, err := storekit.Audit(ctx, tx, "update", rbacObject, id, before, after); err != nil {
			return fmt.Errorf("customfields: audit write: %w", err)
		}
		return nil
	})
	if err != nil {
		return customfieldsapi.CustomField{}, err
	}
	return out, nil
}

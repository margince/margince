// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The company-360 read side of the evidence sidecars: the confirmed facts
// (company_fact) and profile fields (company_profile_field) an
// company carries, row-scoped and evidence-or-omit. Values are staged
// and accepted through the deep-read/enrich pipeline; these reads only
// surface what a human already confirmed. A company with none answers [] —
// an empty picture is honest, never an error.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ensureCompanyReadable gates a row-scoped company sub-resource read: the row-scope
// clause plus an existence probe, so a non-existent or foreign company is
// existence-hidden (404) exactly like GetCompany — never a misleading
// empty list. EnsureVisible alone skips the existence check when the
// caller's row-scope is unrestricted (its clause is empty).
func ensureCompanyReadable(ctx context.Context, tx pgx.Tx, id ids.CompanyID) error {
	if err := auth.EnsureVisible(ctx, tx, "company", id.UUID); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM company WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("probe company existence: %w", err)
	}
	if !exists {
		return apperrors.ErrNotFound
	}
	return nil
}

// ListCompanyFacts returns the company's confirmed facts, ordered for a
// stable grouped render (category, then field, then the per-value key).
func (s *Store) ListCompanyFacts(ctx context.Context, id ids.CompanyID) ([]companiesapi.CompanyFact, error) {
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []companiesapi.CompanyFact
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = readCompanyFactsTx(ctx, tx, id)
		return err
	})
	return out, err
}

func readCompanyFactsTx(ctx context.Context, tx pgx.Tx, id ids.CompanyID) ([]companiesapi.CompanyFact, error) {
	var out []companiesapi.CompanyFact
	if err := ensureCompanyReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id, category, field, value, value_key, source, captured_by,
		       evidence_snippet, source_url, confidence, retrieved_at,
		       verified_at, verified_by, updated_at, version
		  FROM company_fact
		 WHERE company_id = $1
		 ORDER BY category, field, value_key, value`,
		id)
	if err != nil {
		return nil, fmt.Errorf("list company facts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			fact                    companiesapi.CompanyFact
			factID                  ids.UUID
			category, field, source string
		)
		if err := rows.Scan(&factID, &category, &field, &fact.Value, &fact.ValueKey,
			&source, &fact.CapturedBy, &fact.EvidenceSnippet, &fact.SourceUrl,
			&fact.Confidence, &fact.RetrievedAt,
			&fact.VerifiedAt, &fact.VerifiedBy, &fact.UpdatedAt,
			&fact.Version); err != nil {
			return nil, fmt.Errorf("scan company fact: %w", err)
		}
		// The row's own id, so a brief sentence written from this fact can
		// cite something the reader can open.
		id := openapi_types.UUID(factID)
		fact.Id = &id
		fact.Category = companiesapi.CompanyFactCategory(category)
		fact.Field = companiesapi.CompanyFactField(field)
		fact.Source = companiesapi.CompanyFactSource(source)
		// Evaluate current rules on read so stored facts do not retain
		// an outdated verdict.
		if reason := factSuspectReason(fact.Field, fact.Value); reason != "" {
			suspect := companiesapi.CompanyFactSuspectReason(reason)
			fact.SuspectReason = &suspect
		}
		out = append(out, fact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate company facts: %w", err)
	}
	return out, nil
}

// ListCompanyProfileFields reads a company's profile fields, once the caller may see the company.
func (s *Store) ListCompanyProfileFields(ctx context.Context, id ids.CompanyID) ([]companiesapi.CompanyProfileField, error) {
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []companiesapi.CompanyProfileField
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = readCompanyProfileFieldsTx(ctx, tx, id)
		return err
	})
	return out, err
}

func readCompanyProfileFieldsTx(ctx context.Context, tx pgx.Tx, id ids.CompanyID) ([]companiesapi.CompanyProfileField, error) {
	var out []companiesapi.CompanyProfileField
	if err := ensureCompanyReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	args := []any{id}
	citation, err := profileFieldCitationSQL(ctx, func(v any) int { args = append(args, v); return len(args) })
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT f.id, f.field, f.value, f.source, f.captured_by,
		       f.evidence_snippet, f.source_url, f.confidence, f.retrieved_at,
		       f.verified_at, f.verified_by, f.updated_at, f.version, `+citation+`
		  FROM company_profile_field f
		  LEFT JOIN activity cited ON cited.id = f.source_activity_id
		 WHERE f.company_id = $1
		 ORDER BY f.field`,
		args...)
	if err != nil {
		return nil, fmt.Errorf("list company profile fields: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			pf            companiesapi.CompanyProfileField
			rowID         ids.UUID
			field, source string
		)
		if err := rows.Scan(&rowID, &field, &pf.Value, &source, &pf.CapturedBy,
			&pf.EvidenceSnippet, &pf.SourceUrl, &pf.Confidence,
			&pf.RetrievedAt, &pf.VerifiedAt, &pf.VerifiedBy,
			&pf.UpdatedAt, &pf.Version, &pf.SourceActivityId, &pf.SourceOccurredAt, &pf.SourceOccurredPrecision); err != nil {
			return nil, fmt.Errorf("scan company profile field: %w", err)
		}
		// The row's own identity, so a dossier sentence written from this
		// field can cite something the reader can open.
		wireID := openapi_types.UUID(rowID)
		pf.Id = &wireID
		pf.Field = companiesapi.CompanyProfileFieldField(field)
		pf.Source = companiesapi.CompanyProfileFieldSource(source)
		out = append(out, pf)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate company profile fields: %w", err)
	}
	return out, nil
}

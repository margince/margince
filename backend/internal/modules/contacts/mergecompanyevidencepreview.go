// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"

	"github.com/jackc/pgx/v5"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// MergeCompanyFact pairs source evidence with any fact already held by the survivor.
type MergeCompanyFact struct {
	Source companiesapi.CompanyFact
	Target *companiesapi.CompanyFact
}

// MergeCompanyProfile pairs source profile evidence with any value already held by the survivor.
type MergeCompanyProfile struct {
	Source companiesapi.CompanyProfileField
	Target *companiesapi.CompanyProfileField
}

func previewCompanyMergeEvidence(ctx context.Context, tx pgx.Tx, source, target ids.UUID, out *MergeSurvivorship) error {
	from, to := ids.From[ids.CompanyKind](source), ids.From[ids.CompanyKind](target)
	if err := previewCompanyMergeFacts(ctx, tx, from, to, out); err != nil {
		return err
	}
	if err := previewCompanyMergeProfiles(ctx, tx, from, to, out); err != nil {
		return err
	}
	if err := previewFieldsVisible(ctx, companyEntity, "relationship_types"); err != nil {
		return err
	}
	types, err := readLiveRelationshipTypes(ctx, tx, from)
	if err != nil {
		return err
	}
	out.CompanyRelationshipTypes = types
	out.CompanySingletons, err = previewCompanySingletons(ctx, tx, source, target)
	return err
}

func previewCompanyMergeFacts(ctx context.Context, tx pgx.Tx, from, to ids.CompanyID, out *MergeSurvivorship) error {
	sourceFacts, err := readCompanyFactsTx(ctx, tx, from)
	if err != nil {
		return err
	}
	targetFacts, err := readCompanyFactsTx(ctx, tx, to)
	if err != nil {
		return err
	}
	if len(sourceFacts) > 500 {
		return apperrors.ErrInvalidArgument
	}
	type factKey struct {
		category companiesapi.CompanyFactCategory
		field    companiesapi.CompanyFactField
		value    string
	}
	kept := map[factKey]companiesapi.CompanyFact{}
	for _, fact := range targetFacts {
		kept[factKey{fact.Category, fact.Field, fact.ValueKey}] = fact
	}
	for _, fact := range sourceFacts {
		if err := previewFieldsVisible(ctx, companyEntity, string(fact.Field)); err != nil {
			return err
		}
		carried := MergeCompanyFact{Source: fact}
		if survivor, found := kept[factKey{fact.Category, fact.Field, fact.ValueKey}]; found {
			carried.Target = &survivor
		}
		out.CompanyFacts = append(out.CompanyFacts, carried)
	}
	return nil
}

func previewCompanyMergeProfiles(ctx context.Context, tx pgx.Tx, from, to ids.CompanyID, out *MergeSurvivorship) error {
	sourceProfile, err := readCompanyProfileFieldsTx(ctx, tx, from)
	if err != nil {
		return err
	}
	targetProfile, err := readCompanyProfileFieldsTx(ctx, tx, to)
	if err != nil {
		return err
	}
	if len(sourceProfile) > 500 {
		return apperrors.ErrInvalidArgument
	}
	profiles := map[companiesapi.CompanyProfileFieldField]companiesapi.CompanyProfileField{}
	for _, field := range targetProfile {
		profiles[field.Field] = field
	}
	for _, field := range sourceProfile {
		if err := previewFieldsVisible(ctx, companyEntity, string(field.Field)); err != nil {
			return err
		}
		carried := MergeCompanyProfile{Source: field}
		if survivor, found := profiles[field.Field]; found {
			carried.Target = &survivor
		}
		out.CompanyProfiles = append(out.CompanyProfiles, carried)
	}
	return nil
}

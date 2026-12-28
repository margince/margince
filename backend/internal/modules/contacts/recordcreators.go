// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Who created a contact or company, stamped only where a row leaves the store.
// A before-image reads the bare row, so an update pays for one creator read.

import (
	"context"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auditattribution"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

func readContact(ctx context.Context, tx pgx.Tx, id ids.ContactID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (commonapi.Contact, error) {
	out, err := readContactProjection(ctx, tx, id, archived, active, true)
	if err != nil {
		return commonapi.Contact{}, err
	}
	if out.AcquisitionRequest, err = liveAcquisitionRequest(ctx, tx, id); err != nil {
		return commonapi.Contact{}, err
	}
	return withContactCreator(ctx, tx, out)
}

func readCompany(ctx context.Context, tx pgx.Tx, id ids.CompanyID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (companiesapi.Company, error) {
	out, err := readCompanyRow(ctx, tx, id, archived, active)
	if err != nil {
		return companiesapi.Company{}, err
	}
	return withCompanyCreator(ctx, tx, out)
}

func withContactCreator(ctx context.Context, tx pgx.Tx, contact commonapi.Contact) (commonapi.Contact, error) {
	one := []commonapi.Contact{contact}
	if err := attachContactCreators(ctx, tx, one); err != nil {
		return commonapi.Contact{}, err
	}
	return one[0], nil
}

func withCompanyCreator(ctx context.Context, tx pgx.Tx, company companiesapi.Company) (companiesapi.Company, error) {
	one := []companiesapi.Company{company}
	if err := attachCompanyCreators(ctx, tx, one); err != nil {
		return companiesapi.Company{}, err
	}
	return one[0], nil
}

func attachContactCreators(ctx context.Context, tx pgx.Tx, contacts []commonapi.Contact) error {
	return auditattribution.StampCreators(ctx, tx, contactEntity, contacts,
		func(p commonapi.Contact) ids.UUID { return ids.UUID(p.Id) },
		auditattribution.NoneWithheld[commonapi.Contact],
		func(p *commonapi.Contact, who *commonapi.PrincipalAttribution) { p.CreatedBy = who })
}

// attachCompanyCreators withholds nothing, because a row the reader may not
// see never reaches a page.
func attachCompanyCreators(ctx context.Context, tx pgx.Tx, companies []companiesapi.Company) error {
	return auditattribution.StampCreators(ctx, tx, companyEntity, companies,
		func(o companiesapi.Company) ids.UUID { return ids.UUID(o.Id) },
		auditattribution.NoneWithheld[companiesapi.Company],
		func(o *companiesapi.Company, who *commonapi.PrincipalAttribution) { o.CreatedBy = who })
}

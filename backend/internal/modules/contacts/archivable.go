// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// lockThenEnsureArchivable locks the record before it reads who may archive
// it. So an owner change that commits meanwhile is read rather than raced, and
// the archive runs on the authority the row holds when written. It answers
// true for a record archived already, which a second archive leaves alone. A
// retry that waited on the lock reads the first archive's commit.
func lockThenEnsureArchivable(ctx context.Context, tx pgx.Tx, table string, rule auth.ArchiveRule, id ids.UUID) (bool, error) {
	if err := lockArchivedRow(ctx, tx, table, id); err != nil {
		return false, err
	}
	if archived, err := auth.ArchivedAlready(ctx, tx, table, id); err != nil || archived {
		return archived, err
	}
	if err := auth.EnsureWritable(ctx, tx, table, id); err != nil {
		return false, err
	}
	return false, auth.EnsureArchivable(ctx, tx, rule, id)
}

// Lists, record reads and mutation echoes show the same write and archive actions.
func stampCompanyCapabilities(ctx context.Context, tx pgx.Tx, companies []companiesapi.Company) error {
	if _, err := auth.StampRecordAffordances(ctx, tx, auth.CompanyArchive, companies,
		func(o companiesapi.Company) ids.UUID { return ids.UUID(o.Id) },
		func(o *companiesapi.Company, may bool) { o.Writable = &may },
		func(o *companiesapi.Company, may bool) { o.Archivable = &may }, func(row *companiesapi.Company, reason *string) { row.WriteRefusal = reason }); err != nil {
		return err
	}
	for i := range companies {
		if companies[i].Archivable == nil || !*companies[i].Archivable {
			continue
		}
		err := companyArchiveAllowed(ctx, tx, ids.From[ids.CompanyKind](ids.UUID(companies[i].Id)))
		if companyArchiveRefusal(err) {
			companies[i].Archivable = new(false)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// lockArchivedRow takes the row lock the archive's patch takes, named per
// table so the write's owner is plain to read.
func lockArchivedRow(ctx context.Context, tx pgx.Tx, table string, id ids.UUID) error {
	var err error
	switch table {
	case contactEntity:
		_, err = storekit.LockRow(ctx, tx, contactEntity, id, storekit.IncludeArchived)
	case companyEntity:
		_, err = storekit.LockRow(ctx, tx, companyEntity, id, storekit.IncludeArchived)
	default:
		err = fmt.Errorf("contacts: no archive lock for table %q", table)
	}
	return err
}

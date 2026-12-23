// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/employmentrepair"
	"github.com/margince/margince/backend/internal/platform/datatask"
)

func contactEmployersDataTask(pool *pgxpool.Pool) datatask.Task {
	return employmentrepair.ContactEmployers(newContactsStore(InstallationDB(pool)), dedupeScanRequiredMigration)
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func sentPartySettlement(pool *pgxpool.Pool) func(context.Context, ids.UUID) error {
	return deliverySink(pool).store.SettlePartyAdmission
}

func deliverySink(pool *pgxpool.Pool, opts ...comms.StoreOption) commsBounceSink {
	db := InstallationDB(pool)
	tasks := activities.NewStore(db).WithTieEnqueue(enqueueTaskComparison)
	settle := comms.WithPartySettlement(func(ctx context.Context, tx pgx.Tx, message ids.ActivityID) error {
		_, err := tasks.CompleteContactTasksAnsweredByTx(principal.SystemActing(ctx, "system:task-completion"), tx, message)
		return err
	})
	return commsBounceSink{tasks: tasks, clock: time.Now, store: comms.NewStore(db, time.Now, tasks, append(opts, settle)...)}
}

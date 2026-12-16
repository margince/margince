// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/mailshare"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// mailShareHandlers is the HTTP door onto a colleague's request that a holder
// share a withheld email.
type mailShareHandlers struct {
	mailshare.Handlers
}

// mailShareSharer is the share a holder's approval performs. It is the thread
// decision of Share with the company, run as the holder or as the stand-in.
type mailShareSharer struct{ setter *ThreadAudienceSetter }

func shareThreadWith(pool *pgxpool.Pool, queues *storeQueues) mailShareSharer {
	return mailShareSharer{setter: threadAudienceSetterWith(pool, queues)}
}

func (m mailShareSharer) ShareInTx(ctx context.Context, tx pgx.Tx, threadKey string, seat ids.UUID) (bool, error) {
	outcome, _, err := m.setter.DecideForInTx(ctx, tx, threadKey, true, seat)
	return outcome.Shared, err
}

func (m mailShareSharer) Release(ctx context.Context, threadKey string) {
	m.setter.ReleaseThread(ctx, threadKey)
}

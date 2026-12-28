// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/network"
	"github.com/margince/margince/backend/internal/compose/webformlead"
	"github.com/margince/margince/backend/internal/modules/webforms"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// websiteAnnouncer binds the website post's notices to each colleague's own
// authority and to the mail queue.
func websiteAnnouncer(db *database.DB) *webformlead.Announcer {
	seat := func(ctx context.Context, user ids.UUID) (context.Context, bool, error) {
		return seatContext(ctx, IdentityService(db.Pool()), user)
	}
	named := func(ctx context.Context, tx pgx.Tx, user ids.UUID) (string, error) {
		names, err := network.UserNames(ctx, tx, []ids.UUID{user})
		return names[user], err
	}
	local := func(ctx context.Context, at time.Time) time.Time { return recipientDeadline(ctx, db.Pool(), at) }
	return webformlead.NewAnnouncer(db, webforms.NewStore(db, slog.Default()).WithClaimRule(mayClaimLeadsTx), seat, named, stageNoticeMailTx, local)
}

// mayClaimLeadsTx asks a colleague's own role what the claim itself will ask,
// and whether they may read the post that the notice is about.
func mayClaimLeadsTx(ctx context.Context, tx pgx.Tx, user ids.UUID) (bool, error) {
	member, eligible, err := workPrincipalTx(ctx, tx, user)
	if err != nil || !eligible {
		return false, err
	}
	return auth.MayClaimLeads(ctx, member), nil
}

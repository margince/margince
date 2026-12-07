// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// Viewers is chatlinks.Viewers under the composition's RBAC vocabulary.
func Viewers(rbac identity.RbacObjects) chatlinks.Viewers {
	return func(ctx context.Context, tx pgx.Tx, kind string, id ids.UUID, only []ids.UUID) ([]chatlinks.Viewer, error) {
		return linkViewers(ctx, tx, rbac, kind, id, only)
	}
}

// linkViewers judges each live human member, or each member named by only, by
// the record page's read admission (auth.AdmitReaders) under that member's live
// grants. Members are read once and judged in batches of a hundred, so a large
// team costs a few statements, not one per member.
func linkViewers(
	ctx context.Context, tx pgx.Tx, rbac identity.RbacObjects, kind string, id ids.UUID, only []ids.UUID,
) ([]chatlinks.Viewer, error) {
	rows, err := tx.Query(ctx, `SELECT u.id, u.email FROM app_user u
		WHERE `+workforce.LiveMemberSQL("u")+` AND NOT u.is_agent
		AND (coalesce(cardinality($1::uuid[]), 0) = 0 OR u.id = ANY($1)) ORDER BY u.id`, only)
	if err != nil {
		return nil, fmt.Errorf("chat links: reading the members: %w", err)
	}
	members, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (chatlinks.Viewer, error) {
		var v chatlinks.Viewer
		return v, row.Scan(&v.ID, &v.Email)
	})
	if err != nil {
		return nil, fmt.Errorf("chat links: reading the members: %w", err)
	}
	memberIDs := make([]ids.UUID, len(members))
	for i, m := range members {
		memberIDs[i] = m.ID
	}
	principals, err := identity.MemberPrincipalsTx(ctx, tx, rbac, memberIDs)
	if err != nil {
		return nil, err
	}
	var judged []chatlinks.Viewer
	var ps []principal.Principal
	for _, m := range members {
		if p, live := principals[m.ID]; live {
			judged, ps = append(judged, m), append(ps, p)
		}
	}
	refusals, err := auth.AdmitReaders(ctx, tx, kind, id, ps)
	if err != nil {
		return nil, err
	}
	var out []chatlinks.Viewer
	for i, refusal := range refusals {
		admitted, err := auth.Admitted(refusal)
		if err != nil {
			return nil, err
		}
		if admitted {
			out = append(out, judged[i])
		}
	}
	return out, nil
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/contactaddress"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// OutsideAddressees answers, per activity, whether it names someone who is not
// ours and is not only copied. colleague is the predicate ReplyAddresseeFor
// takes: own-domain addresses are ours by domain, participants with a seat by seat.
//
// A participant counts by the address that corresponded, else by their
// contact's reachable address. An address with no contact, such as a role
// mailbox, counts like any other. A contact this caller cannot read has none.
func (s *Store) OutsideAddressees(ctx context.Context, sources []ids.UUID, colleague func(address string) bool) (map[ids.UUID]bool, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{sources}
	scope, err := auth.ScopeClauseFor(ctx, "contact", "p", func(v any) int {
		args = append(args, v)
		return len(args)
	})
	if err != nil {
		return nil, err
	}
	readable := scope
	if readable == "" {
		readable = sqlTrue
	}
	outside := make(map[ids.UUID]bool, len(sources))
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT ap.activity_id, coalesce(ap.address, (
			       SELECT e.email FROM contact_email e
			        WHERE e.contact_id = ap.contact_id AND e.archived_at IS NULL
			          AND EXISTS (SELECT 1 FROM contact p
			                       WHERE p.id = ap.contact_id AND p.archived_at IS NULL AND (`+readable+`))`+contactaddress.ReachableOrder+` LIMIT 1), '')
			  FROM activity_participant ap
			  JOIN activity a ON a.id = ap.activity_id
			 WHERE ap.activity_id = ANY($1)
			   AND ap.user_id IS NULL
			   AND ap.role <> 'cc'
			   AND `+auth.ParticipantStandsSQL("ap", "a"), args...)
		if err != nil {
			return fmt.Errorf("activities: reading who a promise's source names: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var activity ids.UUID
			var address string
			if err := rows.Scan(&activity, &address); err != nil {
				return fmt.Errorf("activities: reading who a promise's source names: %w", err)
			}
			if strings.TrimSpace(address) != "" && (colleague == nil || !colleague(address)) {
				outside[activity] = true
			}
		}
		return rows.Err()
	})
	return outside, err
}

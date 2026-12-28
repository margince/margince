// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// handOver is the change that gave a record the owner it has, or took its last
// one off. A nil by is the product's own act, whose post Tell announces.
type handOver struct {
	by ids.UUID
	at time.Time
	// merged says another record was merged into this one since. Its posts came
	// along, and nobody was given those.
	merged bool
}

// lastHandOver reads the last change of a record's owner off its history. It is
// empty when that change names another owner than the record has, as after an
// import.
func (a *Announcer) lastHandOver(ctx context.Context, target notices.Target, owner *ids.UUID) (handOver, error) {
	var out handOver
	err := a.db.Tx(ctx, func(tx pgx.Tx) error {
		var actorType, actor string
		var onBehalfOf *ids.UUID
		var to *ids.UUID
		var last handOver
		err := tx.QueryRow(ctx, `
			SELECT given.actor_type, given.actor_id, given.on_behalf_of, (given.after->>'owner_id')::uuid, given.occurred_at,
			       EXISTS (SELECT 1 FROM audit_log merged WHERE merged.entity_type = $1 AND merged.entity_id = $2
			                  AND merged.action = 'merge' AND merged.occurred_at >= given.occurred_at)
			  FROM audit_log given
			 WHERE given.entity_type = $1 AND given.entity_id = $2 AND given.after ? 'owner_id'
			   AND given.after->>'owner_id' IS DISTINCT FROM given.before->>'owner_id'
			 ORDER BY given.occurred_at DESC, given.id DESC LIMIT 1`, target.Type, target.ID).
			Scan(&actorType, &actor, &onBehalfOf, &to, &last.at, &last.merged)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("website lead: reading the last change of its owner: %w", err)
		}
		if sameSeat(to, owner) {
			out = last
			out.by = humanBehind(actorType, actor, onBehalfOf)
		}
		return nil
	})
	return out, err
}

// humanBehind is the colleague whose act a change was, or nil for the product's
// own. An automation acts for whoever set it up, who did nothing now.
func humanBehind(actorType, actor string, onBehalfOf *ids.UUID) ids.UUID {
	if actorType == string(principal.PrincipalSystem) {
		return ids.Nil
	}
	if onBehalfOf != nil {
		return *onBehalfOf
	}
	text, human := strings.CutPrefix(actor, principal.HumanIDPrefix)
	id, err := ids.Parse(text)
	if !human || err != nil {
		return ids.Nil
	}
	return id
}

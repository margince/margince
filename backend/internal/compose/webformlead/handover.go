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

// handOver is the change that gave a record the owner it has. A nil by is the
// product's own act, whose post Tell announces.
type handOver struct {
	by ids.UUID
	at time.Time
}

// lastHandOver reads who gave a record to the owner it has now, off its
// history. It is empty when the last change there names another owner, as after
// an import.
func (a *Announcer) lastHandOver(ctx context.Context, target notices.Target, owner ids.UUID) (handOver, error) {
	var out handOver
	err := a.db.Tx(ctx, func(tx pgx.Tx) error {
		var actorType, actor string
		var onBehalfOf *ids.UUID
		var to *string
		var at time.Time
		err := tx.QueryRow(ctx, `
			SELECT actor_type, actor_id, on_behalf_of, after->>'owner_id', occurred_at FROM audit_log
			 WHERE entity_type = $1 AND entity_id = $2 AND after ? 'owner_id'
			   AND after->>'owner_id' IS DISTINCT FROM before->>'owner_id'
			 ORDER BY occurred_at DESC, id DESC LIMIT 1`, target.Type, target.ID).Scan(&actorType, &actor, &onBehalfOf, &to, &at)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("website lead: reading who gave the record to its owner: %w", err)
		}
		if to != nil && *to == owner.String() {
			out = handOver{by: humanBehind(actorType, actor, onBehalfOf), at: at}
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

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The colleague who stands in for a departed member's held business mail.
// Capture and platform/auth own the read and the decision. This file owns the
// column that names the stand-in, with its audit row and event.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// userAuditKeyMailStandIn is the audit image key of the stand-in column.
const userAuditKeyMailStandIn = "mail_standin_user_id"

// NameMailStandInTx makes receiver the stand-in for a deactivated member's held
// mail, and passes on every mail stand-in role the member holds themselves. An
// active or removed member changes nothing. Each row it moves is audited and
// published as user.updated, and a row already naming receiver writes nothing.
func NameMailStandInTx(ctx context.Context, tx pgx.Tx, member, receiver ids.UserID) error {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return errors.New("identity: naming a mail stand-in needs an actor")
	}
	rows, err := tx.Query(ctx, `
		WITH target AS (
		  SELECT u.id, u.mail_standin_user_id AS previous FROM app_user u
		   WHERE u.removed_at IS NULL AND u.status = 'deactivated'
		     AND u.id <> $2 AND (u.id = $1 OR u.mail_standin_user_id = $1)
		   FOR UPDATE)
		UPDATE app_user u SET mail_standin_user_id = $2
		  FROM target WHERE u.id = target.id AND target.previous IS DISTINCT FROM $2
		RETURNING u.id, target.previous`, member.UUID, receiver.UUID)
	if err != nil {
		return fmt.Errorf("identity: naming the mail stand-in: %w", err)
	}
	type change struct{ user, before *ids.UUID }
	var changed []change
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.user, &c.before); err != nil {
			rows.Close()
			return fmt.Errorf("identity: naming the mail stand-in: %w", err)
		}
		changed = append(changed, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("identity: naming the mail stand-in: %w", err)
	}
	for _, c := range changed {
		if err := recordMailStandIn(ctx, tx, *c.user, c.before, &receiver.UUID, actor.UserID); err != nil {
			return err
		}
	}
	return nil
}

// recordMailStandIn writes the audit row and the user.updated event of one
// change of a member's mail stand-in.
func recordMailStandIn(ctx context.Context, tx pgx.Tx, member ids.UUID, before, after *ids.UUID, by ids.UUID) error {
	auditID, err := storekit.Audit(ctx, tx, "update", "user", member,
		map[string]any{userAuditKeyMailStandIn: before}, map[string]any{userAuditKeyMailStandIn: after})
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, auditID, member, eventsapi.PublicEventUserUpdated{
		UserId: openapi_types.UUID(member), By: openapi_types.UUID(by),
	})
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// refuseUnassignableGroupRolesTx holds the group-role map to the ceiling every
// other role grant carries. Mapping a group onto a role hands that role out at
// the next sign-in. So a writer may add a mapping only for a role they could
// assign themselves. Entries already stored may be kept or removed.
func (s *InstallationSettingsStore) refuseUnassignableGroupRolesTx(ctx context.Context, tx pgx.Tx, next *map[string]string) error {
	if next == nil || auth.AdminGranted(ctx) {
		return nil
	}
	// First in the transaction, so no role widens between this check and the write.
	if err := lockAuthorization(ctx, tx); err != nil {
		return err
	}
	stored, err := config.StoredValTx(s.asInstallation(ctx), tx, s.config, OidcGroupRoleMap)
	if err != nil {
		return fmt.Errorf("identity: reading the group-role grant map: %w", err)
	}
	writer, _ := principal.Actor(ctx)
	actor := Identity{Roles: writer.Permissions.RoleKeys, Permissions: writer.Permissions}
	for _, team := range writer.TeamIDs {
		actor.Teams = append(actor.Teams, ids.From[ids.TeamKind](team))
	}
	for group, roleKey := range *next {
		// An unknown role is the setting validator's refusal to make.
		if stored[group] == roleKey || !isSystemRoleKey(roleKey) {
			continue
		}
		// Asked before the role is read, so a writer without the sign-in policy
		// grant learns nothing about which roles exist.
		if err := auth.Require(ctx, authenticationPolicyObject, principal.ActionUpdate); err != nil {
			return err
		}
		if _, err := roleForAssignment(ctx, tx, actor, roleKey, nil); err != nil {
			return err
		}
	}
	return nil
}

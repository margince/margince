// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// GrantRole assigns a shipped role to a seeded user.
func (e *Fixture) GrantRole(t *testing.T, user ids.UUID, roleKey string) {
	t.Helper()
	GrantSystemRole(e.Admin(), t, e.Pool, user, roleKey)
}

// GrantRoleToEach is GrantRole for several seats.
func (e *Fixture) GrantRoleToEach(t *testing.T, roleKey string, users ...ids.UUID) {
	t.Helper()
	for _, user := range users {
		e.GrantRole(t, user, roleKey)
	}
}

// MoveToRole replaces every role a seat holds with one shipped role.
func (e *Fixture) MoveToRole(t *testing.T, user ids.UUID, roleKey string) {
	t.Helper()
	e.WsExec(t, `DELETE FROM role_assignment WHERE user_id = $1`, user)
	e.GrantRole(t, user, roleKey)
}

// GrantSystemRole fails when a fixture names a role the installation does not ship.
func GrantSystemRole(admin context.Context, t *testing.T, pool *pgxpool.Pool, user ids.UUID, roleKey string) {
	t.Helper()
	if !TryGrantSystemRole(admin, t, pool, user, roleKey) {
		t.Fatalf("no shipped role is called %q, so %s was granted nothing and every authority "+
			"check below would refuse them — which is what this call exists to prevent", roleKey, user)
	}
}

// TryGrantSystemRole lets tests check a refusal without stopping the test.
func TryGrantSystemRole(admin context.Context, t *testing.T, pool *pgxpool.Pool, user ids.UUID, roleKey string) bool {
	t.Helper()
	var assigned int
	if err := database.WithTx(admin, pool, func(tx pgx.Tx) error {
		return tx.QueryRow(admin, `
			WITH granted AS (
			  INSERT INTO role_assignment (role_id, user_id)
			  SELECT id, $2 FROM role WHERE key = $1 AND is_system
			  ON CONFLICT DO NOTHING
			  RETURNING 1
			)
			SELECT count(*) FROM granted`, roleKey, user).Scan(&assigned)
	}); err != nil {
		t.Fatalf("granting %s the %q role: %v", user, roleKey, err)
	}
	// An insert that touched no row is either "already held" or "no such
	// shipped role", and only the second is a refusal.
	return assigned > 0 || HoldsSystemRole(admin, t, pool, user, roleKey)
}

// HoldsSystemRole distinguishes existing grants from unknown roles.
func HoldsSystemRole(admin context.Context, t *testing.T, pool *pgxpool.Pool, user ids.UUID, roleKey string) bool {
	t.Helper()
	var held bool
	if err := database.WithTx(admin, pool, func(tx pgx.Tx) error {
		return tx.QueryRow(admin, `
			SELECT EXISTS (
			  SELECT 1 FROM role_assignment ra JOIN role r ON r.id = ra.role_id
			   WHERE ra.user_id = $1 AND r.key = $2 AND r.is_system)`, user, roleKey).Scan(&held)
	}); err != nil {
		t.Fatalf("reading %s's roles: %v", user, err)
	}
	return held
}

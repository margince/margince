// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A key nobody defines is not a role the editor can change, and an archived
// role is one it must restore first.
func TestTheRoleLifecycleAnswersUnknownForARoleItCannotEdit(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "role-unknown")
	ctx := e.wsCtx(e.admin)
	archived := e.customRole(t, "Retired", "rep", nil)
	if _, err := e.svc.ArchiveRole(ctx, e.admin, archived); err != nil {
		t.Fatal(err)
	}
	name := "Renamed"
	for verb, err := range map[string]error{
		"update an unknown key": func() error {
			_, err := e.svc.UpdateRole(ctx, e.admin, "custom_nobody", RoleChange{Name: &name}, nil)
			return err
		}(),
		"archive an unknown key": func() error { _, err := e.svc.ArchiveRole(ctx, e.admin, "custom_nobody"); return err }(),
		"restore an unknown key": func() error { _, err := e.svc.RestoreRole(ctx, e.admin, "custom_nobody"); return err }(),
	} {
		if !errors.Is(err, errUnknownRole) {
			t.Errorf("%s: %v, want errUnknownRole", verb, err)
		}
	}
	if _, err := e.svc.UpdateRole(ctx, e.admin, archived, RoleChange{Name: &name}, nil); !errors.Is(err, apperrors.ErrArchived) {
		t.Errorf("update an archived role: %v, want ErrArchived", err)
	}
}

// Changing nothing writes nothing, and restoring a live role is a no-op.
func TestARoleEditThatChangesNothingWritesNothing(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "role-noop")
	ctx := e.wsCtx(e.admin)
	key := e.customRole(t, "Seasonal", "rep", nil)
	same, own := "Seasonal", principal.RowScopeOwn
	before, err := e.svc.UpdateRole(ctx, e.admin, key, RoleChange{Name: &same, RowScope: &own}, nil)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := e.svc.RestoreRole(ctx, e.admin, key)
	if err != nil || restored.ArchivedAt != nil || restored.Version != before.Version {
		t.Errorf("restoring a live role: %+v %v, want it unchanged", restored, err)
	}
	if got := e.auditActions(t, e.roleID(t, key)); len(got) != 1 {
		t.Errorf("audit actions = %v, want only the create", got)
	}
}

// A restore refuses a name a live role took while this one was archived.
func TestARestoreRefusesANameTakenMeanwhile(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "role-restore-name")
	ctx := e.wsCtx(e.admin)
	first := e.customRole(t, "Seasonal", "rep", nil)
	if _, err := e.svc.ArchiveRole(ctx, e.admin, first); err != nil {
		t.Fatal(err)
	}
	e.customRole(t, "Seasonal", "rep", nil)
	if _, err := e.svc.RestoreRole(ctx, e.admin, first); !errors.Is(err, errRoleNameTaken) {
		t.Errorf("restoring onto a taken name: %v, want errRoleNameTaken", err)
	}
}

// A member administrator acting on a member who is not there, or on an admin
// they may not reactivate, is refused before anything changes.
func TestADelegateActingOnAnUnreachableTargetIsRefused(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "delegate-target")
	delegate := e.seat(t, "delegate", e.customRole(t, "Member admin", "rep", map[string]storedGrant{objectUserAdmin: fullGrant}))
	ctx := e.wsCtx(delegate)
	if err := e.svc.DeactivateUser(ctx, delegate, DeactivateUserInput{UserID: ids.New[ids.UserKind]()}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("deactivating nobody: %v, want not found", err)
	}
	second := e.seat(t, "second-admin", roleAdmin)
	if err := e.svc.DeactivateUser(e.wsCtx(e.admin), e.admin, DeactivateUserInput{UserID: second.UserID}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ReactivateUser(ctx, delegate, second.UserID); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a delegate reactivating an admin: %v, want permission denied", err)
	}
}

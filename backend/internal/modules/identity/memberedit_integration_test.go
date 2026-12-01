// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAnImportedMemberCanBeEditedAndPlacedOnATeamBeforeFirstSignIn(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "imported-member-edit")
	ctx := e.wsCtx(e.admin)
	member, err := e.svc.CreateFormerMember(ctx, e.admin, FormerMemberInput{Email: "imported@example.test", DisplayName: "Imported Name", Role: "rep"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ReactivateUser(ctx, e.admin, member); err != nil {
		t.Fatal(err)
	}
	row, err := e.svc.GetUser(ctx, e.admin, member)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != userStatusInvited {
		t.Fatalf("status = %s, want invited", row.Status)
	}
	team, err := e.svc.CreateTeam(ctx, e.admin, "Delivery")
	if err != nil {
		t.Fatal(err)
	}
	edit := MemberEdit{Name: "Corrected Name", Email: row.Email, Teams: new([]ids.UUID{team.ID}), ExpectedUpdatedAt: row.UpdatedAt}
	if err := e.svc.UpdateMember(ctx, e.admin, member, edit); err != nil {
		t.Fatal(err)
	}
	saved, err := e.svc.GetUser(ctx, e.admin, member)
	if err != nil {
		t.Fatal(err)
	}
	if saved.DisplayName != "Corrected Name" || len(saved.TeamIDs) != 1 || saved.TeamIDs[0] != team.ID || saved.Status != userStatusInvited {
		t.Fatalf("saved member = %+v", saved)
	}
	if len(e.identityEvents(t, "user.updated", member.UUID)) != 1 {
		t.Fatal("profile change did not publish its event")
	}
	var rowXact, auditXact, eventXact string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT u.xmin::text, a.xmin::text, o.xmin::text
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		  JOIN app_user u ON u.id = a.entity_id
		 WHERE o.envelope->>'type' = 'user.updated' AND o.envelope #>> '{entity,id}' = u.id::text
		   AND a.entity_type = 'user' AND a.action = 'update' AND u.id = $1`, member).Scan(
		&rowXact, &auditXact, &eventXact); err != nil {
		t.Fatalf("reading back the profile change with its audit row: %v", err)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("the member, audit and event were written by transactions %s, %s and %s; they must be one",
			rowXact, auditXact, eventXact)
	}
	if err := e.svc.UpdateMember(ctx, e.admin, member, edit); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Fatalf("stale edit = %v", err)
	}
}

func TestARejectedMemberTeamEditRollsBackTheProfile(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "atomic-member-edit")
	ctx := e.wsCtx(e.admin)
	row, err := e.svc.GetUser(ctx, e.admin, e.member.UserID)
	if err != nil {
		t.Fatal(err)
	}
	edit := MemberEdit{Name: "Must Roll Back", Email: row.Email, Teams: new([]ids.UUID{ids.NewV7()}), ExpectedUpdatedAt: row.UpdatedAt}
	if err := e.svc.UpdateMember(ctx, e.admin, e.member.UserID, edit); err == nil {
		t.Fatal("unknown team accepted")
	}
	after, err := e.svc.GetUser(ctx, e.admin, e.member.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if after.DisplayName != row.DisplayName || !after.UpdatedAt.Equal(row.UpdatedAt) {
		t.Fatal("failed edit changed the member")
	}
	if len(e.identityEvents(t, "user.updated", e.member.UserID.UUID)) != 0 {
		t.Fatal("rolled-back edit published an event")
	}
	if err := e.svc.UpdateMember(e.wsCtx(e.member), e.member, e.admin.UserID, edit); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("non-admin edit = %v", err)
	}
}

func TestAMemberEmailEditCannotTakeAnotherAccount(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "member-email-conflict")
	ctx := e.wsCtx(e.admin)
	row, err := e.svc.GetUser(ctx, e.admin, e.member.UserID)
	if err != nil {
		t.Fatal(err)
	}
	err = e.svc.UpdateMember(ctx, e.admin, e.member.UserID, MemberEdit{Name: row.DisplayName, Email: e.admin.Email, ExpectedUpdatedAt: row.UpdatedAt})
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("duplicate email = %v", err)
	}
	after, err := e.svc.GetUser(ctx, e.admin, e.member.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Email != row.Email {
		t.Fatal("duplicate email changed the account")
	}
}

// An invited member's address may still change, and not to one another seat holds.
func TestAnInvitedMembersEmailEditCannotTakeAnotherAccount(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "invited-email-conflict")
	ctx := e.wsCtx(e.admin)
	invited, _, err := e.svc.InviteUser(ctx, e.admin, InviteUserInput{Email: "new@" + e.slug + ".test", DisplayName: "New", Role: "rep"})
	if err != nil {
		t.Fatal(err)
	}
	row, err := e.svc.GetUser(ctx, e.admin, invited)
	if err != nil {
		t.Fatal(err)
	}
	err = e.svc.UpdateMember(ctx, e.admin, invited, MemberEdit{Name: row.DisplayName, Email: e.admin.Email, ExpectedUpdatedAt: row.UpdatedAt})
	if !errors.Is(err, errEmailTaken) {
		t.Fatalf("an invited member's edit onto a taken email = %v, want the taken-email refusal", err)
	}
}

func TestAUsedSignInAddressCannotBeChangedByTheMemberEditor(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "protected-member-email")
	ctx := e.wsCtx(e.admin)
	row, err := e.svc.GetUser(ctx, e.admin, e.member.UserID)
	if err != nil {
		t.Fatal(err)
	}
	err = e.svc.UpdateMember(ctx, e.admin, e.member.UserID, MemberEdit{Name: row.DisplayName, Email: "changed@example.test", ExpectedUpdatedAt: row.UpdatedAt})
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("used email edit = %v", err)
	}
	saved, err := e.svc.GetUser(ctx, e.admin, e.member.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Email != row.Email || !saved.UpdatedAt.Equal(row.UpdatedAt) {
		t.Fatal("refused edit changed the account")
	}
}

func TestAnUnusedImportedSignInAddressCanBeCorrected(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "unused-member-email")
	ctx := e.wsCtx(e.admin)
	member, err := e.svc.CreateFormerMember(ctx, e.admin, FormerMemberInput{Email: "mistyped@example.test", DisplayName: "Imported colleague"})
	if err != nil {
		t.Fatal(err)
	}
	row, err := e.svc.GetUser(ctx, e.admin, member)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.UpdateMember(ctx, e.admin, member, MemberEdit{Name: row.DisplayName, Email: "corrected@example.test", ExpectedUpdatedAt: row.UpdatedAt}); err != nil {
		t.Fatal(err)
	}
	saved, err := e.svc.GetUser(ctx, e.admin, member)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Email != "corrected@example.test" {
		t.Fatalf("email = %s", saved.Email)
	}
}

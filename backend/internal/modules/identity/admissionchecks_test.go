// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// A service without a store exposes any accidental read before the input
// and permission checks finish.
func TestAgentUsageIsRefusedWithoutTheAIUsageGrant(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	rep := seededIdentity(t, "rep")

	if _, err := svc.AgentUsageHolders(withHumanPrincipal(t.Context(), rep), rep); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a rep listing agent usage → %v, want permission denied", err)
	}
}

func TestAnAgentCannotReadAgentUsage(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	admin := seededIdentity(t, "admin")
	ctx := principal.WithActor(withHumanPrincipal(t.Context(), admin), principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:x", PassportID: ids.NewV7(),
		OnBehalfOf: admin.UserID.UUID, Permissions: admin.Permissions,
	})

	if _, err := svc.AgentUsageHolders(ctx, admin); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent reading agent usage → %v, want permission denied", err)
	}
}

func TestChangePasswordRefusesACallerWithNoUserBehindIt(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)

	_, err := svc.ChangePassword(t.Context(), "current password", "a replacement password!")
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("change with no bound identity = %v, want ErrPermissionDenied", err)
	}
}

func TestTheRoleLifecycleRefusesASeatWithoutTheRoleEditor(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	const key = "custom_seasonal"
	rep := seededIdentity(t, "rep")
	ctx := withHumanPrincipal(t.Context(), rep)
	name := "Renamed"
	for verb, err := range map[string]error{
		"create":          func() error { _, err := svc.CreateRole(ctx, rep, "rep", "Copy"); return err }(),
		"update":          func() error { _, err := svc.UpdateRole(ctx, rep, key, RoleChange{Name: &name}, nil); return err }(),
		"archive":         func() error { _, err := svc.ArchiveRole(ctx, rep, key); return err }(),
		"restore":         func() error { _, err := svc.RestoreRole(ctx, rep, key); return err }(),
		"list assignable": func() error { _, err := svc.ListAssignableRoles(ctx, rep); return err }(),
	} {
		if !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("a rep tried to %s: %v, want permission denied", verb, err)
		}
	}
}

func TestTheRoleLifecycleRejectsANameOrScopeItCannotStore(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	admin := seededIdentity(t, "admin")
	admin.RecentlyProved = true
	ctx := withHumanPrincipal(t.Context(), admin)
	const key = "custom_seasonal"
	blank, long := "   ", strings.Repeat("n", maxRoleName+1)
	galaxy := principal.RowScope("galaxy")

	for name, err := range map[string]error{
		"create with a blank name": func() error { _, err := svc.CreateRole(ctx, admin, "rep", blank); return err }(),
		"create with a long name":  func() error { _, err := svc.CreateRole(ctx, admin, "rep", long); return err }(),
		"rename to a blank name": func() error {
			_, err := svc.UpdateRole(ctx, admin, key, RoleChange{Name: &blank}, nil)
			return err
		}(),
		"rescope to an unknown scope": func() error {
			_, err := svc.UpdateRole(ctx, admin, key, RoleChange{RowScope: &galaxy}, nil)
			return err
		}(),
	} {
		if _, ok := errors.AsType[*values.ParseError](err); !ok {
			t.Errorf("%s: %v, want a field refusal", name, err)
		}
	}
}

func TestACallerWithNoHumanBehindItIsRefused(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	user := seededIdentity(t, "admin").UserID

	agent := actingAs(principal.PrincipalAgent, "agent:probe", user.UUID)
	shares, err := svc.SharesLiveTeamWithCaller(agent, user)
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent seat asking about the chart got %v, wanted the permission sentinel", err)
	}
	if shares {
		t.Fatal("a refused agent seat was still told the two are teammates")
	}

	shares, err = svc.SharesLiveTeamWithCaller(t.Context(), user)
	if err == nil {
		t.Fatal("a call with no actor at all was answered rather than refused")
	}
	if shares {
		t.Fatal("a refused call was still told the two are teammates")
	}
}

func TestAnUnknownDeliveryChoiceIsRefused(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	ctx := withHumanPrincipal(t.Context(), seededIdentity(t, "admin"))

	pigeon := "carrier_pigeon"
	if _, err := svc.SaveMyDelivery(ctx, Delivery{Weekly: &pigeon}); err == nil {
		t.Error("an unknown delivery choice was accepted")
	}

	hour := 47
	if _, err := svc.SaveMyDelivery(ctx, Delivery{HourLocal: &hour}); err == nil {
		t.Error("an hour outside a day was accepted")
	}
}

func TestOnlyAHumanSeatChoosesADisplayLanguage(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)

	agent := actingAs(principal.PrincipalAgent, "agent:runner", ids.NewV7())
	if _, err := svc.SaveMyLocale(agent, "de"); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("an agent choosing a display language got %v, want ErrPermissionDenied", err)
	}
}

func TestManagingSessionsNeedsTheUserAdminGrant(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	member := seededIdentity(t, "rep")
	target := seededIdentity(t, "admin").UserID

	if _, err := svc.ListUserSessions(t.Context(), member, target); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("list without user_admin: err=%v, want ErrPermissionDenied", err)
	}
	if err := svc.RevokeUserSession(t.Context(), member, target, ids.NewV7()); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("revoke without user_admin: err=%v, want ErrPermissionDenied", err)
	}
}

func TestARefusalNamesTheControlTheReaderUsed(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	ctx := withHumanPrincipal(t.Context(), seededIdentity(t, "admin"))
	for _, refused := range []struct {
		name  string
		in    WorkingHours
		field string
	}{
		{"a day that ends before it starts", WorkingHours{
			StartMinute: 17 * 60, EndMinute: 9 * 60, Days: []int{1}, Timezone: "Europe/Berlin",
		}, "end_time"},
		{"a week with no days in it", WorkingHours{
			StartMinute: 9 * 60, EndMinute: 17 * 60, Days: nil, Timezone: "Europe/Berlin",
		}, "days"},
		{"an unknown timezone", WorkingHours{
			StartMinute: 9 * 60, EndMinute: 17 * 60, Days: []int{1}, Timezone: "Mars/Olympus",
		}, "timezone"},
	} {
		t.Run(refused.name, func(t *testing.T) {
			_, err := svc.SaveMyWorkingHours(ctx, refused.in)
			var fault apperrors.FieldFault
			if !errors.As(err, &fault) {
				t.Fatalf("err = %v, want a refusal naming a field", err)
			}
			field, _, _ := fault.FieldFault()
			if field != refused.field {
				t.Errorf("the refusal names %q, want %q", field, refused.field)
			}
		})
	}
}

func TestACallerIsTheirOwnTeammate(t *testing.T) {
	t.Parallel()
	svc := NewServiceFor(nil)
	admin := seededIdentity(t, "admin")
	ctx := withHumanPrincipal(t.Context(), admin)
	one, err := svc.SharesLiveTeamWithCaller(ctx, admin.UserID)
	if err != nil || !one {
		t.Fatalf("single lookup for the caller = %v, %v", one, err)
	}
	among, err := svc.SharesLiveTeamWithCallerAmong(ctx, []ids.UUID{admin.UserID.UUID})
	if err != nil || !slices.Equal(among, []ids.UUID{admin.UserID.UUID}) {
		t.Fatalf("batch lookup for the caller = %v, %v", among, err)
	}
}

func TestAnUnknownCredentialTableIsRefused(t *testing.T) {
	t.Parallel()
	if err := reapDeadCredentials(t.Context(), nil, "passport"); err == nil {
		t.Error("a table with no dead-row rule was swept without complaint")
	}
}

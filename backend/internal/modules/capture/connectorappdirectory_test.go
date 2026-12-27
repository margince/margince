// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestOnlyAnAdminChoosesTheDirectoryAnAppTrusts(t *testing.T) {
	t.Parallel()
	const ours, theirs = "99999999-8888-7777-6666-555555555555", "11111111-2222-3333-4444-555555555555"
	as := func(roles ...string) context.Context {
		return principal.WithActor(context.Background(), principal.Principal{
			Type:        principal.PrincipalHuman,
			Permissions: principal.Permissions{RoleKeys: roles},
		})
	}
	pinned := appKind{directoryPinned: true}
	cases := map[string]struct {
		ctx           context.Context
		kind          appKind
		current, next string
		want          error
	}{
		"ops repoints the directory": {as("ops"), pinned, ours, theirs, apperrors.ErrPermissionDenied},
		"ops pins the first one":     {as("ops"), pinned, "", theirs, apperrors.ErrPermissionDenied},
		"ops rotates the secret":     {as("ops"), pinned, ours, ours, nil},
		"the same directory recased": {as("ops"), pinned, "aaaaaaaa-bbbb", "AAAAAAAA-BBBB", nil},
		"ops removes the app":        {as("ops"), pinned, ours, "", nil},
		"an admin repoints":          {as("admin"), pinned, ours, theirs, nil},
		"a vendor with no directory": {as("ops"), appKind{}, "", theirs, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := refuseRepinningDirectory(tc.ctx, tc.kind, ConnectorApp{Tenant: tc.current}, ConnectorApp{Tenant: tc.next})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

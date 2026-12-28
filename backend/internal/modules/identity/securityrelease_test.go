// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"testing"

	"github.com/margince/margince/backend/internal/platform/releasefeed"
)

func TestOnlyAdminsSeeTheSecurityRelease(t *testing.T) {
	notice := &releasefeed.Release{Version: "v1.2.3", Severity: "critical", Advisory: "GHSA-2345-6789-2345"}
	admin := Identity{Roles: []string{"member", roleAdmin}}
	if securityRelease(Identity{Roles: []string{"member"}}, notice) != nil || securityRelease(admin, nil) != nil {
		t.Fatal("unexpected security release")
	}
	got := securityRelease(admin, notice)
	if got == nil || got.Advisory != notice.Advisory || got.Severity != notice.Severity || got.Version != notice.Version {
		t.Fatalf("admin notice: %+v", got)
	}
}

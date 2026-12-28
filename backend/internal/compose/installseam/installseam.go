// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package installseam names the installation values a module reads and the
// readers that answer them. It is a leaf: it imports the module that OWNS the
// settings and the modules that consume them, and nothing imports it back.
//
// It exists so there is ONE spelling of that wiring. Compose owns cross-module
// edges (ADR-0054), but the integration harness cannot reach compose — the
// harness is a non-test file in a package compose's own tests import, so the
// import is a cycle — and a second copy built by hand there is exactly the
// drift NewSettingsStore was extracted to prevent.
package installseam

import (
	"sync"

	"github.com/margince/margince/backend/internal/compose/briefmerge"
	"github.com/margince/margince/backend/internal/compose/extensionprivacy"
	"github.com/margince/margince/backend/internal/compose/installseam/dealseam"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/assignments"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/commissions"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/sweepreach"
)

// Deals is the installation seam the deals module reads through: dealseam's,
// plus the edges a merge needs.
func Deals() deals.Installation {
	inst := dealseam.Deals()
	// identity owns the grants, so the carry onto a merge's survivor lives
	// there and the edge is injected here.
	inst.CarryGrants = identity.CarryGrantsTx
	// Each module that keeps rows about a deal moves its own onto a merge
	// survivor, so the deals module writes none of them.
	inst.MoveDealRefs = []deals.MoveDealRefs{
		contacts.MoveDealRefsTx, contracts.MoveDealRefsTx, assignments.MoveDealRefsTx,
		activities.MoveDealRefsTx, dealrooms.MoveDealRefsTx, chatlinks.MoveDealRefsTx,
		commissions.MoveDealRefsTx, briefmerge.MoveDealRefsTx,
	}
	// The core modules' declared tables; the composition answers the
	// installed extensions' too.
	inst.MergeReach = coreMergeReach
	return inst
}

// coreMergeReach is the reach the core modules declare, for a store built
// outside the composition.
var coreMergeReach = sync.OnceValues(func() (sweepreach.Set, error) {
	registry, err := extensionprivacy.Registry(nil)
	if err != nil {
		return sweepreach.Set{}, err
	}
	return registry.Reach(), nil
})

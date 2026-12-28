// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package providerwire renders provider values the way the contract spells them.
// Two readers put a run on the wire: the run endpoint and the contact page.
package providerwire

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

// Snapshot renders the frozen configuration in the shape the live configuration
// uses. A caller can then compare what a run was allowed with what the
// connection allows now.
func Snapshot(s provider.Snapshot) commonapi.ProviderConfiguration {
	cats := commonapi.ProviderCategorySelection{}
	for _, c := range s.Categories {
		cats[string(c)] = true
	}
	return commonapi.ProviderConfiguration{
		Mode:                      commonapi.ProviderConnectionMode(s.Mode),
		Preset:                    s.Preset,
		AutomaticIndividualCreate: s.AutomaticCreate,
		AutomaticImport:           s.AutomaticImport,
		Categories:                cats,
		RefreshAfterDays:          s.RefreshAfterDays,
		DailyRunLimit:             s.DailyRunLimit,
	}
}

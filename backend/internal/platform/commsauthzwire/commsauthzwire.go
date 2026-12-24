// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package commsauthzwire renders the engine's footer findings and cited law in
// the contract's shape. The send preview and the communication review both
// serve them, from two modules that may not import each other.
package commsauthzwire

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// FooterFindings renders footer findings with their provisions. Missing means
// are an empty list rather than null.
func FooterFindings(findings []commsauthz.FooterFinding) *[]commonapi.FooterFinding {
	out := make([]commonapi.FooterFinding, 0, len(findings))
	for _, f := range findings {
		means := f.MissingMeans
		if means == nil {
			means = []string{}
		}
		out = append(out, commonapi.FooterFinding{
			Kind: f.Kind, Language: f.Language, MissingMeans: means, Provision: Provision(f.Provision),
			Provisions: Provisions(f.Provisions),
		})
	}
	return &out
}

// Provision renders a citation, or nil when none is shown.
func Provision(p commsauthz.Provision) *commonapi.CitedProvision {
	if !p.Cited() {
		return nil
	}
	return &commonapi.CitedProvision{Instrument: p.Instrument, Provision: p.Provision, SourceUrl: p.SourceURL}
}

// Provisions renders every citation shown, or nil when none is.
func Provisions(cited []commsauthz.Provision) *[]commonapi.CitedProvision {
	out := make([]commonapi.CitedProvision, 0, len(cited))
	for _, p := range cited {
		if wire := Provision(p); wire != nil {
			out = append(out, *wire)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

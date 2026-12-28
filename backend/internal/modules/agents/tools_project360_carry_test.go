// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// An assistant reads both date readings a screen does. So it can tell an
// agreement that has not started from one that has run out.
func TestProject360CarriesAContractsTermState(t *testing.T) {
	status := commonapi.ContractStatusActive
	outOfContract := false
	notStarted := commonapi.ContractTermStateNotStarted
	got := project360Contracts([]commonapi.Contract{{
		Title: "Starts next month", Status: &status,
		UnderContract: &outOfContract, TermState: &notStarted,
	}})
	if len(got) != 1 {
		t.Fatalf("carried %d contracts, want 1", len(got))
	}
	if got[0].Status != "active" || got[0].UnderContract || got[0].TermState != "not_started" {
		t.Errorf("carried %+v, want active, out of contract, not_started", got[0])
	}
}

// A timeline row tells the agent which side wrote it, as compose's writer side
// answers. A colleague's mail can arrive inbound and still be ours.
func TestProject360CarriesTheSideThatWroteARow(t *testing.T) {
	inbound := commonapi.ActivityDirectionInbound
	got := project360Activities([]commonapi.Activity{{Kind: commonapi.ActivityKindEmail, Direction: &inbound}},
		func(commonapi.Activity) string { return string(commonapi.ActivityDirectionOutbound) })
	if len(got) != 1 || got[0].Direction != "outbound" {
		t.Errorf("carried %+v, want the writer side outbound rather than the transport's inbound", got)
	}
}

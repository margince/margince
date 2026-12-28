// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"strconv"
	"testing"
)

func TestRepairDryRun(t *testing.T) {
	original := RepairState{Revision: "v1", Documents: "none", Seats: "one", Audience: "private", Authority: "owner", Origin: "machine", Value: "suppress"}
	first := RepairProposal{Run: "dry", Item: "first", Before: original, Current: original, Proposed: "work", Reference: "work"}
	rows := []RepairProposal{first, first}
	for i, edit := range []func(*RepairProposal){
		func(p *RepairProposal) { p.Current.Origin = "human" },
		func(p *RepairProposal) { p.Current.HumanClear = true; p.Before = p.Current },
		func(p *RepairProposal) { p.Current.Documents = "new" },
		func(p *RepairProposal) { p.Current.SharedThread = true; p.Before = p.Current },
		func(p *RepairProposal) { p.Current.Seats = "two" },
		func(p *RepairProposal) { p.Current.Delegated = true; p.Before = p.Current },
		func(p *RepairProposal) { p.Current.Origin = "unknown"; p.Before = p.Current },
		func(p *RepairProposal) { p.Failed = true },
		func(p *RepairProposal) { p.Reference = "suppress" },
		func(p *RepairProposal) { p.Reference = "suppress"; p.Current.Value = "undecided"; p.Before = p.Current },
		func(p *RepairProposal) { p.Reference = "unknown" },
	} {
		row := first
		row.Item = strconv.Itoa(i)
		edit(&row)
		rows = append(rows, row)
	}
	usd := 0.012
	got := RepairReview(rows, &usd)
	if got.Total != 12 || got.Skipped != 7 || got.Duplicate != 1 || got.Failed != 1 || got.Verified != 1 || got.Regression != 1 || got.FalseFix != 1 ||
		got.Unresolved != 1 || got.USDPerVerified == nil || *got.USDPerVerified != usd || got.NetPerThousand >= 0 {
		t.Fatalf("%+v", got)
	}
	after := original
	after.Value = "work"
	if !first.Reversible(after) {
		t.Fatal("exact after-image rejected")
	}
	after.Origin = "human"
	if first.Reversible(after) {
		t.Fatal("would erase a later human choice")
	}
	if RepairReview(rows, nil).USDPerVerified != nil {
		t.Fatal("missing billing treated as free")
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

// RepairState contains opaque revisions only. No operation here can write a message.
type RepairState struct {
	Revision, Documents, Seats, Audience, Authority, Origin, Value  string
	HumanClear, Delegated, OwnerDecision, SharedThread, RelatedWork bool
}
type RepairProposal struct {
	Run, Item           string
	Before, Current     RepairState
	Proposed, Reference string
	Failed              bool
}
type RepairImpact struct {
	Total, Skipped, Duplicate, Failed, Unresolved, Unchanged int
	Verified, Regression, FalseFix, StillWrong               int
	NetPerThousand                                           float64
	USDPerVerified                                           *float64
}

func (s RepairState) protected() bool {
	return s.Origin != "machine" || s.Revision == "" || s.Documents == "" || s.Seats == "" || s.Audience == "" || s.Authority == "" ||
		s.HumanClear || s.Delegated || s.OwnerDecision || s.SharedThread || s.RelatedWork
}

// A hypothetical rollback requires the exact after-image, including evidence and authority.
func (p RepairProposal) Reversible(after RepairState) bool {
	if p.Current != p.Before || p.Before.protected() || p.Failed || p.Proposed == "" || p.Proposed == p.Before.Value || p.Run == "" || p.Item == "" {
		return false
	}
	expected := p.Before
	expected.Value = p.Proposed
	return after == expected
}

func RepairReview(rows []RepairProposal, usd *float64) RepairImpact {
	var result RepairImpact
	seen := map[[2]string]bool{}
	for _, p := range rows {
		key := [2]string{p.Run, p.Item}
		if seen[key] {
			result.Duplicate++
			continue
		}
		seen[key] = true
		result.Total++
		switch {
		case p.Item == "" || p.Run == "" || p.Before.protected() || p.Current != p.Before:
			result.Skipped++
		case p.Failed:
			result.Failed++
		case !valid(p.Reference, "work", "suppress") || !valid(p.Proposed, "work", "suppress"):
			result.Unresolved++
		case p.Proposed == p.Current.Value:
			result.Unchanged++
			if p.Proposed != p.Reference {
				result.StillWrong++
			}
		case p.Proposed == p.Reference:
			result.Verified++
		case p.Current.Value == p.Reference:
			result.Regression++
		default:
			result.FalseFix++
		}
	}
	if result.Total > 0 {
		result.NetPerThousand = 1000 * float64(result.Verified-result.Regression-result.FalseFix) / float64(result.Total)
	}
	if result.Verified > 0 && usd != nil && *usd >= 0 {
		value := *usd / float64(result.Verified)
		result.USDPerVerified = &value
	}
	return result
}

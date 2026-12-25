// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// A reviewed deal re-run does not write an amount or a stage change. It asks the
// deal's owner with an approval of this kind, and the owner's accept is the only
// write. This file owns what the question is. Compose owns raising and applying it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DealChangeProposalKind is the approvals kind of the question. The approvals
// module spells it again for its grant table, and a compose test holds the two
// spellings together.
const DealChangeProposalKind = "deal_change_proposal"

// The two changes a proposal can ask for.
const (
	DealChangeAmount = "amount"
	DealChangeStage  = "stage"
)

// DealChangeProposal is the staged proposed_change. The ids and the amount
// decide the write. Basis is the reading's own reason, shown on the card.
type DealChangeProposal struct {
	DealID ids.UUID `json:"deal_id"`
	Change string   `json:"change"`
	// AmountMinor is the amount in the deal's currency. Currency is set only
	// when the deal has none, so the amount keeps the currency the buyer named.
	AmountMinor *int64 `json:"amount_minor,omitempty"`
	Currency    string `json:"currency,omitempty"`
	// AmountAsked spells the amount as text, because a refusal is remembered by
	// string-valued fields that the payload also carries.
	AmountAsked string    `json:"amount_asked,omitempty"`
	ToStageID   *ids.UUID `json:"to_stage_id,omitempty"`
	Basis       string    `json:"basis"`
}

// Identity is what a refusal is remembered by: the deal and the value asked for.
func (p DealChangeProposal) Identity() map[string]any {
	identity := map[string]any{"deal_id": p.DealID.String(), "change": p.Change}
	if p.AmountMinor != nil {
		identity["amount_asked"] = strconv.FormatInt(*p.AmountMinor, 10)
		if p.Currency != "" {
			identity["currency"] = p.Currency
		}
	}
	if p.ToStageID != nil {
		identity["to_stage_id"] = p.ToStageID.String()
	}
	return identity
}

// UnmarshalDealChangeProposal decodes a staged proposal and refuses one the
// accept could not apply.
func UnmarshalDealChangeProposal(raw json.RawMessage) (DealChangeProposal, error) {
	var p DealChangeProposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("deal change proposal payload: %w", err)
	}
	switch {
	case p.DealID.IsZero():
		return p, errors.New("deal change proposal names no deal")
	case p.Change == DealChangeAmount && p.AmountMinor != nil && *p.AmountMinor >= 0:
		return p, nil
	case p.Change == DealChangeStage && p.ToStageID != nil && !p.ToStageID.IsZero():
		return p, nil
	}
	return p, fmt.Errorf("deal change proposal asks for no %q change it can apply", p.Change)
}

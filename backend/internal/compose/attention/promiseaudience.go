// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PromiseAudience says, for each source message or meeting, whether it names
// someone outside the company who is not only copied. Compose binds the
// activities module's read, which judges "outside" by the reply path's
// own-domain rule.
type PromiseAudience interface {
	OutsideAddressees(ctx context.Context, sources []ids.UUID) (map[ids.UUID]bool, error)
}

// approvalItems renders the staged proposals of one page, with the facts the
// queue reads when it ranks them.
func (s *Service) approvalItems(ctx context.Context, staged []commonapi.Approval) ([]briefapi.AttentionItem, error) {
	items := make([]briefapi.AttentionItem, len(staged))
	for i, approval := range staged {
		items[i] = approvalItem(approval, s.machine)
	}
	return items, s.markOwedOutside(ctx, items, staged)
}

// markOwedOutside records on each promise proposal whether a customer is
// waiting on it, read now from who its source names. Read at this point and
// never stored, so a proposal staged earlier is judged by the same rule.
func (s *Service) markOwedOutside(ctx context.Context, items []briefapi.AttentionItem, staged []commonapi.Approval) error {
	if s.audience == nil {
		return nil
	}
	sources := map[int]ids.UUID{}
	var wanted []ids.UUID
	for i, approval := range staged {
		if source, ok := promiseSource(approval); ok {
			sources[i] = source
			wanted = append(wanted, source)
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	outside, err := s.audience.OutsideAddressees(ctx, wanted)
	if err != nil {
		return err
	}
	for i, source := range sources {
		if items[i].Staged == nil {
			items[i].Staged = &briefapi.AttentionStagedFacts{}
		}
		items[i].Staged.OwedOutside = new(outside[source])
	}
	return nil
}

// promiseSource is the message or meeting a commitment proposal was read from.
// A proposal to chase a customer's own promise has nobody waiting on us.
func promiseSource(approval commonapi.Approval) (ids.UUID, bool) {
	if approval.Kind != "commitment_task" || approval.ProposedChange == nil {
		return ids.UUID{}, false
	}
	change := *approval.ProposedChange
	if followUp, _ := change["follow_up_of"].(string); followUp != "" {
		return ids.UUID{}, false
	}
	raw, _ := change["source_activity_id"].(string)
	source, err := ids.Parse(raw)
	return source, err == nil
}

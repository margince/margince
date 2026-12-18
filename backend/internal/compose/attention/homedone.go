// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// GET /home/done: "Done for you" on Home, in one read. It replaces
// GET /worklist/handled, the done lane of GET /magic and the pending changes
// list, which each started from the same audit_log reads. The completed changes
// of the window are read once, under the reader's own access.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/magic"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// homeDoneWidth bounds the completed changes one read looks at.
const homeDoneWidth = 100

// The sources a Home done read names when it could not include them.
const (
	sourceDealChanges      = "deal_changes"
	sourceCompletedChanges = "completed_changes"
)

var errHomeDoneUnbound = errors.New("attention: the sources of Home's done read are not bound")

// PendingChanges reads the changes Margince made to the reader's own deals that
// nobody has undone.
type PendingChanges interface {
	PendingChangesOnOpenDeals(ctx context.Context, since *time.Time) (deals.ChangeSummary, error)
}

// WithHomeChanges binds the deal changes GET /home/done lists.
func (s *Service) WithHomeChanges(p PendingChanges) *Service {
	s.homeChanges = p
	return s
}

// GetHomeDone answers what Margince did for the reader.
func (h Handlers) GetHomeDone(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.HomeDone(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// HomeDone reads "Done for you" for the calling reader.
func (s *Service) HomeDone(ctx context.Context) (crmcontracts.HomeDone, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return crmcontracts.HomeDone{}, err
	}
	if s.homeChanges == nil || (s.handledReceipts == nil && s.receipts == nil) {
		return crmcontracts.HomeDone{}, errHomeDoneUnbound
	}
	asOf := s.now().UTC()
	since, err := s.handledSince(ctx, asOf)
	if err != nil {
		return crmcontracts.HomeDone{}, err
	}
	out := crmcontracts.HomeDone{
		AsOf: asOf, Since: since, Deals: []crmcontracts.HomeDoneDeal{},
		SourcesUnavailable: []crmcontracts.WorklistSourceUnavailable{},
	}
	var pending deals.ChangeSummary
	if err := s.readHomeDone(ctx, &out, sourceDealChanges, func(ctx context.Context) (err error) {
		pending, err = s.homeChanges.PendingChangesOnOpenDeals(ctx, nil)
		return err
	}); err != nil {
		return crmcontracts.HomeDone{}, err
	}
	var read ReceiptRead
	var readErr error
	if err := s.readHomeDone(ctx, &out, sourceCompletedChanges, func(ctx context.Context) error {
		read, readErr = s.completedForHome(ctx, since)
		return readErr
	}); err != nil {
		return crmcontracts.HomeDone{}, err
	}
	out.SourcesUnavailable = append(out.SourcesUnavailable, read.Unavailable...)
	out.BaseCurrency, out.DealsTotal, out.Truncated = pending.BaseCurrency, pending.Deals, pending.Truncated
	// A source that did not answer in full leaves a floor, never a count that reads as complete.
	// Without the deal changes every change counts as maintenance, so that count is a floor too.
	out.Maintenance.IsFloor = read.Floor || readErr != nil || len(out.SourcesUnavailable) > 0
	if err := s.fillHomeDone(ctx, &out, pending.Bundles, read.Receipts); err != nil {
		return crmcontracts.HomeDone{}, err
	}
	return out, ctx.Err()
}

// readHomeDone runs one source as a lane the answer can lose. A refusal is a
// withheld source, any other error a failed one. Only a cancelled request fails
// the read.
func (s *Service) readHomeDone(
	ctx context.Context, out *crmcontracts.HomeDone, source string, read func(context.Context) error,
) error {
	err := s.degradable(ctx, "home_done_"+source, laneBudget, read)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	reason := crmcontracts.WorklistSourceUnavailableReasonFailed
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		reason = crmcontracts.WorklistSourceUnavailableReasonWithheld
	} else {
		slog.WarnContext(ctx, "a source of Home's done read failed", "source", source, "error", err)
	}
	out.SourcesUnavailable = append(out.SourcesUnavailable, crmcontracts.WorklistSourceUnavailable{Source: source, Reason: reason})
	return nil
}

// completedForHome reads the completed changes of the window once.
func (s *Service) completedForHome(ctx context.Context, since time.Time) (ReceiptRead, error) {
	ctx = magic.ForOwnedDeals(ctx)
	receipts := s.handledReceipts
	if receipts == nil {
		receipts = s.receipts
	}
	if source, ok := receipts.(receiptStateReader); ok {
		return source.RecentWithState(ctx, since, time.Time{}, homeDoneWidth)
	}
	recent, err := receipts.Recent(ctx, since, homeDoneWidth)
	return ReceiptRead{Receipts: recent, Floor: len(recent) >= homeDoneWidth}, err
}

// Older clients count every receipt outside an open bundle as maintenance.
func (s *Service) fillHomeDone(
	ctx context.Context, out *crmcontracts.HomeDone, bundles []deals.ChangeBundle, completed []Receipt,
) error {
	at := map[ids.UUID]int{}
	for i, bundle := range bundles {
		for _, audit := range bundle.AuditLogIDs {
			at[audit] = i
		}
	}
	// A lost deal leaves the open list, but its closure still needs a receipt.
	otherDeals := len(bundles)
	var flat []Receipt
	var owner []int
	for _, receipt := range completed {
		i, onDeal := at[receipt.AuditLogID]
		if !onDeal || receipt.AuditLogID.IsZero() {
			out.Maintenance.Count++
			if receipt.TargetType != ReceiptTargetDeal {
				continue
			}
			i = otherDeals
		}
		flat, owner = append(flat, receipt), append(owner, i)
	}
	// One description pass for every deal's receipts, so the statements do not
	// grow with the number of deals.
	drawn, err := DescribeReceipts(ctx, s.receiptDetails, s.names, flat)
	if err != nil {
		return err
	}
	perDeal := make([][]crmcontracts.Receipt, len(bundles)+1)
	for n, receipt := range drawn {
		perDeal[owner[n]] = append(perDeal[owner[n]], receipt)
	}
	if len(perDeal[otherDeals]) > 0 {
		out.OtherDealChanges = &perDeal[otherDeals]
	}
	for i, bundle := range bundles {
		wire := WireChangeBundle(bundle)
		entry := crmcontracts.HomeDoneDeal{
			DealId: wire.DealId, DealName: wire.DealName, Version: wire.Version, LatestAt: wire.LatestAt,
			AuditLogIds: wire.AuditLogIds, UndoableAuditLogIds: wire.UndoableAuditLogIds, ValueBaseMinor: wire.ValueBaseMinor,
			Receipts: nonNil(perDeal[i]),
			Unloaded: max(0, len(bundle.AuditLogIDs)-len(perDeal[i])),
		}
		for _, kind := range wire.Kinds {
			entry.Kinds = append(entry.Kinds, crmcontracts.HomeDoneDealKinds(kind))
		}
		out.Deals = append(out.Deals, entry)
	}
	return nil
}

// WireChangeBundle is one deal's open changes on the wire.
func WireChangeBundle(b deals.ChangeBundle) crmcontracts.MarginceChangeBundle {
	kinds := make([]crmcontracts.MarginceChangeBundleKinds, 0, len(b.Kinds))
	for _, kind := range b.Kinds {
		kinds = append(kinds, crmcontracts.MarginceChangeBundleKinds(kind))
	}
	return crmcontracts.MarginceChangeBundle{
		DealId: openapi_types.UUID(b.DealID.UUID), DealName: b.DealName, Version: b.Version,
		AuditLogIds: wireIDs(b.AuditLogIDs), UndoableAuditLogIds: new(wireIDs(b.UndoableAuditLogIDs)),
		Kinds: kinds, ValueBaseMinor: b.ValueBaseMinor, LatestAt: b.LatestAt,
	}
}

func wireIDs(in []ids.UUID) []openapi_types.UUID {
	out := make([]openapi_types.UUID, 0, len(in))
	for _, id := range in {
		out = append(out, openapi_types.UUID(id))
	}
	return out
}

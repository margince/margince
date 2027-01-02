// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The report of what Margince changed on deals: the owner's open changes, one
// deal's list, a team's totals, and the Undo of many at once.
//
// Here rather than on the deals handler set because each answer is drawn as
// the receipts Home already shows, and those are rendered in compose.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/dealcoverage"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	opt "github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// dealChangesPage is how many changes one page of a deal's list carries.
const dealChangesPage = 20

// teamChangesWindow is how far back the team list reads when no `since` is
// given: one working week and its weekend.
const teamChangesWindow = 7 * 24 * time.Hour

type marginceChangeHandlers struct {
	pool      *pgxpool.Pool
	deals     *deals.Store
	teammates interface {
		LiveTeammatesOfCaller(ctx context.Context) ([]attention.TeamMember, bool, error)
	}
	seatNames *identity.Service
	now       func() time.Time
	// details and names describe a deal's changes as Done for you does.
	details attention.ReceiptDetails
	names   attention.Names
}

func newMarginceChangeHandlers(pool *pgxpool.Pool) marginceChangeHandlers {
	now := func() time.Time { return time.Now().UTC() }
	names := newAttentionNames(InstallationDB(pool))
	return marginceChangeHandlers{
		pool:      pool,
		deals:     deals.NewStore(InstallationDB(pool), DealsInstallation()),
		teammates: newTeammatesSeam(pool),
		seatNames: IdentityService(pool),
		now:       now,
		// A deal's changes cite no staged approval, so no approvals service.
		details: attentionReceiptDetails{magic: newMagicService(pool, nil, now), names: names},
		names:   names,
	}
}

// GetPendingMarginceChanges answers the reader's open changes, one bundle per deal.
func (h marginceChangeHandlers) GetPendingMarginceChanges(w http.ResponseWriter, r *http.Request) {
	summary, err := h.deals.PendingChangesOwnedBy(r.Context(), nil)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := dealsapi.MarginceChangeSummary{
		AsOf: h.now(), Deals: summary.Deals, Closed: summary.Closed, Redated: summary.Redated,
		Revalued: summary.Revalued, Probabilities: summary.Probabilities, Moved: summary.Moved, Opened: summary.Opened, Revived: summary.Revived,
		BaseCurrency: summary.BaseCurrency, Truncated: summary.Truncated, UndoableDeals: &summary.UndoableDeals,
		Bundles: make([]dealsapi.MarginceChangeBundle, 0, len(summary.Bundles)),
	}
	for _, b := range summary.Bundles {
		out.Bundles = append(out.Bundles, attention.WireChangeBundle(b))
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ListDealMarginceChanges answers one page of a deal's changes, drawn as the
// receipts Home shows.
func (h marginceChangeHandlers) ListDealMarginceChanges(w http.ResponseWriter, r *http.Request, id commonapi.Id, params dealsapi.ListDealMarginceChangesParams) {
	only, after, ok := dealChangeFilter(params)
	if !ok {
		httperr.Write(w, r, httperr.Validation("cursor", "invalid_cursor", "start again from the first page"))
		return
	}
	rows, more, err := h.deals.DealChanges(r.Context(), ids.From[ids.DealKind](ids.UUID(id)), after, dealChangesPage, only)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	changes, err := h.changeReceipts(r.Context(), rows)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := dealsapi.DealMarginceChanges{Changes: changes}
	if after == nil {
		if out.LastCheck, err = latestCheck(r.Context(), InstallationDB(h.pool), ids.UUID(id)); err != nil {
			httperr.Write(w, r, err)
			return
		}
		if out.Review, err = marginceReviewOf(r.Context(), InstallationDB(h.pool), ids.UUID(id), h.now()); err != nil {
			httperr.Write(w, r, err)
			return
		}
	}
	if more {
		last := rows[len(rows)-1]
		next := encodeChangeCursor(deals.ChangeCursor{AppliedAt: last.AppliedAt, AuditLogID: last.AuditLogID})
		out.NextCursor = &next
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// dealChangeFilter reads the narrowing a client asked the deal's list for, and
// the cursor the next page of that narrowed list starts after. It reports false
// for a cursor this server did not mint.
func dealChangeFilter(params dealsapi.ListDealMarginceChangesParams) (deals.DealChangeFilter, *deals.ChangeCursor, bool) {
	after, ok := decodeChangeCursor(params.Cursor)
	var only deals.DealChangeFilter
	if params.StageHistoryId != nil {
		only.StageHistoryID = new(ids.UUID(*params.StageHistoryId))
	}
	if params.NoteActivityId != nil {
		for _, note := range *params.NoteActivityId {
			only.NoteActivityID = append(only.NoteActivityID, ids.UUID(note))
		}
	}
	if params.ChangeKind != nil {
		only.Kinds = *params.ChangeKind
	}
	return only, after, ok
}

// GetTeamMarginceChanges answers what Margince changed on the caller's team's
// deals, per teammate and kind.
func (h marginceChangeHandlers) GetTeamMarginceChanges(w http.ResponseWriter, r *http.Request, params briefapi.GetTeamMarginceChangesParams) {
	ctx := r.Context()
	if err := attention.RequireLeadTier(ctx); err != nil {
		httperr.Write(w, r, err)
		return
	}
	asOf := h.now()
	since := asOf.Add(-teamChangesWindow)
	if params.Since != nil {
		since = *params.Since
	}
	roster, cut, err := h.teammates.LiveTeammatesOfCaller(ctx)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	names := make(map[ids.UUID]string, len(roster))
	owners := make([]ids.UUID, 0, len(roster))
	for _, member := range roster {
		names[member.UserID] = member.DisplayName
		owners = append(owners, member.UserID)
	}
	report, err := h.deals.TeamChanges(ctx, owners, since)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := briefapi.TeamMarginceChanges{
		AsOf: asOf, Since: since, BaseCurrency: report.BaseCurrency, Truncated: report.Truncated || cut,
		Groups: make([]briefapi.TeamMarginceChangeGroup, 0, len(report.Groups)),
		Rows:   make([]briefapi.TeamMarginceChangeRow, 0, len(report.Rows)),
	}
	if out.Ownerless, out.OwnerlessTruncated, err = h.ownerless(ctx); err != nil {
		httperr.Write(w, r, err)
		return
	}
	for _, g := range report.Groups {
		gaps := dealcoverage.Counts{NoValue: int64(g.ValueNoAmount), NoRate: int64(g.ValueNoRate), Currencies: &g.ValueMissingCurrencies}
		coverage := gaps.Wire("value_base_minor")
		out.Groups = append(out.Groups, briefapi.TeamMarginceChangeGroup{
			ValueCoverage: &coverage,
			OwnerId:       openapi_types.UUID(g.OwnerID), OwnerName: names[g.OwnerID], Kind: g.Kind,
			Deals: g.Deals, Undone: g.Undone, ValueBaseMinor: g.ValueBaseMinor, ValueMovedBaseMinor: g.ValueMovedBaseMinor,
			Unvalued: g.Unvalued,
		})
	}
	changes, err := h.changeReceipts(ctx, report.Rows)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	for i, row := range report.Rows {
		if row.OwnerID == nil {
			continue
		}
		wired := briefapi.TeamMarginceChangeRow{OwnerId: openapi_types.UUID(*row.OwnerID), Change: changes[i]}
		if moved, ok := report.Moved[row.AuditLogID]; ok {
			wired.ValueMovedBaseMinor = &moved
		}
		out.Rows = append(out.Rows, wired)
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ownerless lists the open deals with no live owner the caller may read,
// naming each owner who is no longer live.
func (h marginceChangeHandlers) ownerless(ctx context.Context) ([]briefapi.TeamMarginceOwnerlessDeal, bool, error) {
	found, cut, err := h.deals.OwnerlessDeals(ctx)
	if err != nil {
		return nil, false, err
	}
	var departed []ids.UserID
	for _, d := range found {
		if d.OwnerID != nil {
			departed = append(departed, ids.From[ids.UserKind](*d.OwnerID))
		}
	}
	names, err := h.seatNames.SeatNames(ctx, departed)
	if err != nil {
		return nil, false, err
	}
	out := make([]briefapi.TeamMarginceOwnerlessDeal, 0, len(found))
	for _, d := range found {
		wired := briefapi.TeamMarginceOwnerlessDeal{
			DealId: openapi_types.UUID(d.DealID.UUID), DealName: d.DealName,
			Reason: briefapi.TeamMarginceOwnerlessDealReason(d.Reason), ValueBaseMinor: d.ValueBaseMinor,
		}
		if d.OwnerID != nil {
			owner := openapi_types.UUID(*d.OwnerID)
			wired.OwnerId = &owner
			if name, ok := names[*d.OwnerID]; ok {
				wired.OwnerName = &name
			}
		}
		out = append(out, wired)
	}
	return out, cut, nil
}

// changeReceipts draws report rows as receipts with their review state. A
// reviewed change keeps its Undo: marking it reviewed acknowledges it and
// takes nothing back.
func (h marginceChangeHandlers) changeReceipts(ctx context.Context, rows []deals.CorrectionReceipt) ([]commonapi.Receipt, error) {
	keys := make([]deals.AppliedChangeKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, deals.AppliedChangeKey{DealID: row.DealID, ChangeID: row.AuditLogID})
	}
	reviews, err := h.deals.AppliedChangeReviews(ctx, keys)
	if err != nil {
		return nil, err
	}
	receipts := make([]attention.Receipt, 0, len(rows))
	for _, row := range rows {
		receipt := attention.CorrectionReceipt(row)
		if review, ok := reviews[deals.AppliedChangeKey{DealID: row.DealID, ChangeID: row.AuditLogID}]; ok {
			receipt.Review = &review
		}
		receipts = append(receipts, receipt)
	}
	return attention.DescribeReceipts(ctx, h.details, h.names, receipts)
}

// UndoMarginceChanges takes back the named changes, deal by deal.
func (h marginceChangeHandlers) UndoMarginceChanges(w http.ResponseWriter, r *http.Request) {
	// A human only, as the single Undo: a bulk door no wider than the one.
	if err := auth.RequireHuman(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	var req dealsapi.UndoMarginceChangesRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if err := refuseOversizedUndo(req.Items); err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := dealsapi.UndoMarginceChangesResult{Results: make([]dealsapi.UndoMarginceChangeResult, 0, len(req.Items))}
	for _, item := range req.Items {
		result, err := h.undoBundle(r.Context(), item)
		if err != nil {
			httperr.Write(w, r, err)
			return
		}
		out.Results = append(out.Results, result)
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// The contract's maxItems for items and for one item's audit_log_ids.
const (
	maxUndoItems       = 200
	maxUndoItemChanges = 50
)

func refuseOversizedUndo(items []dealsapi.UndoMarginceChangeItem) error {
	if len(items) > maxUndoItems {
		return httperr.Validation("items", "out_of_range",
			fmt.Sprintf("items names at most %d deals; this request names %d", maxUndoItems, len(items)))
	}
	for _, item := range items {
		if len(item.AuditLogIds) > maxUndoItemChanges {
			return httperr.Validation("items.audit_log_ids", "out_of_range",
				fmt.Sprintf("one item names at most %d changes", maxUndoItemChanges))
		}
	}
	return nil
}

// undoBundle takes back one deal's changes, newest first, in one transaction
// through the reversal the single Undo uses. A change refused on its own is
// kept with its reason; a refusal that holds the deal keeps every change.
func (h marginceChangeHandlers) undoBundle(ctx context.Context, item dealsapi.UndoMarginceChangeItem) (dealsapi.UndoMarginceChangeResult, error) {
	dealID := ids.UUID(item.DealId)
	result := dealsapi.UndoMarginceChangeResult{
		DealId: item.DealId, Undone: []string{}, Kept: []dealsapi.UndoMarginceChangeKept{},
	}
	corrections, err := h.bundleCorrections(ctx, dealID, item.AuditLogIds, &result)
	if err != nil {
		return result, err
	}
	pending := make([]deals.DealCorrection, 0, len(corrections))
	undos := make([]deals.BundleUndo, 0, len(corrections))
	for _, correction := range corrections {
		if correction.Reversed() {
			result.Kept = append(result.Kept, keptChange(correction, dealsapi.UndoMarginceChangeKeptReasonAlreadyUndone))
			continue
		}
		pending = append(pending, correction)
		undos = append(undos, deals.BundleUndo{
			CorrectionID: correction.ID, Evidence: map[string]any{undidAuditLogID: correction.AuditLogID.String()},
		})
	}
	if len(undos) > 0 {
		if err := h.revertPending(ctx, item, pending, undos, &result); err != nil {
			return result, err
		}
	}
	switch {
	case len(result.Kept) == 0:
		result.Outcome = dealsapi.UndoMarginceChangeResultOutcomeUndone
	case len(result.Undone) == 0:
		result.Outcome = dealsapi.UndoMarginceChangeResultOutcomeRefused
	default:
		result.Outcome = dealsapi.UndoMarginceChangeResultOutcomePartlyUndone
	}
	return result, nil
}

// revertPending runs the deal's reversal and reports each change it undid or
// kept. A change with a refusal of its own keeps that reason when the deal as
// a whole was held; the others take the deal's.
func (h marginceChangeHandlers) revertPending(
	ctx context.Context, item dealsapi.UndoMarginceChangeItem, pending []deals.DealCorrection,
	undos []deals.BundleUndo, result *dealsapi.UndoMarginceChangeResult,
) error {
	reversal, err := h.deals.RevertBundle(ctx, ids.UUID(item.DealId), item.Version, undos, opt.OrEmpty(item.ArchiveConfirmedFor))
	if err == nil {
		err = reversal.Abort
	}
	var dealReason dealsapi.UndoMarginceChangeKeptReason
	if err != nil {
		reason, refused := undoRefusal(err)
		if !refused {
			return err
		}
		dealReason = reason
	}
	for i, correction := range pending {
		refusal := reversal.Refusals[i]
		switch {
		case refusal != nil:
			kept, err := ownRefusal(correction, refusal)
			if err != nil {
				return err
			}
			result.Kept = append(result.Kept, kept)
		case dealReason != "":
			result.Kept = append(result.Kept, keptChange(correction, dealReason))
		default:
			result.Undone = append(result.Undone, correction.Correction)
		}
	}
	return nil
}

// ownRefusal names why one change was kept on its own account.
func ownRefusal(correction deals.DealCorrection, refusal error) (dealsapi.UndoMarginceChangeKept, error) {
	if work, ok := errors.AsType[*deals.DealOpenUndoNeedsConfirmError](refusal); ok {
		kept := keptChange(correction, dealsapi.UndoMarginceChangeKeptReasonNeedsConfirmation)
		kept.TeamNotes, kept.TeamTasks, kept.TeamWork = &work.Notes, &work.Tasks, &work.Work
		return kept, nil
	}
	reason, refused := undoRefusal(refusal)
	if !refused {
		return dealsapi.UndoMarginceChangeKept{}, refusal
	}
	return keptChange(correction, reason), nil
}

// bundleCorrections reads the named changes, newest first. A change the reader
// may not see, or one on another deal, is kept as not found.
func (h marginceChangeHandlers) bundleCorrections(
	ctx context.Context, dealID ids.UUID, auditIDs []openapi_types.UUID, result *dealsapi.UndoMarginceChangeResult,
) ([]deals.DealCorrection, error) {
	var found []deals.DealCorrection
	for _, auditID := range auditIDs {
		var correction deals.DealCorrection
		err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
			var err error
			correction, err = h.deals.CorrectionForAudit(ctx, tx, ids.UUID(auditID))
			return err
		})
		reason, refused := undoRefusal(err)
		if !refused && err != nil {
			return nil, err
		}
		if refused || correction.DealID.UUID != dealID {
			if !refused {
				reason = dealsapi.UndoMarginceChangeKeptReasonNotFound
			}
			result.Kept = append(result.Kept, dealsapi.UndoMarginceChangeKept{AuditLogId: auditID, Reason: reason})
			continue
		}
		found = append(found, correction)
	}
	slices.SortFunc(found, func(a, b deals.DealCorrection) int {
		if c := b.AppliedAt.Compare(a.AppliedAt); c != 0 {
			return c
		}
		return strings.Compare(b.AuditLogID.String(), a.AuditLogID.String())
	})
	return found, nil
}

// undoRefusal names a refusal the result reports per change. Any other error
// is the request's and fails it.
func undoRefusal(err error) (dealsapi.UndoMarginceChangeKeptReason, bool) {
	if err == nil {
		return "", false
	}
	if _, ok := errors.AsType[*deals.CorrectionReversalError](err); ok {
		return dealsapi.UndoMarginceChangeKeptReasonChangedSince, true
	}
	switch {
	case errors.Is(err, apperrors.ErrVersionSkew):
		return dealsapi.UndoMarginceChangeKeptReasonVersionSkew, true
	case errors.Is(err, apperrors.ErrNotFound):
		return dealsapi.UndoMarginceChangeKeptReasonNotFound, true
	case errors.Is(err, apperrors.ErrPermissionDenied):
		return dealsapi.UndoMarginceChangeKeptReasonNotPermitted, true
	}
	return "", false
}

func keptChange(c deals.DealCorrection, reason dealsapi.UndoMarginceChangeKeptReason) dealsapi.UndoMarginceChangeKept {
	kind := c.Correction
	return dealsapi.UndoMarginceChangeKept{AuditLogId: openapi_types.UUID(c.AuditLogID), Kind: &kind, Reason: reason}
}

// encodeChangeCursor and decodeChangeCursor carry where a deal's list stopped.
func encodeChangeCursor(c deals.ChangeCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.AppliedAt.UTC().Format(time.RFC3339Nano) + "|" + c.AuditLogID.String()))
}

func decodeChangeCursor(raw *string) (*deals.ChangeCursor, bool) {
	if raw == nil || *raw == "" {
		return nil, true
	}
	decoded, err := base64.RawURLEncoding.DecodeString(*raw)
	if err != nil {
		return nil, false
	}
	at, id, found := strings.Cut(string(decoded), "|")
	if !found {
		return nil, false
	}
	appliedAt, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, false
	}
	auditID, err := ids.Parse(id)
	if err != nil {
		return nil, false
	}
	return &deals.ChangeCursor{AppliedAt: appliedAt, AuditLogID: auditID}, true
}

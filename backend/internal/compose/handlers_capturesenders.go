// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The Senders page: what this product decided about one seat's correspondents,
// and how they overrule it.

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	captureapi "github.com/margince/margince/backend/internal/contracts/capture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// captureSenderHandlers serves one seat's own view of what was decided about
// their senders.
type captureSenderHandlers struct {
	db    *database.DB
	store *capture.SenderOverrideStore
	// threadPass answers when the confidentiality verdict next runs — what a
	// `pending` row on this list is waiting for. Nil where the deployment
	// composed no queue to ask, which answers with no time rather than a
	// wrong one.
	threadPass capture.VerdictPass
}

// newSenderOverrideStore builds the decision store with the inbox it withdraws
// an answered review offer from, on the decision's own transaction.
func newSenderOverrideStore(pool *pgxpool.Pool) *capture.SenderOverrideStore {
	reviews := NewApprovalsService(InstallationDB(pool))
	return capture.NewSenderOverrideStore(InstallationDB(pool)).WithReviewWithdrawer(
		func(ctx context.Context, tx pgx.Tx, proposal ids.UUID, reason string) (bool, error) {
			return reviews.WithdrawInTx(ctx, tx, ids.From[ids.ApprovalKind](proposal), reason)
		})
}

// ListCaptureSenders answers every decision made about the caller's senders.
func (h captureSenderHandlers) ListCaptureSenders(w http.ResponseWriter, r *http.Request, params captureapi.ListCaptureSendersParams) {
	decisions, err := capture.SendersFor(r.Context(), h.db, capture.DefaultPersonalPurgeWindows(), captureSenderQuery(params))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := captureapi.CaptureSenderListResponse{
		Data: make([]captureapi.CaptureSenderDecision, 0, len(decisions)),
	}
	if len(decisions) > 0 {
		out.Total = new(decisions[0].Total)
	}
	limit := storekit.ClampLimit(params.Limit)
	if (params.Limit != nil || params.Cursor != nil) && len(decisions) > limit {
		out.NextCursor = new(decisions[limit-1].Address)
		decisions = decisions[:limit]
	}
	for _, d := range decisions {
		out.Data = append(out.Data, toContractSenderDecision(d))
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ListCaptureContactsAwaitingDecision answers which of the caller's contacts
// the admin capture-health page counts as waiting on a sender decision.
func (h captureSenderHandlers) ListCaptureContactsAwaitingDecision(w http.ResponseWriter, r *http.Request) {
	waiting, err := capture.ContactsAwaitingDecisionFor(r.Context(), h.db)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := captureapi.CaptureAwaitingContactListResponse{
		Data: make([]captureapi.CaptureAwaitingContact, 0, len(waiting)),
	}
	for _, c := range waiting {
		row := captureapi.CaptureAwaitingContact{
			ContactId:  openapi_types.UUID(c.ContactID),
			Emails:     c.Emails,
			Addresses:  make([]captureapi.CaptureAwaitingAddress, 0, len(c.Addresses)),
			CapturedAt: c.CapturedAt.UTC(),
		}
		for _, a := range c.Addresses {
			row.Addresses = append(row.Addresses, captureapi.CaptureAwaitingAddress{
				Email: a.Email, State: captureapi.CaptureAwaitingAddressState(a.State),
			})
		}
		if c.DisplayName != "" {
			row.DisplayName = &c.DisplayName
		}
		out.Data = append(out.Data, row)
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ListHeldThreads answers what the caller's mailbox is withholding.
//
// It sits beside the senders list rather than in a file of its own. Both are
// this seat's view of what the capture posture decided on their behalf. Both
// are owner-scoped and read from the same db.
func (h captureSenderHandlers) ListHeldThreads(w http.ResponseWriter, r *http.Request, params captureapi.ListHeldThreadsParams) {
	if params.Q != nil {
		if err := httperr.RequireWithin("q", *params.Q, capture.HeldSearchMax); err != nil {
			httperr.Write(w, r, err)
			return
		}
	}
	page, err := capture.HeldThreadsFor(r.Context(), h.db, heldThreadQuery(params))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := captureapi.HeldThreadListResponse{
		Data: make([]captureapi.HeldThread, 0, len(page.Threads)),
		Page: commonapi.PageInfo{HasMore: page.Next != ""},
		Counts: captureapi.HeldThreadCounts{
			Pending: page.Counts.Pending, Unsure: page.Counts.Unsure, Held: page.Counts.Held,
			HeldByOwner: page.Counts.HeldByOwner, Stalled: page.Counts.Stalled,
		},
	}
	if page.Next != "" {
		out.Page.NextCursor = &page.Next
	}
	for _, t := range page.Threads {
		out.Data = append(out.Data, toContractHeldThread(t))
	}
	if h.threadPass != nil {
		pass, err := h.threadPass(r.Context())
		if err != nil {
			// The list is the answer; the clock is what makes waiting legible.
			// A queue this read could not ask still leaves a page that works.
			slog.WarnContext(r.Context(), "capture: reading the thread verdict schedule", "error", err)
		} else {
			out.ThreadVerdict = capture.VerdictClockResponse(pass)
		}
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// toContractHeldThread maps one held thread onto the wire.
//
// The empty strings become absent fields rather than empty ones: a thread whose
// opening message was erased carries no subject, and "" would read as a message
// sent with a blank subject line.
func toContractHeldThread(t capture.HeldThread) captureapi.HeldThread {
	out := captureapi.HeldThread{
		ThreadKey:  t.ThreadKey,
		Status:     t.Status,
		Pending:    t.Pending(),
		Attempts:   t.Attempts,
		HasMessage: t.HasActivity,
	}
	if t.Kind != "" {
		out.Kind = &t.Kind
	}
	if t.Subject != "" {
		out.Subject = &t.Subject
	}
	if t.ActivityID != nil {
		id := openapi_types.UUID(*t.ActivityID)
		out.ActivityId = &id
		parties := make([]captureapi.HeldThreadParticipant, 0, len(t.Participants))
		for _, party := range t.Participants {
			parties = append(parties, toContractHeldThreadParticipant(party))
		}
		count := t.ParticipantCount
		out.Participants, out.ParticipantCount = &parties, &count
	}
	out.OccurredAt = t.OccurredAt
	out.OccurredPrecision = (*commonapi.OccurredPrecision)(t.Precision)
	if t.OnBehalfOf != nil {
		out.OnBehalfOf = &captureapi.HeldThreadStandIn{
			UserId: openapi_types.UUID(t.OnBehalfOf.UserID), DisplayName: t.OnBehalfOf.DisplayName,
		}
	}
	return out
}

func toContractHeldThreadParticipant(party capture.HeldThreadParticipant) captureapi.HeldThreadParticipant {
	out := captureapi.HeldThreadParticipant{Address: party.Address}
	if party.ContactID != nil {
		contact := openapi_types.UUID(*party.ContactID)
		out.ContactId = &contact
	}
	return out
}

// SetCaptureSenderDecision records the caller's own answer about a sender.
func (h captureSenderHandlers) SetCaptureSenderDecision(w http.ResponseWriter, r *http.Request, address string) {
	var req captureapi.SetCaptureSenderDecisionJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	saved, err := h.store.Set(r.Context(), address, string(req.Decision))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, toContractSenderDecision(capture.SenderDecision{
		Address:       saved.Address,
		Decision:      saved.Decision,
		OverruledKind: saved.OverruledKind,
	}))
}

// DeleteCaptureSenderDecision withdraws the caller's answer, handing the sender
// back to the classifier.
func (h captureSenderHandlers) DeleteCaptureSenderDecision(w http.ResponseWriter, r *http.Request, address string) {
	if err := h.store.Remove(r.Context(), address); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// toContractSenderDecision renders one sender for the page.
//
// The empty strings become absent fields rather than empty ones: "the
// classifier has not answered yet" and "it answered with the empty kind" are
// different facts, and only one of them is true.
func toContractSenderDecision(d capture.SenderDecision) captureapi.CaptureSenderDecision {
	out := captureapi.CaptureSenderDecision{
		Address:      d.Address,
		Overruled:    d.Overruled(),
		RecordExists: d.RecordExists,
		MessageCount: d.MessageCount,
		LastSeenAt:   d.LastSeenAt,

		LastSeenPrecision: activitywhen.Stated(d.LastSeenPrecision),
	}
	if d.ContactID != nil {
		contact, name := openapi_types.UUID(*d.ContactID), d.ContactName
		out.ContactId, out.ContactName = &contact, &name
	}
	if !d.DeletesAt.IsZero() {
		at := d.DeletesAt
		out.DeletesAt = &at
	}
	if d.Kind != "" {
		kind := d.Kind
		out.Kind = &kind
	}
	if d.Status != "" {
		status := d.Status
		out.Status = &status
	}
	if d.Decision != "" {
		decision := captureapi.CaptureSenderDecisionDecision(d.Decision)
		out.Decision = &decision
	}
	if d.OverruledKind != "" {
		overruled := d.OverruledKind
		out.OverruledKind = &overruled
	}
	return out
}

// heldThreadQuery reads the list's query off the request.
func heldThreadQuery(params captureapi.ListHeldThreadsParams) capture.HeldThreadQuery {
	query := capture.HeldThreadQuery{From: params.From, To: params.To}
	if params.Reason != nil {
		query.Reason = *params.Reason
	}
	if params.Cursor != nil {
		query.Cursor = *params.Cursor
	}
	query.Limit = params.Limit
	if params.Q != nil {
		query.Q = *params.Q
	}
	if params.Status != nil {
		query.Status = string(*params.Status)
	}
	if params.ContactId != nil {
		contact := ids.UUID(*params.ContactId)
		query.ContactID = &contact
	}
	return query
}

func captureSenderQuery(params captureapi.ListCaptureSendersParams) capture.SenderQuery {
	out := capture.SenderQuery{Limit: params.Limit}
	if params.Q != nil {
		out.Q = *params.Q
	}
	if params.Decision != nil {
		out.Decision = *params.Decision
	}
	if params.Cursor != nil {
		out.After = *params.Cursor
	}
	if params.Overrides != nil {
		out.Overrides = *params.Overrides
	}
	return out
}

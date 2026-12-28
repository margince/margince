// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

// The buyer edge's transport. Every handler here reaches the store ONLY
// through the session-scoped methods in store_public*.go — never the seller's
// — and TestPublicHandlersReachOnlyTheSessionScopedStore holds that line.
//
// The session itself is resolved by the compose middleware in front of these
// routes, which binds it with WithSession; a handler that finds none answers
// 401 rather than assuming, because the only way that happens is a route
// mounted outside the middleware.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	publicapi "github.com/margince/margince/backend/internal/contracts/public"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// writeBuyerFault answers a buyer request's error. A seat revoked after the
// session resolved refuses with ErrSessionRefused, which is the same 401.
func writeBuyerFault(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrSessionRefused) {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	httperr.Write(w, r, err)
}

// requireCredential trims the credential and answers the contract's 422 for an
// empty one. An empty credential is not a guess at a real one, so refusing it
// by shape tells a caller nothing about any room.
func requireCredential(w http.ResponseWriter, r *http.Request, req publicapi.DealRoomCredentialRequest) (string, bool) {
	credential := strings.TrimSpace(req.Credential)
	if credential == "" {
		httperr.Write(w, r, httperr.Validation("credential", "required", "credential must not be empty"))
		return "", false
	}
	return credential, true
}

// PeekDealRoomCredential says whether a credential can still be exchanged.
func (h Handlers) PeekDealRoomCredential(w http.ResponseWriter, r *http.Request) {
	var req publicapi.DealRoomCredentialRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	credential, ok := requireCredential(w, r, req)
	if !ok {
		return
	}
	exchangeable, err := h.store.PeekCredential(r.Context(), credential)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, publicapi.DealRoomPeekResponse{Exchangeable: exchangeable})
}

// ExchangeDealRoomCredential consumes a credential and opens a session.
func (h Handlers) ExchangeDealRoomCredential(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req publicapi.DealRoomCredentialRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	credential, ok := requireCredential(w, r, req)
	if !ok {
		return
	}
	issued, err := h.store.ExchangeCredential(r.Context(), credential)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	setSessionCookie(w, issued)
	httperr.WriteJSON(w, http.StatusOK, publicapi.DealRoomSessionIssued{
		SessionToken: issued.Token,
		ExpiresAt:    issued.ExpiresAt,
	})
}

// RequestDealRoomLink mails a fresh link to a known address, and says 202 to
// every address. The reissue and the mail are both best-effort from the
// caller's point of view: a failure is logged for the operator and never
// reported to the anonymous requester, who must not be able to tell a known
// address from an unknown one by the shape of the answer.
// linkRequestTimeout bounds the detached work after the 202, on the other
// UNAUTHENTICATED edge. Sized for a note write, a credential mint and one SMTP
// round trip, with room for a relay that is slow rather than dead: too short
// retires a credential and delivers nothing, the outcome this whole path is
// arranged to avoid.
const linkRequestTimeout = 2 * time.Minute

func (h Handlers) RequestDealRoomLink(w http.ResponseWriter, r *http.Request) {
	var req publicapi.DealRoomLinkRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// Lookups must still reach stored addresses past the current write bound.
	email, err := values.ParseEmailReference(string(req.Email))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	// Answered before the work, so a known address costs the caller no more
	// wall-clock than an unknown one. The work then runs DETACHED from the
	// request: a caller who hangs up the moment the 202 lands must not be able
	// to cancel between the reissue committing and the mail going out, which
	// would retire a credential and deliver nothing. The reissue is attributed
	// to the installation, the same actor the other anonymous edges write under.
	answerAndFlush(w, r, http.StatusAccepted)
	detached, release := context.WithTimeout(context.WithoutCancel(r.Context()), linkRequestTimeout)
	defer release()
	ctx := principal.WithActor(detached, linkRequestPrincipal)
	// The ask is recorded for the seller whether or not a link can go out:
	// without a relay, the seller handing one over is the only way in.
	if err := h.store.NoteLinkRequest(ctx, email.String()); err != nil {
		slog.ErrorContext(ctx, "deal room link request could not be noted", "err", err)
	}
	if !h.canSendInvite() {
		// Without a relay there is nothing to do with a credential but mail it;
		// minting one that nobody delivers would retire a link the buyer may
		// still have. The seller's roster is the path in that installation.
		return
	}
	issued, err := h.store.ReissueByEmail(ctx, email.String())
	if err != nil {
		slog.ErrorContext(ctx, "deal room link request failed", "err", err)
		return
	}
	for _, inv := range issued {
		sendErr := h.sendInvite(ctx, inv)
		if sendErr != nil {
			slog.ErrorContext(ctx, "deal room link request email failed",
				"participant_id", inv.Participant.Id, "err", sendErr)
		}
		h.recordSendOutcome(ctx, inv, sendErr)
	}
}

// answerAndFlush writes the status AND pushes it to the caller, before the
// handler returns.
//
// WriteHeader on its own does not reach the network: net/http buffers a
// response until the handler returns, so a 202 written before the work is
// still delivered after it. The uniform status, body and headers this edge
// already takes care over are then undone by the clock — an anonymous caller
// times a known address against an unknown one and learns which addresses this
// installation has seats for.
//
// Through ResponseController rather than a `w.(http.Flusher)` assertion, and
// that is the difference between closing the leak and appearing to: the writer
// a handler sees here is wrapped for access logging and correlation, and a type
// assertion against the wrapper answers false while the writer underneath
// flushes perfectly well. The controller unwraps.
//
// A writer that genuinely cannot flush is logged rather than refused. The
// answer is already correct — it is only early — and failing an anonymous
// request because the timing is imperfect trades a side channel for an outage.
func answerAndFlush(w http.ResponseWriter, r *http.Request, status int) {
	w.WriteHeader(status)
	if err := http.NewResponseController(w).Flush(); err != nil {
		slog.ErrorContext(r.Context(),
			"deal room link request could not flush its answer before the work; "+
				"a caller can time a known address against an unknown one", "err", err)
	}
}

// GetBuyerRoom is the room bootstrap.
func (h Handlers) GetBuyerRoom(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	view, err := h.store.BuyerView(r.Context(), sess, h.companyName)
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, view)
}

// SignOutBuyerRoom ends the session.
func (h Handlers) SignOutBuyerRoom(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	if err := h.store.SignOut(r.Context(), sess); err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListBuyerRoomDocuments serves the published manifest.
func (h Handlers) ListBuyerRoomDocuments(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	docs, err := h.store.BuyerDocuments(r.Context(), sess)
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, publicapi.BuyerRoomDocumentListResponse{Data: docs})
}

// DownloadBuyerRoomDocument streams one published document's bytes.
func (h Handlers) DownloadBuyerRoomDocument(w http.ResponseWriter, r *http.Request, documentID openapi_types.UUID) {
	sess, ok := SessionFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	if h.documents == nil {
		writeBuyerFault(w, r, errNoDocumentStore)
		return
	}
	file, err := h.store.BuyerDocumentLocator(r.Context(), sess, documentIDOf(documentID))
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	body, _, err := h.documents.Get(r.Context(), file.StorageKey)
	if err != nil {
		writeBuyerFault(w, r, fmt.Errorf("open deal room document %s: %w", documentID, err))
		return
	}
	// Recorded once the bytes are in hand and BEFORE a single one is written,
	// so the seller's Access panel never reports a download the object store
	// refused, and a bookkeeping failure is still answerable as an error
	// rather than as a truncated file.
	if err := h.store.NoteDocumentDelivered(r.Context(), sess, documentIDOf(documentID)); err != nil {
		writeBuyerFault(w, r, errors.Join(err, body.Close()))
		return
	}
	contentType := "application/octet-stream"
	if file.ContentType != nil && *file.ContentType != "" {
		contentType = *file.ContentType
	}
	var size int64
	if file.ByteSize != nil {
		size = *file.ByteSize
	}
	httperr.StreamObject(w, r, httperr.StreamedObject{
		ContentType: contentType, Filename: file.Filename, Size: size,
		Body: body,
	}, "deal room document "+documentID.String())
}

// errNoDocumentStore says the installation cannot serve files at all, which is
// a deployment fact and not something a buyer can fix — but it is not "the
// file is gone", which is what a 404 would claim.
var errNoDocumentStore = errors.New("dealrooms: no object store is configured, so documents cannot be downloaded; the operator must configure one")

// ListBuyerRoomThreads serves the conversation.
func (h Handlers) ListBuyerRoomThreads(w http.ResponseWriter, r *http.Request, params publicapi.ListBuyerRoomThreadsParams) {
	sess, ok := SessionFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	list, err := h.store.BuyerThreads(r.Context(), sess, optionalUUID(params.DocumentId))
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, publicapi.BuyerRoomThreadListResponse{
		Data: list.Threads, HiddenOwnConversations: list.HiddenOwn,
	})
}

// OpenBuyerRoomThread opens a thread as the buyer.
func (h Handlers) OpenBuyerRoomThread(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	var req commonapi.OpenDealRoomThreadRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := openThreadInput(req, false)
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	thread, err := h.store.OpenBuyerThread(r.Context(), sess, in)
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, thread)
}

// ReplyBuyerRoomThread answers in a thread as the buyer.
func (h Handlers) ReplyBuyerRoomThread(w http.ResponseWriter, r *http.Request, threadID openapi_types.UUID) {
	sess, ok := SessionFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, NoSessionDetail)
		return
	}
	var req commonapi.PostDealRoomCommentRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	body, source, err := commentInput(req, false)
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	thread, err := h.store.ReplyAsBuyer(r.Context(), sess, ids.UUID(threadID), body, source, optionalUUID(req.RequestId))
	if err != nil {
		writeBuyerFault(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, thread)
}

// StopDealRoomUpdates answers alike for spent and unknown credentials.
func (h Handlers) StopDealRoomUpdates(w http.ResponseWriter, r *http.Request) {
	var req publicapi.DealRoomCredentialRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	token, err := ids.Parse(req.Credential)
	if err == nil && !token.IsZero() {
		ctx := principal.WithActor(r.Context(), linkRequestPrincipal)
		if err := h.store.StopUpdates(ctx, token); err != nil {
			writeBuyerFault(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

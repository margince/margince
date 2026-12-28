// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/mailer"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers is this module's transport.
type Handlers struct {
	store         *Store
	mailLanguage  func(context.Context) string
	inviteContext func(context.Context) (string, error)
	// companyName is the seller's company as the buyer's room notice names it.
	companyName func(context.Context, pgx.Tx) (string, error)
	// inviteMailer carries a buyer's invitation to a relay. Nil means the
	// installation has no outbound mail configured: invitations are still
	// recorded and their credential still returned, and the response reports
	// `queued` false — as it also does when a configured relay refuses.
	inviteMailer mailer.Mailer
	// publicBaseURL is the origin a buyer link is built on.
	publicBaseURL string
	// documents opens the bytes behind a published document. Nil means the
	// installation has no object store, and a buyer's download says so
	// rather than pretending the file is absent.
	documents blobstore.Store
	// sendBudget is a test seam: a shorter budget for the invitation send.
	// Zero means inviteRelayWait.
	sendBudget time.Duration
	// inviteRecords is what the invitation send reads and writes, the store
	// unless a test stands in for it.
	inviteRecords inviteMailRecords
	// sendDone is a test seam, called when an invitation send has
	// finished, outcome recorded. Nil in production.
	sendDone func()
}

// WithDocumentStore binds the object store a buyer's download reads from.
func (h Handlers) WithDocumentStore(store blobstore.Store) Handlers {
	h.documents = store
	return h
}

// WithFileCopier binds what copies a source room's documents into a new room.
func (h Handlers) WithFileCopier(files FileCopier) Handlers {
	h.store = h.store.WithFileCopier(files)
	return h
}

// NewHandlers builds the Deal Room handler set.
func NewHandlers(db *database.DB) Handlers {
	store := NewStore(db)
	return Handlers{store: store, inviteRecords: store}
}

func pathID(id commonapi.Id) ids.DealRoomID {
	return ids.DealRoomID{UUID: ids.UUID(id)}
}

// ListDealRooms pages the rooms whose deals the caller can see.
func (h Handlers) ListDealRooms(w http.ResponseWriter, r *http.Request, params dealsapi.ListDealRoomsParams) {
	rooms, page, err := h.store.ListRooms(r.Context(), listInput(params))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, dealsapi.DealRoomListResponse{
		Data: rooms,
		Page: page.PageInfo(),
	})
}

// CreateDealRoom opens a room on a deal.
func (h Handlers) CreateDealRoom(w http.ResponseWriter, r *http.Request, _ dealsapi.CreateDealRoomParams) {
	var req dealsapi.CreateDealRoomRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := createInput(req, httperr.ClearedFields(r))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	room, err := h.store.CreateRoom(r.Context(), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/deal-rooms/"+room.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, room)
}

// GetDealRoom reads one room.
func (h Handlers) GetDealRoom(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	room, err := h.store.GetRoom(r.Context(), pathID(id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, room)
}

// UpdateDealRoom edits the working copy. A live room keeps serving its last
// release until somebody publishes again.
func (h Handlers) UpdateDealRoom(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.UpdateDealRoomParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req dealsapi.UpdateDealRoomRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := updateInput(req, httperr.ClearedFields(r), ifVersion)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	room, err := h.store.UpdateRoom(r.Context(), pathID(id), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, room)
}

// ArchiveDealRoom ends the room and revokes buyer access.
func (h Handlers) ArchiveDealRoom(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.ArchiveDealRoomParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	room, err := h.store.ArchiveRoom(r.Context(), pathID(id), ifVersion)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, room)
}

// PauseDealRoom refuses buyer reads while credentials stay valid.
func (h Handlers) PauseDealRoom(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	h.writeMove(w, r, h.store.PauseRoom, id)
}

// ResumeDealRoom returns a paused room to live on its existing release.
func (h Handlers) ResumeDealRoom(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	h.writeMove(w, r, h.store.ResumeRoom, id)
}

// CloseDealRoom freezes content while leaving access intact.
func (h Handlers) CloseDealRoom(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	h.writeMove(w, r, h.store.CloseRoom, id)
}

// writeMove runs one lifecycle transition and writes its room. The three moves
// differ only in which store method they call, so they share this.
func (h Handlers) writeMove(w http.ResponseWriter, r *http.Request,
	move func(ctx context.Context, id ids.DealRoomID) (dealsapi.DealRoom, error), id commonapi.Id,
) {
	room, err := move(r.Context(), pathID(id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, room)
}

// SetDealRoomExpiry moves or clears when buyer access lapses.
func (h Handlers) SetDealRoomExpiry(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.SetDealRoomExpiryParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req dealsapi.SetDealRoomExpiryRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if err := httperr.RequireSent(r, "expires_at", "send expires_at: a time, or null to remove the expiry"); err != nil {
		httperr.Write(w, r, err)
		return
	}
	room, err := h.store.SetExpiry(r.Context(), pathID(id), req.ExpiresAt, ifVersion)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, room)
}

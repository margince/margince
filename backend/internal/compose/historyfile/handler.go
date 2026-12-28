// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package historyfile takes an Outlook data file as past email: it receives the
// upload, offers its folders, and starts the import that reads it.
package historyfile

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path"

	captureapi "github.com/margince/margince/backend/internal/contracts/capture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Handler serves the two operations of a file import. The history run owns
// who the caller is and how a run is scheduled and answered. That comes in
// through the funcs, so a file run answers as a window run does.
type Handler struct {
	Registry *capture.Registry
	Blob     blobstore.Store
	Ledger   Ledger
	Log      *slog.Logger

	Wired    func(w http.ResponseWriter, r *http.Request, op string) bool
	Caller   func(w http.ResponseWriter, r *http.Request) (ids.UserID, bool)
	Schedule func(ctx context.Context, start func(context.Context, capture.EnqueueBackfill) (capture.BackfillRun, error)) (capture.BackfillRun, error)
	Fail     func(w http.ResponseWriter, r *http.Request, err error)
	Status   func(run *capture.BackfillRun) commonapi.BackfillStatus
	// Seat decides whether the member may import a file now. Left nil it is
	// the registry's check, which needs the database, so a test replaces it.
	Seat func(ctx context.Context, mailbox capture.Mailbox, userID ids.UserID) (capture.FileSeat, error)
	// SharedProvider and SharedSeat do the same for an admin importing into a
	// shared mailbox: its provider, then the seat.
	SharedProvider func(ctx context.Context, id ids.UUID) (string, error)
	SharedSeat     func(ctx context.Context, id ids.UUID, admin ids.UserID) (capture.FileSeat, error)
}

// seatFunc decides whether the caller may import a file now, for one mailbox.
type seatFunc func(ctx context.Context, userID ids.UserID) (capture.FileSeat, error)

// replaceFunc clears the caller's stored file under the lock a start takes, and
// only while no run is live.
type replaceFunc func(ctx context.Context, userID ids.UserID, wipe func(context.Context) error) error

// beginFunc opens the run over a stored source on one mailbox. stored says
// whether the source's file is still there, once the start holds the file lock.
type beginFunc func(ctx context.Context, userID ids.UserID, source json.RawMessage, estimate connector.BackfillEstimate, stored func(context.Context) error, enqueue capture.EnqueueBackfill) (capture.BackfillRun, error)

// memberReplace is the replace for a member's mailbox. A test seat stands in
// for the registry, which needs the database.
func (h Handler) memberReplace(mailbox capture.Mailbox) replaceFunc {
	return func(ctx context.Context, userID ids.UserID, wipe func(context.Context) error) error {
		if h.Seat != nil {
			if _, err := h.Seat(ctx, mailbox, userID); err != nil {
				return err
			}
			return wipe(ctx)
		}
		return h.Registry.ReplaceFile(ctx, mailbox, userID, wipe)
	}
}

// sharedReplace is the replace for an admin's file on a shared mailbox.
func (h Handler) sharedReplace(id ids.UUID) replaceFunc {
	return func(ctx context.Context, userID ids.UserID, wipe func(context.Context) error) error {
		if h.SharedSeat != nil {
			if _, err := h.SharedSeat(ctx, id, userID); err != nil {
				return err
			}
			return wipe(ctx)
		}
		return h.Registry.ReplaceSharedFile(ctx, id, userID, wipe)
	}
}

func (h Handler) memberSeat(mailbox capture.Mailbox) seatFunc {
	return func(ctx context.Context, userID ids.UserID) (capture.FileSeat, error) {
		if h.Seat != nil {
			return h.Seat(ctx, mailbox, userID)
		}
		return h.Registry.SeatForFileImport(ctx, mailbox, userID)
	}
}

// sharedSeat adds what only a shared mailbox needs: its provider must be
// Outlook, and a refusal of a non-admin keeps its own answer.
func (h Handler) sharedSeat(id ids.UUID) seatFunc {
	return func(ctx context.Context, userID ids.UserID) (capture.FileSeat, error) {
		provider, err := h.sharedProvider(ctx, id)
		if err != nil {
			return capture.FileSeat{}, err
		}
		if provider != Mailbox {
			return capture.FileSeat{}, errNotOutlook
		}
		if h.SharedSeat != nil {
			return h.SharedSeat(ctx, id, userID)
		}
		return h.Registry.SeatForSharedFileImport(ctx, id, userID)
	}
}

func (h Handler) sharedProvider(ctx context.Context, id ids.UUID) (string, error) {
	if h.SharedProvider != nil {
		return h.SharedProvider(ctx, id)
	}
	box, err := h.Registry.SharedMailbox(ctx, id)
	return box.Provider, err
}

var errNotOutlook = &httperr.DetailedError{
	Status: http.StatusUnprocessableEntity, Code: "connector_unsupported",
	Detail: "An Outlook data file imports only into a connected Outlook mailbox.",
}

// fail answers a refusal: a permission or provider refusal is written as it
// is, anything else goes through the history run's mapping.
func (h Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if _, detailed := errors.AsType[*httperr.DetailedError](err); detailed || errors.Is(err, apperrors.ErrPermissionDenied) {
		httperr.Write(w, r, err)
		return
	}
	h.Fail(w, r, err)
}

// ready runs the checks both routes share. provider is empty for a shared
// mailbox, whose seat checks it.
func (h Handler) ready(w http.ResponseWriter, r *http.Request, op string, provider commonapi.CaptureProvider, seat seatFunc) (ids.UserID, capture.FileSeat, bool) {
	if h.Wired == nil || !h.Wired(w, r, op) {
		if h.Wired == nil {
			httperr.NotImplemented(w, r, op)
		}
		return ids.UserID{}, capture.FileSeat{}, false
	}
	if provider != "" && string(provider) != Mailbox {
		httperr.Write(w, r, errNotOutlook)
		return ids.UserID{}, capture.FileSeat{}, false
	}
	if h.Blob == nil {
		httperr.NotImplementedBecause(w, r, "This installation stores no objects, so it cannot keep an uploaded file.")
		return ids.UserID{}, capture.FileSeat{}, false
	}
	userID, ok := h.Caller(w, r)
	if !ok {
		return userID, capture.FileSeat{}, false
	}
	stored, err := seat(r.Context(), userID)
	if err != nil {
		h.fail(w, r, err)
		return userID, stored, false
	}
	return userID, stored, true
}

// UploadConnectorHistoryFile stores an uploaded data file and previews it.
func (h Handler) UploadConnectorHistoryFile(w http.ResponseWriter, r *http.Request, provider commonapi.CaptureProvider, params captureapi.UploadConnectorHistoryFileParams) {
	mailbox := capture.MailboxNamed(string(provider), params.ConnectionId)
	h.upload(w, r, "UploadConnectorHistoryFile", provider, h.memberSeat(mailbox), h.memberReplace(mailbox))
}

// UploadSharedMailboxHistoryFile stores an admin's data file for a shared mailbox.
func (h Handler) UploadSharedMailboxHistoryFile(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	h.upload(w, r, "UploadSharedMailboxHistoryFile", "", h.sharedSeat(ids.UUID(id)), h.sharedReplace(ids.UUID(id)))
}

func (h Handler) upload(w http.ResponseWriter, r *http.Request, op string, provider commonapi.CaptureProvider, seatOf seatFunc, replaceOf replaceFunc) {
	userID, seat, ok := h.ready(w, r, op, provider, seatOf)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := auth.RequireHuman(ctx); err != nil {
		httperr.Write(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, Ceiling)
	// upload:route /v1/connectors/{provider}/backfill/file, /v1/shared-mailboxes/{id}/backfill/file
	// granted their ceiling in
	// compose.uploadCeilings; the bound is the MaxBytesReader above.
	//nolint:gosec // G120: the bound is the MaxBytesReader above; this argument is the spill threshold.
	if err := r.ParseMultipartForm(Spill); err != nil {
		httperr.Write(w, r, httperr.MultipartRefusal(err, Ceiling))
		return
	}
	// A body past the spill threshold lands in temporary files that closing the
	// part does not remove, and nothing else removes them on this route.
	defer func() {
		if err := r.MultipartForm.RemoveAll(); err != nil {
			h.Log.WarnContext(ctx, "removing the upload's temporary files", "err", err)
		}
	}()
	file, header, err := r.FormFile("file")
	if err != nil {
		httperr.Write(w, r, httperr.Validation("file", "missing", "Attach the Outlook data file as `file`."))
		return
	}
	defer func() {
		if err := file.Close(); err != nil {
			h.Log.WarnContext(ctx, "closing the uploaded data file", "err", err)
		}
	}()
	// The upload took time, and a run may have started on the member's file
	// meanwhile. Store clears the old file only while no run is live, under the lock a start takes.
	out, err := Store(ctx, h.Blob, h.Ledger, userID, seat, file, header.Size, path.Base(httperr.MultipartFilename(header)), func(ctx context.Context, wipe func(context.Context) error) error {
		return replaceOf(ctx, userID, wipe)
	})
	if err != nil {
		h.storeFailed(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// storeFailed answers a failed upload. A live run or a refused caller comes
// from the replace step and keeps the history run's answer; the rest is the file's.
func (h Handler) storeFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, capture.ErrBackfillRunning) || errors.Is(err, apperrors.ErrPermissionDenied) {
		h.fail(w, r, err)
		return
	}
	WriteError(w, r, h.Log, err)
}

// StartConnectorHistoryFile opens a history run over a stored file.
func (h Handler) StartConnectorHistoryFile(w http.ResponseWriter, r *http.Request, provider commonapi.CaptureProvider, params captureapi.StartConnectorHistoryFileParams) {
	mailbox := capture.MailboxNamed(string(provider), params.ConnectionId)
	h.start(w, r, "StartConnectorHistoryFile", provider, h.memberSeat(mailbox),
		func(ctx context.Context, userID ids.UserID, source json.RawMessage, estimate connector.BackfillEstimate, stored func(context.Context) error, enqueue capture.EnqueueBackfill) (capture.BackfillRun, error) {
			return h.Registry.StartFileBackfill(ctx, mailbox, userID, source, estimate, stored, enqueue)
		})
}

// StartSharedMailboxHistoryFile opens a history run over a stored file on a shared mailbox.
func (h Handler) StartSharedMailboxHistoryFile(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	h.start(w, r, "StartSharedMailboxHistoryFile", "", h.sharedSeat(ids.UUID(id)),
		func(ctx context.Context, userID ids.UserID, source json.RawMessage, estimate connector.BackfillEstimate, stored func(context.Context) error, enqueue capture.EnqueueBackfill) (capture.BackfillRun, error) {
			return h.Registry.StartSharedFileBackfill(ctx, ids.UUID(id), userID, source, estimate, stored, enqueue)
		})
}

func (h Handler) start(w http.ResponseWriter, r *http.Request, op string, provider commonapi.CaptureProvider, seatOf seatFunc, begin beginFunc) {
	userID, seat, ok := h.ready(w, r, op, provider, seatOf)
	if !ok {
		return
	}
	var req commonapi.StartHistoryFileRequest
	if err := httperr.DecodeOrRefusal(w, r, &req); err != nil {
		httperr.Write(w, r, err)
		return
	}
	source, estimate, err := Source(r.Context(), h.Blob, Prefix(seat.Workspace, userID), req)
	if err != nil {
		WriteError(w, r, h.Log, err)
		return
	}
	prefix := Prefix(seat.Workspace, userID)
	run, err := h.Schedule(r.Context(), func(ctx context.Context, enqueue capture.EnqueueBackfill) (capture.BackfillRun, error) {
		stored := func(ctx context.Context) error { return Present(ctx, h.Blob, prefix, req.FileRef) }
		return begin(ctx, userID, source, estimate, stored, enqueue)
	})
	if errors.Is(err, ErrFileGone) {
		WriteError(w, r, h.Log, err)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusAccepted, h.Status(&run))
}

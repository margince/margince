// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package historyfile takes an Outlook data file as past email: it receives the
// upload, offers its folders, and starts the import that reads it.
package historyfile

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handler serves the two operations of a file import. The history run owns
// who the caller is and how a run is scheduled and answered. That comes in
// through the funcs, so a file run answers as a window run does.
type Handler struct {
	Registry *capture.Registry
	Blob     blobstore.Store
	Log      *slog.Logger

	Wired    func(w http.ResponseWriter, r *http.Request, op string) bool
	Caller   func(w http.ResponseWriter, r *http.Request) (ids.UserID, bool)
	Schedule func(ctx context.Context, start func(context.Context, capture.EnqueueBackfill) (capture.BackfillRun, error)) (capture.BackfillRun, error)
	Fail     func(w http.ResponseWriter, r *http.Request, err error)
	Status   func(run *capture.BackfillRun) crmcontracts.BackfillStatus
	// Seat decides whether the member may import a file now. Left nil it is
	// the registry's check, which needs the database, so a test replaces it.
	Seat func(ctx context.Context, mailbox capture.Mailbox, userID ids.UserID) (capture.FileSeat, error)
}

func (h Handler) seat(ctx context.Context, mailbox capture.Mailbox, userID ids.UserID) (capture.FileSeat, error) {
	if h.Seat != nil {
		return h.Seat(ctx, mailbox, userID)
	}
	return h.Registry.SeatForFileImport(ctx, mailbox, userID)
}

// replace clears the member's file under the lock a start takes. A test seat
// stands in for the registry, which needs the database.
func (h Handler) replace(ctx context.Context, mailbox capture.Mailbox, userID ids.UserID, clear func(context.Context) error) error {
	if h.Seat != nil {
		if _, err := h.Seat(ctx, mailbox, userID); err != nil {
			return err
		}
		return clear(ctx)
	}
	return h.Registry.ReplaceFile(ctx, mailbox, userID, clear)
}

func (h Handler) ready(w http.ResponseWriter, r *http.Request, op string, provider crmcontracts.CaptureProvider, mailbox capture.Mailbox) (ids.UserID, capture.FileSeat, bool) {
	if h.Wired == nil || !h.Wired(w, r, op) {
		if h.Wired == nil {
			httperr.NotImplemented(w, r, op)
		}
		return ids.UserID{}, capture.FileSeat{}, false
	}
	if string(provider) != Mailbox {
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "connector_unsupported",
			Detail: "An Outlook data file imports only into a connected Outlook mailbox.",
		})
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
	seat, err := h.seat(r.Context(), mailbox, userID)
	if err != nil {
		h.Fail(w, r, err)
		return userID, seat, false
	}
	return userID, seat, true
}

// UploadConnectorHistoryFile stores an uploaded data file and previews it.
func (h Handler) UploadConnectorHistoryFile(w http.ResponseWriter, r *http.Request, provider crmcontracts.CaptureProvider, params crmcontracts.UploadConnectorHistoryFileParams) {
	mailbox := capture.MailboxNamed(string(provider), params.ConnectionId)
	userID, seat, ok := h.ready(w, r, "UploadConnectorHistoryFile", provider, mailbox)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := auth.RequireHuman(ctx); err != nil {
		httperr.Write(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, Ceiling)
	// upload:route /v1/connectors/{provider}/backfill/file granted its ceiling in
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
	out, err := Store(ctx, h.Blob, userID, seat, file, header.Size, path.Base(httperr.MultipartFilename(header)), func(ctx context.Context, clear func(context.Context) error) error {
		return h.replace(ctx, mailbox, userID, clear)
	})
	if errors.Is(err, capture.ErrBackfillRunning) {
		h.Fail(w, r, err)
		return
	}
	if err != nil {
		WriteError(w, r, h.Log, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// StartConnectorHistoryFile opens a history run over a stored file.
func (h Handler) StartConnectorHistoryFile(w http.ResponseWriter, r *http.Request, provider crmcontracts.CaptureProvider, params crmcontracts.StartConnectorHistoryFileParams) {
	mailbox := capture.MailboxNamed(string(provider), params.ConnectionId)
	userID, seat, ok := h.ready(w, r, "StartConnectorHistoryFile", provider, mailbox)
	if !ok {
		return
	}
	var req crmcontracts.StartHistoryFileRequest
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
		return h.Registry.StartFileBackfill(ctx, mailbox, userID, source, estimate, stored, enqueue)
	})
	if errors.Is(err, ErrFileGone) {
		WriteError(w, r, h.Log, err)
		return
	}
	if err != nil {
		h.Fail(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusAccepted, h.Status(&run))
}

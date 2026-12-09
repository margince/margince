// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Importing an Outlook data file as a mailbox's past email. The upload stores
// and previews the file. The start opens a normal history run over it.
// Progress and cancel are the history run's own operations.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	historyFileKind = "history-file"
	// historyFileSpill is the multipart parse's in-memory threshold, far below
	// the ceiling so the parse spills to disk rather than holding the upload.
	historyFileSpill = 1 << 20
	// historyFileCeiling adds the form's framing to the file cap, so a file at
	// the cap fits.
	historyFileCeiling = pstimport.MaxFileBytes + historyFileSpill
	historyFileMailbox = "graph"
)

// historyFileIndex is what the upload read of the file, kept beside it so a
// start needs no second read of gigabytes.
type historyFileIndex struct {
	Name    string             `json:"name"`
	Size    int64              `json:"size"`
	Folders []historyFileEntry `json:"folders"`
}

type historyFileEntry struct {
	ID       uint64 `json:"id"`
	Path     string `json:"path"`
	Messages int    `json:"messages"`
}

func (x historyFileIndex) folders() []pstimport.Folder {
	out := make([]pstimport.Folder, len(x.Folders))
	for i, f := range x.Folders {
		out[i] = pstimport.Folder{ID: f.ID, Path: f.Path, Messages: f.Messages}
	}
	return out
}

// historyFilePrefix is one member's place in the store. A member keeps one
// file, so an upload clears it, and a ref only resolves under its own member.
func historyFilePrefix(ws ids.UUID, user ids.UserID) string {
	return blobstore.WorkspaceKey(ids.From[ids.WorkspaceKind](ws), historyFileKind, user.String()) + "/"
}

func (h backfillHandlers) historyFileReady(w http.ResponseWriter, r *http.Request, op string, provider crmcontracts.CaptureProvider, mailbox capture.Mailbox) (ids.UserID, capture.FileSeat, bool) {
	if !h.backfillWired(w, r, op) {
		return ids.UserID{}, capture.FileSeat{}, false
	}
	if string(provider) != historyFileMailbox {
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: codeConnectorUnsupported,
			Detail: "An Outlook data file imports only into a connected Outlook mailbox.",
		})
		return ids.UserID{}, capture.FileSeat{}, false
	}
	if h.blob == nil {
		httperr.NotImplementedBecause(w, r, "This installation stores no objects, so it cannot keep an uploaded file.")
		return ids.UserID{}, capture.FileSeat{}, false
	}
	userID, ok := h.caller(w, r)
	if !ok {
		return userID, capture.FileSeat{}, false
	}
	seat, err := h.registry.SeatForFileImport(r.Context(), mailbox, userID)
	if err != nil {
		h.writeBackfillError(w, r, err)
		return userID, seat, false
	}
	return userID, seat, true
}

func (h backfillHandlers) UploadConnectorHistoryFile(w http.ResponseWriter, r *http.Request, provider crmcontracts.CaptureProvider, params crmcontracts.UploadConnectorHistoryFileParams) {
	userID, seat, ok := h.historyFileReady(w, r, "UploadConnectorHistoryFile", provider, capture.MailboxNamed(string(provider), params.ConnectionId))
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, historyFileCeiling)
	// upload:route /v1/connectors/{provider}/backfill/file granted its ceiling in
	// compose.uploadCeilings; the bound is the MaxBytesReader above.
	//nolint:gosec // G120: the bound is the MaxBytesReader above; this argument is the spill threshold.
	if err := r.ParseMultipartForm(historyFileSpill); err != nil {
		httperr.Write(w, r, httperr.MultipartRefusal(err, historyFileCeiling))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httperr.Write(w, r, httperr.Validation("file", "missing", "Attach the Outlook data file as `file`."))
		return
	}
	ctx := r.Context()
	defer func() {
		if err := file.Close(); err != nil {
			h.log.WarnContext(ctx, "closing the uploaded data file", "err", err)
		}
	}()
	out, err := h.storeHistoryFile(ctx, userID, seat, file, header.Size, path.Base(httperr.MultipartFilename(header)))
	if err != nil {
		h.writeHistoryFileError(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// storeHistoryFile reads the file, refuses it before anything is stored, and
// then replaces the member's previous file with it.
func (h backfillHandlers) storeHistoryFile(ctx context.Context, userID ids.UserID, seat capture.FileSeat, file io.ReaderAt, size int64, name string) (crmcontracts.HistoryFilePreview, error) {
	if size > pstimport.MaxFileBytes {
		return crmcontracts.HistoryFilePreview{}, httperr.BodyTooLargeRefusal(
			"The file exceeds the " + strconv.FormatInt(pstimport.MaxFileBytes>>20, 10) + " MiB limit. Export part of the mailbox and import it in pieces.")
	}
	folders, err := readHistoryFolders(file, size)
	if err != nil {
		return crmcontracts.HistoryFilePreview{}, err
	}
	index := historyFileIndex{Name: name, Size: size}
	for _, f := range folders {
		index.Folders = append(index.Folders, historyFileEntry{ID: f.ID, Path: f.Path, Messages: f.Messages})
	}
	meta, err := json.Marshal(index)
	if err != nil {
		return crmcontracts.HistoryFilePreview{}, err
	}
	prefix, ref := historyFilePrefix(seat.Workspace, userID), ids.NewV7().String()
	if _, err := h.blob.DeletePrefix(ctx, prefix); err != nil {
		return crmcontracts.HistoryFilePreview{}, fmt.Errorf("clearing the previous data file: %w", err)
	}
	if err := h.blob.Put(ctx, prefix+ref+".pst", io.NewSectionReader(file, 0, size), size, "application/vnd.ms-outlook"); err != nil {
		return crmcontracts.HistoryFilePreview{}, fmt.Errorf("storing the data file: %w", err)
	}
	if err := h.blob.Put(ctx, prefix+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"); err != nil {
		return crmcontracts.HistoryFilePreview{}, errors.Join(fmt.Errorf("storing the data file index: %w", err), h.dropHistoryFile(ctx, prefix))
	}
	return historyFilePreview(ref, index, nil), nil
}

func (h backfillHandlers) dropHistoryFile(ctx context.Context, prefix string) error {
	_, err := h.blob.DeletePrefix(ctx, prefix)
	return err
}

// readHistoryFolders opens the file and lists its folders, translating the
// reader's refusals into the ones the import tells a person.
func readHistoryFolders(file io.ReaderAt, size int64) ([]pstimport.Folder, error) {
	rd, err := pstfile.Open(file, size, pstfile.Limits{})
	if err != nil {
		return nil, translatePST(err)
	}
	listed, err := rd.Folders()
	if err != nil {
		return nil, translatePST(err)
	}
	return pstFolders(listed), nil
}

// historyFilePreview is the wire view of an index, with the chosen folders
// marked, or the default selection when none are chosen.
func historyFilePreview(ref string, x historyFileIndex, chosen []uint64) crmcontracts.HistoryFilePreview {
	all := x.folders()
	plan := pstimport.Plan(all, chosen)
	selected := map[uint64]bool{}
	for _, f := range plan {
		selected[f.ID] = true
	}
	out := crmcontracts.HistoryFilePreview{
		FileRef: ref, FileName: x.Name, SizeBytes: x.Size, SelectedMessages: pstimport.Total(plan),
		Folders: make([]crmcontracts.HistoryFileFolder, 0, len(all)),
	}
	for _, f := range all {
		out.TotalMessages += f.Messages
		out.Folders = append(out.Folders, crmcontracts.HistoryFileFolder{
			Id: strconv.FormatUint(f.ID, 10), Path: f.Path, Messages: f.Messages, Selected: selected[f.ID],
		})
	}
	return out
}

func (h backfillHandlers) writeHistoryFileError(w http.ResponseWriter, r *http.Request, err error) {
	if refusal, ok := pstimport.RefusalOf(err); ok {
		httperr.Write(w, r, &httperr.DetailedError{Status: refusal.Status, Code: refusal.Code, Detail: refusal.Detail})
		return
	}
	if _, ok := errors.AsType[*httperr.DetailedError](err); ok {
		httperr.Write(w, r, err)
		return
	}
	h.log.ErrorContext(r.Context(), "history file", "err", err)
	httperr.Write(w, r, &httperr.DetailedError{
		Status: http.StatusInternalServerError, Code: "history_file_failed",
		Detail: "The data file could not be stored, so nothing was started. Try again.",
	})
}

func (h backfillHandlers) StartConnectorHistoryFile(w http.ResponseWriter, r *http.Request, provider crmcontracts.CaptureProvider, params crmcontracts.StartConnectorHistoryFileParams) {
	userID, seat, ok := h.historyFileReady(w, r, "StartConnectorHistoryFile", provider, capture.MailboxNamed(string(provider), params.ConnectionId))
	if !ok {
		return
	}
	var req crmcontracts.StartHistoryFileRequest
	if err := httperr.DecodeOrRefusal(w, r, &req); err != nil {
		httperr.Write(w, r, err)
		return
	}
	source, estimate, err := h.historyFileSource(r.Context(), historyFilePrefix(seat.Workspace, userID), req)
	if err != nil {
		h.writeHistoryFileError(w, r, err)
		return
	}
	run, err := h.scheduled(r.Context(), func(ctx context.Context, enqueue capture.EnqueueBackfill) (capture.BackfillRun, error) {
		return h.registry.StartFileBackfill(ctx, capture.MailboxNamed(string(provider), params.ConnectionId), userID, source, estimate, enqueue)
	})
	if errors.Is(err, errBackfillEnqueue) {
		h.log.ErrorContext(r.Context(), "history file: enqueue", "err", err)
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusInternalServerError, Code: "backfill_enqueue_failed",
			Detail: "The import could not be scheduled, so nothing was started. Try again.",
		})
		return
	}
	if err != nil {
		h.writeBackfillError(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusAccepted, h.statusPayload(&run))
}

// historyFileSource checks the request against the stored index and builds
// the run's source and its progress denominator.
func (h backfillHandlers) historyFileSource(ctx context.Context, prefix string, req crmcontracts.StartHistoryFileRequest) (json.RawMessage, connector.BackfillEstimate, error) {
	missing := httperr.Validation("file_ref", "file_missing", "No uploaded file has this reference. Upload the file again.")
	if _, err := ids.Parse(req.FileRef); err != nil {
		return nil, connector.BackfillEstimate{}, missing
	}
	body, _, err := h.blob.Get(ctx, prefix+req.FileRef+".json")
	if errors.Is(err, blobstore.ErrNotFound) {
		return nil, connector.BackfillEstimate{}, missing
	}
	if err != nil {
		return nil, connector.BackfillEstimate{}, err
	}
	defer closeQuietly(body)
	var index historyFileIndex
	if err := json.NewDecoder(body).Decode(&index); err != nil {
		return nil, connector.BackfillEstimate{}, fmt.Errorf("reading the data file index: %w", err)
	}
	var requested []string
	if req.FolderIds != nil {
		requested = *req.FolderIds
	}
	chosen := make([]uint64, 0, len(requested))
	for _, s := range requested {
		id, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return nil, connector.BackfillEstimate{}, httperr.Validation("folder_ids", "folder_unknown", "Folder "+s+" is not a folder id of this file.")
		}
		chosen = append(chosen, id)
	}
	if bad := pstimport.Unknown(index.folders(), chosen); len(bad) > 0 {
		return nil, connector.BackfillEstimate{}, httperr.Validation("folder_ids", "folder_unknown", "The file holds no folder with messages for id "+strconv.FormatUint(bad[0], 10)+".")
	}
	plan := pstimport.Plan(index.folders(), chosen)
	if len(plan) == 0 {
		return nil, connector.BackfillEstimate{}, httperr.Validation("folder_ids", "folder_unknown", "The selection holds no messages to import.")
	}
	chosenIDs := make([]uint64, len(plan))
	for i, f := range plan {
		chosenIDs[i] = f.ID
	}
	src, err := json.Marshal(pstimport.Source{File: prefix + req.FileRef + ".pst", Name: index.Name, Folders: chosenIDs})
	return src, connector.BackfillEstimate{Messages: pstimport.Total(plan)}, err
}

// closeQuietly closes a stream that was only read. A failed close of a read
// leaves nothing to undo, so it is logged and not returned.
func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("closing a read stream failed", "err", err)
	}
}

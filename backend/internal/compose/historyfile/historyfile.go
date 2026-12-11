// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

// Package historyfile imports an Outlook data file as a mailbox's past email.
// The upload stores and previews the file. The start opens a normal history
// run over it. Progress and cancel are the history run's own operations.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/storedobjects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	kind = "history-file"
	// Spill is the multipart parse's in-memory threshold, far below
	// the ceiling so the parse spills to disk rather than holding the upload.
	Spill = 1 << 20
	// Ceiling adds the form's framing to the file cap, so a file at
	// the cap fits.
	Ceiling = pstimport.MaxFileBytes + Spill
	// Mailbox is the only mail provider a file can be imported into.
	Mailbox = "graph"
)

// stored is what the upload read of the file, kept beside it so a
// start needs no second read of gigabytes.
type stored struct {
	// Roles is 1 once the index carries folder roles. An older index
	// has none, so a default selection over it would read Deleted Items.
	Roles   int     `json:"roles,omitempty"`
	Name    string  `json:"name"`
	Size    int64   `json:"size"`
	Folders []entry `json:"folders"`
}

type entry struct {
	ID       uint64 `json:"id"`
	Path     string `json:"path"`
	Messages int    `json:"messages"`
	Special  string `json:"special,omitempty"`
}

func (x stored) folders() []pstimport.Folder {
	out := make([]pstimport.Folder, len(x.Folders))
	for i, f := range x.Folders {
		out[i] = pstimport.Folder{ID: f.ID, Path: f.Path, Messages: f.Messages, Special: f.Special}
	}
	return out
}

// Prefix is one member's place in the store. A member keeps one
// file, so an upload clears it, and a ref only resolves under its own member.
func Prefix(ws ids.UUID, user ids.UserID) string {
	return blobstore.WorkspaceKey(ids.From[ids.WorkspaceKind](ws), kind, user.String()) + "/"
}

// Ledger declares a key provisional before its bytes are put, so the reaper
// can remove a file no run ever started over.
type Ledger interface {
	Record(ctx context.Context, kind storedobjects.Kind, key string) error
}

// ErrFileGone says the file a start named was replaced or never stored.
var ErrFileGone = errors.New("historyfile: no stored file has this reference")

// Present says whether the file a start names is still stored. A start asks it
// while it holds the member's file lock, which a replace also holds.
func Present(ctx context.Context, blob blobstore.Store, prefix, ref string) error {
	body, _, err := blob.Get(ctx, prefix+ref+".json")
	if errors.Is(err, blobstore.ErrNotFound) {
		return ErrFileGone
	}
	if err != nil {
		return err
	}
	closeQuietly(body)
	return nil
}

// Store reads the file, refuses it before anything is stored, and
// then replaces the member's previous file with it. A nil ledger records
// nothing, which only a test without a database relies on. replace runs the clearing
// of the previous file while no run is live, so a run cannot lose its source.
func Store(ctx context.Context, blob blobstore.Store, ledger Ledger, userID ids.UserID, seat capture.FileSeat, file io.ReaderAt, size int64, name string, replace func(context.Context, func(context.Context) error) error) (crmcontracts.HistoryFilePreview, error) {
	if size > pstimport.MaxFileBytes {
		return crmcontracts.HistoryFilePreview{}, httperr.BodyTooLargeRefusal(
			"The file exceeds the " + strconv.FormatInt(pstimport.MaxFileBytes>>20, 10) + " MiB limit. Export part of the mailbox and import it in pieces.")
	}
	folders, err := readFolders(file, size)
	if err != nil {
		return crmcontracts.HistoryFilePreview{}, err
	}
	idx := stored{Roles: 1, Name: name, Size: size}
	for _, f := range folders {
		idx.Folders = append(idx.Folders, entry{ID: f.ID, Path: f.Path, Messages: f.Messages, Special: f.Special})
	}
	meta, err := json.Marshal(idx)
	if err != nil {
		return crmcontracts.HistoryFilePreview{}, err
	}
	return put(ctx, blob, ledger, Prefix(seat.Workspace, userID), file, size, idx, meta, replace)
}

// put replaces the stored file with the read one, once replace allows it.
func put(ctx context.Context, blob blobstore.Store, ledger Ledger, prefix string, file io.ReaderAt, size int64, idx stored, meta []byte, replace func(context.Context, func(context.Context) error) error) (crmcontracts.HistoryFilePreview, error) {
	ref := ids.NewV7().String()
	for _, key := range []string{prefix + ref + ".pst", prefix + ref + ".json"} {
		if ledger == nil {
			break
		}
		if err := ledger.Record(ctx, storedobjects.KindHistoryFile, key); err != nil {
			return crmcontracts.HistoryFilePreview{}, fmt.Errorf("declaring the data file: %w", err)
		}
	}
	if err := replace(ctx, func(ctx context.Context) error {
		if err := drop(ctx, blob, prefix); err != nil {
			return fmt.Errorf("clearing the previous data file: %w", err)
		}
		return nil
	}); err != nil {
		return crmcontracts.HistoryFilePreview{}, err
	}
	if err := blob.Put(ctx, prefix+ref+".pst", io.NewSectionReader(file, 0, size), size, "application/vnd.ms-outlook"); err != nil {
		return crmcontracts.HistoryFilePreview{}, fmt.Errorf("storing the data file: %w", err)
	}
	if err := blob.Put(ctx, prefix+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"); err != nil {
		return crmcontracts.HistoryFilePreview{}, errors.Join(fmt.Errorf("storing the data file index: %w", err), drop(ctx, blob, prefix))
	}
	return preview(ref, idx, nil), nil
}

func drop(ctx context.Context, blob blobstore.Store, prefix string) error {
	_, err := blob.DeletePrefix(ctx, prefix)
	return err
}

// readFolders opens the file and lists its folders, translating the
// reader's refusals into the ones the import tells the contact.
func readFolders(file io.ReaderAt, size int64) ([]pstimport.Folder, error) {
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

// preview is the wire view of a stored index, with the chosen folders
// marked, or the default selection when none are chosen.
func preview(ref string, x stored, chosen []uint64) crmcontracts.HistoryFilePreview {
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

func fileMissing() error {
	return httperr.Validation("file_ref", "file_missing", "No uploaded file has this reference. Upload the file again.")
}

// Source checks the request against the stored index and builds
// the run's source and its progress denominator.
func Source(ctx context.Context, blob blobstore.Store, prefix string, req crmcontracts.StartHistoryFileRequest) (json.RawMessage, connector.BackfillEstimate, error) {
	missing := fileMissing()
	if _, err := ids.Parse(req.FileRef); err != nil {
		return nil, connector.BackfillEstimate{}, missing
	}
	body, _, err := blob.Get(ctx, prefix+req.FileRef+".json")
	if errors.Is(err, blobstore.ErrNotFound) {
		return nil, connector.BackfillEstimate{}, missing
	}
	if err != nil {
		return nil, connector.BackfillEstimate{}, err
	}
	defer closeQuietly(body)
	var idx stored
	if err := json.NewDecoder(body).Decode(&idx); err != nil {
		return nil, connector.BackfillEstimate{}, fmt.Errorf("reading the data file index: %w", err)
	}
	var requested []string
	if req.FolderIds != nil {
		requested = *req.FolderIds
	}
	if len(requested) == 0 && idx.Roles == 0 {
		return nil, connector.BackfillEstimate{}, missing
	}
	chosen := make([]uint64, 0, len(requested))
	for _, s := range requested {
		id, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return nil, connector.BackfillEstimate{}, httperr.Validation("folder_ids", "folder_unknown", "Folder "+s+" is not a folder id of this file.")
		}
		chosen = append(chosen, id)
	}
	if bad := pstimport.Unknown(idx.folders(), chosen); len(bad) > 0 {
		return nil, connector.BackfillEstimate{}, httperr.Validation("folder_ids", "folder_unknown", "The file holds no folder with messages for id "+strconv.FormatUint(bad[0], 10)+".")
	}
	plan := pstimport.Plan(idx.folders(), chosen)
	if len(plan) == 0 {
		return nil, connector.BackfillEstimate{}, httperr.Validation("folder_ids", "folder_unknown", "The selection holds no messages to import.")
	}
	chosenIDs := make([]uint64, len(plan))
	for i, f := range plan {
		chosenIDs[i] = f.ID
	}
	src, err := json.Marshal(pstimport.Source{File: prefix + req.FileRef + ".pst", Name: idx.Name, Folders: chosenIDs})
	return src, connector.BackfillEstimate{Messages: pstimport.Total(plan)}, err
}

// WriteError answers a failed upload or start. A refused file says what to do
// next, and any other fault is logged and answered as a storage failure.
func WriteError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	if errors.Is(err, ErrFileGone) {
		httperr.Write(w, r, fileMissing())
		return
	}
	if problem := Problem(err); problem != nil {
		httperr.Write(w, r, problem)
		return
	}
	if _, ok := errors.AsType[*httperr.DetailedError](err); ok {
		httperr.Write(w, r, err)
		return
	}
	log.ErrorContext(r.Context(), "history file", "err", err)
	httperr.Write(w, r, &httperr.DetailedError{
		Status: http.StatusInternalServerError, Code: "history_file_failed",
		Detail: "The data file could not be stored, so nothing was started. Try again.",
	})
}

// Problem is the answer for a file the reader refused, or nil for any other
// error. Each answer says what to do next.
func Problem(err error) error {
	switch {
	case errors.Is(err, pstimport.ErrNotPST):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "pst_not_a_pst",
			Detail: "This is not an Outlook data file. Choose a .pst file exported from Outlook.",
		}
	case errors.Is(err, pstimport.ErrANSI):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "pst_ansi",
			Detail: "This is an older ANSI data file, which cannot be read. In Outlook, create a new Outlook data file (.pst), copy the mail into it and export that.",
		}
	case errors.Is(err, pstimport.ErrFourK):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "pst_four_k_pages",
			Detail: "This data file uses the newer 4K-page format, which cannot be read yet. In Outlook, create a new Outlook data file (.pst) in the Unicode format, copy the mail into it and export that.",
		}
	case errors.Is(err, pstimport.ErrEncrypted):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "pst_encrypted",
			Detail: "This data file is password protected or encrypted. Remove the protection in Outlook and export it again.",
		}
	case errors.Is(err, pstimport.ErrDamaged):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "pst_damaged",
			Detail: "This data file is damaged. Repair it with Outlook's inbox repair tool and upload it again.",
		}
	case errors.Is(err, pstimport.ErrTooLarge):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "pst_too_many_items",
			Detail: "This data file holds more folders, messages or nesting than one import reads. Export part of the mailbox and import it in pieces.",
		}
	}
	return nil
}

// closeQuietly closes a stream that was only read. A failed close of a read
// leaves nothing to undo, so it is logged and not returned.
func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("closing a read stream failed", "err", err)
	}
}

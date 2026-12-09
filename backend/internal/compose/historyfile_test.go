// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var historyIndex = historyFileIndex{Name: "archive.pst", Size: 10, Folders: []historyFileEntry{
	{ID: 1, Path: "Top/Inbox", Messages: 3}, {ID: 2, Path: "Top/Deleted Items", Messages: 9}, {ID: 3, Path: "Top/Empty", Messages: 0},
}}

func historyHandlers(t *testing.T) (backfillHandlers, string, string) {
	t.Helper()
	blob := blobstore.NewMemory()
	meta, err := json.Marshal(historyIndex)
	require.NoError(t, err)
	ref := ids.NewV7().String()
	prefix := "ws/history-file/user/"
	require.NoError(t, blob.Put(t.Context(), prefix+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"))
	return backfillHandlers{blob: blob}, prefix, ref
}

func TestAStartReadsTheStoredIndexAndSelectsTheDefaultFolders(t *testing.T) {
	h, prefix, ref := historyHandlers(t)
	source, estimate, err := h.historyFileSource(t.Context(), prefix, crmcontracts.StartHistoryFileRequest{FileRef: ref})
	require.NoError(t, err)
	require.Equal(t, 3, estimate.Messages, "Deleted Items and the empty folder are not read by default")
	var got pstimport.Source
	require.NoError(t, json.Unmarshal(source, &got))
	require.Equal(t, prefix+ref+".pst", got.File)
	require.Equal(t, []uint64{1}, got.Folders)
	require.Equal(t, "archive.pst", got.Name)
}

func TestAStartMayPickAFolderTheDefaultLeavesOut(t *testing.T) {
	h, prefix, ref := historyHandlers(t)
	chosen := []string{"2"}
	_, estimate, err := h.historyFileSource(t.Context(), prefix, crmcontracts.StartHistoryFileRequest{FileRef: ref, FolderIds: &chosen})
	require.NoError(t, err)
	require.Equal(t, 9, estimate.Messages)
}

func TestAStartRefusesWhatTheStoredFileDoesNotHold(t *testing.T) {
	h, prefix, ref := historyHandlers(t)
	for name, req := range map[string]crmcontracts.StartHistoryFileRequest{
		"a ref that is no id":       {FileRef: "../other"},
		"a ref no upload made":      {FileRef: ids.NewV7().String()},
		"a folder it does not hold": {FileRef: ref, FolderIds: &[]string{"99"}},
		"a folder with no mail":     {FileRef: ref, FolderIds: &[]string{"3"}},
		"a folder id that is text":  {FileRef: ref, FolderIds: &[]string{"inbox"}},
	} {
		_, _, err := h.historyFileSource(t.Context(), prefix, req)
		detailed, ok := errors.AsType[*httperr.DetailedError](err)
		require.True(t, ok, name)
		require.Equal(t, http.StatusUnprocessableEntity, detailed.Status, name)
	}
}

func TestTheUploadPreviewMarksWhatADefaultImportReads(t *testing.T) {
	out := historyFilePreview("ref", historyIndex, nil)
	require.Equal(t, 12, out.TotalMessages)
	require.Equal(t, 3, out.SelectedMessages)
	require.Equal(t, []bool{true, false, false}, []bool{out.Folders[0].Selected, out.Folders[1].Selected, out.Folders[2].Selected})
	require.Equal(t, "2", out.Folders[1].Id)
}

func TestAFileThatIsNotADataFileIsRefusedAndNothingIsStored(t *testing.T) {
	h, _, _ := historyHandlers(t)
	seat := capture.FileSeat{Workspace: ids.NewV7()}
	user := ids.From[ids.UserKind](ids.NewV7())
	body := bytes.Repeat([]byte("not an outlook file "), 100)
	_, err := h.storeHistoryFile(t.Context(), user, seat, bytes.NewReader(body), int64(len(body)), "a.pst")
	refusal, ok := pstimport.RefusalOf(err)
	require.True(t, ok, "got %v", err)
	require.Equal(t, "pst_not_a_pst", refusal.Code)
	n, err := h.blob.DeletePrefix(t.Context(), historyFilePrefix(seat.Workspace, user))
	require.NoError(t, err)
	require.Zero(t, n, "a refused file leaves nothing in the store")
}

func TestAFileOverTheCapIsRefusedWith413BeforeItIsRead(t *testing.T) {
	h, _, _ := historyHandlers(t)
	_, err := h.storeHistoryFile(t.Context(), ids.UserID{}, capture.FileSeat{}, bytes.NewReader(nil), pstimport.MaxFileBytes+1, "big.pst")
	detailed, ok := errors.AsType[*httperr.DetailedError](err)
	require.True(t, ok)
	require.Equal(t, http.StatusRequestEntityTooLarge, detailed.Status)
}

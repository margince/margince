// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var historyIndex = stored{Roles: 1, Name: "archive.pst", Size: 10, Folders: []entry{
	{ID: 1, Path: "Top/Inbox", Messages: 3}, {ID: 2, Path: "Top/Gelöschte Elemente", Messages: 9, Special: pstimport.Deleted}, {ID: 3, Path: "Top/Empty", Messages: 0},
}}

func historyHandlers(t *testing.T) (blobstore.Store, string, string) {
	t.Helper()
	blob := blobstore.NewMemory()
	meta, err := json.Marshal(historyIndex)
	noErr(t, err)
	ref := ids.NewV7().String()
	prefix := "ws/history-file/user/"
	noErr(t, blob.Put(t.Context(), prefix+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"))
	return blob, prefix, ref
}

func TestAStartReadsTheStoredIndexAndSelectsTheDefaultFolders(t *testing.T) {
	blob, prefix, ref := historyHandlers(t)
	source, estimate, err := Source(t.Context(), blob, prefix, crmcontracts.StartHistoryFileRequest{FileRef: ref})
	noErr(t, err)
	eq(t, 3, estimate.Messages, "the deleted folder and the empty folder are not read by default")
	var got pstimport.Source
	noErr(t, json.Unmarshal(source, &got))
	eq(t, prefix+ref+".pst", got.File)
	eq(t, []uint64{1}, got.Folders)
	eq(t, "archive.pst", got.Name)
}

func TestAnIndexWithoutRolesRefusesADefaultSelection(t *testing.T) {
	blob := blobstore.NewMemory()
	legacy := historyIndex
	legacy.Roles = 0
	meta, err := json.Marshal(legacy)
	noErr(t, err)
	ref := ids.NewV7().String()
	prefix := "ws/history-file/user/"
	noErr(t, blob.Put(t.Context(), prefix+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"))
	_, _, err = Source(t.Context(), blob, prefix, crmcontracts.StartHistoryFileRequest{FileRef: ref})
	if err == nil {
		t.Fatal("a default selection over an index without roles must be refused")
	}
	chosen := []string{"1"}
	_, _, err = Source(t.Context(), blob, prefix, crmcontracts.StartHistoryFileRequest{FileRef: ref, FolderIds: &chosen})
	noErr(t, err)
}

func TestAStartMayPickAFolderTheDefaultLeavesOut(t *testing.T) {
	blob, prefix, ref := historyHandlers(t)
	chosen := []string{"2"}
	_, estimate, err := Source(t.Context(), blob, prefix, crmcontracts.StartHistoryFileRequest{FileRef: ref, FolderIds: &chosen})
	noErr(t, err)
	eq(t, 9, estimate.Messages)
}

func TestAStartRefusesWhatTheStoredFileDoesNotHold(t *testing.T) {
	blob, prefix, ref := historyHandlers(t)
	for name, req := range map[string]crmcontracts.StartHistoryFileRequest{
		"a ref that is no id":       {FileRef: "../other"},
		"a ref no upload made":      {FileRef: ids.NewV7().String()},
		"a folder it does not hold": {FileRef: ref, FolderIds: &[]string{"99"}},
		"a folder with no mail":     {FileRef: ref, FolderIds: &[]string{"3"}},
		"a folder id that is text":  {FileRef: ref, FolderIds: &[]string{"inbox"}},
	} {
		_, _, err := Source(t.Context(), blob, prefix, req)
		detailed, ok := errors.AsType[*httperr.DetailedError](err)
		isTrue(t, ok, name)
		eq(t, http.StatusUnprocessableEntity, detailed.Status, name)
	}
}

func TestTheUploadPreviewMarksWhatADefaultImportReads(t *testing.T) {
	out := preview("ref", historyIndex, nil)
	eq(t, 12, out.TotalMessages)
	eq(t, 3, out.SelectedMessages)
	eq(t, []bool{true, false, false}, []bool{out.Folders[0].Selected, out.Folders[1].Selected, out.Folders[2].Selected})
	eq(t, "2", out.Folders[1].Id)
}

func TestAFileThatIsNotADataFileIsRefusedAndNothingIsStored(t *testing.T) {
	blob, _, _ := historyHandlers(t)
	seat := capture.FileSeat{Workspace: ids.NewV7()}
	user := ids.From[ids.UserKind](ids.NewV7())
	body := bytes.Repeat([]byte("not an outlook file "), 100)
	_, err := Store(t.Context(), blob, nil, user, seat, bytes.NewReader(body), int64(len(body)), "a.pst", runClear)
	refusal, ok := errors.AsType[*httperr.DetailedError](Problem(err))
	isTrue(t, ok, "got", err)
	eq(t, "pst_not_a_pst", refusal.Code)
	n, err := blob.DeletePrefix(t.Context(), Prefix(seat.Workspace, user))
	noErr(t, err)
	eq(t, 0, n, "a refused file leaves nothing in the store")
}

func TestAFileOverTheCapIsRefusedWith413BeforeItIsRead(t *testing.T) {
	blob, _, _ := historyHandlers(t)
	_, err := Store(t.Context(), blob, nil, ids.UserID{}, capture.FileSeat{}, bytes.NewReader(nil), pstimport.MaxFileBytes+1, "big.pst", runClear)
	detailed, ok := errors.AsType[*httperr.DetailedError](err)
	isTrue(t, ok)
	eq(t, http.StatusRequestEntityTooLarge, detailed.Status)
}

func TestEveryRefusalSaysWhatToDo(t *testing.T) {
	for err, code := range map[error]string{
		pstimport.ErrNotPST: "pst_not_a_pst", pstimport.ErrANSI: "pst_ansi", pstimport.ErrFourK: "pst_four_k_pages", pstimport.ErrEncrypted: "pst_encrypted",
		pstimport.ErrDamaged: "pst_damaged", pstimport.ErrTooLarge: "pst_too_many_items",
	} {
		got, ok := errors.AsType[*httperr.DetailedError](Problem(fmt.Errorf("opening: %w", err)))
		isTrue(t, ok)
		eq(t, code, got.Code)
		eq(t, http.StatusUnprocessableEntity, got.Status)
		isTrue(t, got.Detail != "", "detail is empty")
	}
	if Problem(errors.New("disk full")) != nil {
		t.Error("an unknown error must not become a problem")
	}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func eq[T any](t *testing.T, want, got T, msg ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("want %v, got %v %v", want, got, msg)
	}
}

func isTrue(t *testing.T, ok bool, msg ...any) {
	t.Helper()
	if !ok {
		t.Fatalf("expected true %v", msg)
	}
}

func errIs(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("want error %v, got %v", target, err)
	}
}

func runClear(ctx context.Context, wipe func(context.Context) error) error { return wipe(ctx) }

func TestAStartFindsAReplacedFileGoneAndAnswersItAsMissing(t *testing.T) {
	blob := blobstore.NewMemory()
	prefix := Prefix(ids.NewV7(), ids.From[ids.UserKind](ids.NewV7()))
	ref := ids.NewV7().String()
	errIs(t, Present(t.Context(), blob, prefix, ref), ErrFileGone)
	noErr(t, blob.Put(t.Context(), prefix+ref+".json", strings.NewReader("{}"), 2, "application/json"))
	noErr(t, Present(t.Context(), blob, prefix, ref))
	w := httptest.NewRecorder()
	WriteError(w, httptest.NewRequest(http.MethodPost, "/", nil), quietLog(), ErrFileGone)
	eq(t, http.StatusUnprocessableEntity, w.Code)
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// bothOperations runs one request through each operation of the handler and
// reports the status each one answered.
func bothOperations(h Handler, provider crmcontracts.CaptureProvider) map[string]int {
	out := map[string]int{}
	up := httptest.NewRecorder()
	h.UploadConnectorHistoryFile(up, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("")), provider, crmcontracts.UploadConnectorHistoryFileParams{})
	out["upload"] = up.Code
	st := httptest.NewRecorder()
	h.StartConnectorHistoryFile(st, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")), provider, crmcontracts.StartConnectorHistoryFileParams{})
	out["start"] = st.Code
	return out
}

func allow(http.ResponseWriter, *http.Request, string) bool { return true }

func TestAnUnwiredHandlerAnswersNotImplemented(t *testing.T) {
	got := bothOperations(Handler{Log: quietLog()}, Mailbox)
	eq(t, map[string]int{"upload": http.StatusNotImplemented, "start": http.StatusNotImplemented}, got)
}

func TestAWiredRefusalIsTheCallersAnswer(t *testing.T) {
	deny := func(w http.ResponseWriter, _ *http.Request, _ string) bool {
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	got := bothOperations(Handler{Log: quietLog(), Wired: deny}, Mailbox)
	eq(t, map[string]int{"upload": http.StatusForbidden, "start": http.StatusForbidden}, got)
}

func TestOnlyAnOutlookMailboxTakesAFile(t *testing.T) {
	got := bothOperations(Handler{Log: quietLog(), Wired: allow, Blob: blobstore.NewMemory()}, "gmail")
	eq(t, map[string]int{"upload": http.StatusUnprocessableEntity, "start": http.StatusUnprocessableEntity}, got)
}

func TestAnInstallationWithoutAStoreCannotKeepAFile(t *testing.T) {
	got := bothOperations(Handler{Log: quietLog(), Wired: allow}, Mailbox)
	eq(t, map[string]int{"upload": http.StatusNotImplemented, "start": http.StatusNotImplemented}, got)
}

func TestACallerThatIsNotKnownEndsTheRequestBeforeAnythingIsRead(t *testing.T) {
	asked := 0
	h := Handler{
		Log: quietLog(), Wired: allow, Blob: blobstore.NewMemory(),
		Caller: func(w http.ResponseWriter, _ *http.Request) (ids.UserID, bool) {
			asked++
			w.WriteHeader(http.StatusUnauthorized)
			return ids.UserID{}, false
		},
	}
	got := bothOperations(h, Mailbox)
	eq(t, map[string]int{"upload": http.StatusUnauthorized, "start": http.StatusUnauthorized}, got)
	eq(t, 2, asked)
}

func TestAFaultThatIsNoRefusalIsLoggedAndAnsweredAsAStorageFailure(t *testing.T) {
	w := httptest.NewRecorder()
	WriteError(w, httptest.NewRequest(http.MethodPost, "/", nil), quietLog(), errors.New("disk full"))
	eq(t, http.StatusInternalServerError, w.Code)
	isTrue(t, strings.Contains(w.Body.String(), "history_file_failed"), w.Body.String())
}

func TestAReaderRefusalAndAnAnswerAlreadyShapedAreWrittenAsTheyAre(t *testing.T) {
	w := httptest.NewRecorder()
	WriteError(w, httptest.NewRequest(http.MethodPost, "/", nil), quietLog(), pstimport.ErrANSI)
	eq(t, http.StatusUnprocessableEntity, w.Code)
	isTrue(t, strings.Contains(w.Body.String(), "pst_ansi"), w.Body.String())

	_, _, err := Source(context.Background(), blobstore.NewMemory(), "p/", crmcontracts.StartHistoryFileRequest{FileRef: "../x"})
	w = httptest.NewRecorder()
	WriteError(w, httptest.NewRequest(http.MethodPost, "/", nil), quietLog(), err)
	eq(t, http.StatusUnprocessableEntity, w.Code)
}

func TestAFileTheReaderRefusesEndsTheRunAndKeepsTheReason(t *testing.T) {
	for _, from := range []error{pstfile.ErrNotPST, pstfile.ErrDamaged, pstfile.ErrTooLarge} {
		got := translatePST(from)
		errIs(t, got, connector.ErrSourceRefused)
	}
	plain := errors.New("transient")
	isTrue(t, translatePST(plain) == plain, "an unrelated fault passes through unchanged")
}

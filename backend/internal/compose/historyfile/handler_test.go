// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	captureapi "github.com/margince/margince/backend/internal/contracts/capture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/storedobjects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// bothOperations runs one request through each operation of the handler and
// reports the status each one answered.
func bothOperations(h Handler, provider commonapi.CaptureProvider) map[string]int {
	out := map[string]int{}
	up := httptest.NewRecorder()
	h.UploadConnectorHistoryFile(up, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("")), provider, captureapi.UploadConnectorHistoryFileParams{})
	out["upload"] = up.Code
	st := httptest.NewRecorder()
	h.StartConnectorHistoryFile(st, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")), provider, captureapi.StartConnectorHistoryFileParams{})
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

	_, _, err := Source(context.Background(), blobstore.NewMemory(), "p/", commonapi.StartHistoryFileRequest{FileRef: "../x"})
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

// seamed is a handler whose seat check and scheduling are fakes, so the
// request path runs without a database. The counters say how often each ran.
type seamed struct {
	Handler
	blob   blobstore.Store
	user   ids.UserID
	seat   capture.FileSeat
	seats  int
	failed []error
	// seatErrAt makes the n-th seat check refuse; 0 never refuses.
	seatErrAt  int
	seatErr    error
	schedErr   error
	scheduled  bool
	statusSeen bool
}

func newSeamed() *seamed {
	s := &seamed{blob: blobstore.NewMemory(), user: ids.From[ids.UserKind](ids.NewV7()), seat: capture.FileSeat{Workspace: ids.NewV7()}, seatErr: capture.ErrBackfillRunning}
	s.Handler = Handler{
		Blob: s.blob, Log: quietLog(), Wired: allow,
		Caller: func(http.ResponseWriter, *http.Request) (ids.UserID, bool) { return s.user, true },
		Seat: func(context.Context, capture.Mailbox, ids.UserID) (capture.FileSeat, error) {
			s.seats++
			if s.seatErrAt == s.seats {
				return capture.FileSeat{}, s.seatErr
			}
			return s.seat, nil
		},
		Fail: func(w http.ResponseWriter, _ *http.Request, err error) {
			s.failed = append(s.failed, err)
			w.WriteHeader(http.StatusConflict)
		},
		Schedule: func(context.Context, func(context.Context, capture.EnqueueBackfill) (capture.BackfillRun, error)) (capture.BackfillRun, error) {
			s.scheduled = true
			return capture.BackfillRun{}, s.schedErr
		},
		Status: func(*capture.BackfillRun) commonapi.BackfillStatus {
			s.statusSeen = true
			return commonapi.BackfillStatus{}
		},
	}
	return s
}

func humanRequest(body io.Reader, contentType string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", body)
	r.Header.Set("Content-Type", contentType)
	return r.WithContext(principal.WithActor(r.Context(), principal.Principal{Type: principal.PrincipalHuman}))
}

func upload(t *testing.T, field string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile(field, "archive.pst")
	noErr(t, err)
	_, err = part.Write(content)
	noErr(t, err)
	noErr(t, mw.Close())
	return &body, mw.FormDataContentType()
}

func (s *seamed) stored(t *testing.T) int {
	t.Helper()
	n, err := s.blob.DeletePrefix(t.Context(), Prefix(s.seat.Workspace, s.user))
	noErr(t, err)
	return n
}

func TestAnUploadWithoutAFileFieldIsRefusedAndStoresNothing(t *testing.T) {
	s := newSeamed()
	body, ct := upload(t, "other", []byte("x"))
	w := httptest.NewRecorder()
	s.UploadConnectorHistoryFile(w, humanRequest(body, ct), Mailbox, captureapi.UploadConnectorHistoryFileParams{})
	eq(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	eq(t, 0, s.stored(t))
}

func TestAnUploadThatIsNoDataFileIsRefusedBeforeItIsStored(t *testing.T) {
	s := newSeamed()
	body, ct := upload(t, "file", bytes.Repeat([]byte("not a data file "), 200))
	w := httptest.NewRecorder()
	s.UploadConnectorHistoryFile(w, humanRequest(body, ct), Mailbox, captureapi.UploadConnectorHistoryFileParams{})
	eq(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	isTrue(t, strings.Contains(w.Body.String(), "pst_not_a_pst"), w.Body.String())
	eq(t, 0, s.stored(t))
	eq(t, 1, s.seats, "the seat is asked before the body; the replace asks again only for a readable file")
}

func TestAnUploadIsRefusedForAnAgentAndForABodyThatIsNotAForm(t *testing.T) {
	s := newSeamed()
	body, ct := upload(t, "file", []byte("x"))
	r := httptest.NewRequest(http.MethodPost, "/", body)
	r.Header.Set("Content-Type", ct)
	agent := r.WithContext(principal.WithActor(r.Context(), principal.Principal{Type: principal.PrincipalAgent}))
	w := httptest.NewRecorder()
	s.UploadConnectorHistoryFile(w, agent, Mailbox, captureapi.UploadConnectorHistoryFileParams{})
	eq(t, http.StatusForbidden, w.Code)

	w = httptest.NewRecorder()
	s.UploadConnectorHistoryFile(w, humanRequest(strings.NewReader("plain"), "text/plain"), Mailbox, captureapi.UploadConnectorHistoryFileParams{})
	isTrue(t, w.Code >= 400 && w.Code < 500, w.Code)
}

func TestAnUploadIsRefusedWhileARunIsLive(t *testing.T) {
	s := newSeamed()
	s.seatErrAt = 1
	body, ct := upload(t, "file", []byte("x"))
	w := httptest.NewRecorder()
	s.UploadConnectorHistoryFile(w, humanRequest(body, ct), Mailbox, captureapi.UploadConnectorHistoryFileParams{})
	eq(t, http.StatusConflict, w.Code)
	eq(t, []error{s.seatErr}, s.failed)
	eq(t, 0, s.stored(t))
}

func TestAReplaceRefusedByALiveRunKeepsThePreviousFileAndStoresNothingNew(t *testing.T) {
	s := newSeamed()
	prefix := Prefix(s.seat.Workspace, s.user)
	noErr(t, s.blob.Put(t.Context(), prefix+"old.pst", strings.NewReader("x"), 1, "x"))
	refuse := func(context.Context, func(context.Context) error) error { return capture.ErrBackfillRunning }
	_, err := put(t.Context(), s.blob, nil, prefix, bytes.NewReader([]byte("y")), 1, historyIndex, []byte("{}"), refuse)
	errIs(t, err, capture.ErrBackfillRunning)
	eq(t, 1, s.stored(t), "only the previous file remains")
}

func TestAReplaceThatIsAllowedSwapsTheFile(t *testing.T) {
	s := newSeamed()
	prefix := Prefix(s.seat.Workspace, s.user)
	noErr(t, s.blob.Put(t.Context(), prefix+"old.pst", strings.NewReader("x"), 1, "x"))
	out, err := put(t.Context(), s.blob, nil, prefix, bytes.NewReader([]byte("y")), 1, historyIndex, []byte("{}"), runClear)
	noErr(t, err)
	_, _, getErr := s.blob.Get(t.Context(), prefix+"old.pst")
	errIs(t, getErr, blobstore.ErrNotFound)
	_, _, getErr = s.blob.Get(t.Context(), prefix+out.FileRef+".pst")
	noErr(t, getErr)
}

// A body past the spill threshold lands in temporary files. None may be left
// behind, whether the file is taken or refused.
func TestAnUploadLeavesNoTemporaryFilesBehind(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	s := newSeamed()
	body, ct := upload(t, "file", bytes.Repeat([]byte("p"), 2*Spill))
	w := httptest.NewRecorder()
	s.UploadConnectorHistoryFile(w, humanRequest(body, ct), Mailbox, captureapi.UploadConnectorHistoryFileParams{})
	eq(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	left, err := os.ReadDir(dir)
	noErr(t, err)
	eq(t, 0, len(left), "temporary files left in the temp directory")
}

func startBody(ref string) io.Reader {
	return strings.NewReader(`{"file_ref":"` + ref + `"}`)
}

func TestAStartOverAStoredFileSchedulesTheRunAndAnswersItsStatus(t *testing.T) {
	s := newSeamed()
	prefix := Prefix(s.seat.Workspace, s.user)
	meta, err := json.Marshal(historyIndex)
	noErr(t, err)
	ref := ids.NewV7().String()
	noErr(t, s.blob.Put(t.Context(), prefix+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"))
	w := httptest.NewRecorder()
	s.StartConnectorHistoryFile(w, humanRequest(startBody(ref), "application/json"), Mailbox, captureapi.StartConnectorHistoryFileParams{})
	eq(t, http.StatusAccepted, w.Code, w.Body.String())
	isTrue(t, s.scheduled && s.statusSeen)

	s.schedErr = errors.New("queue is down")
	w = httptest.NewRecorder()
	s.StartConnectorHistoryFile(w, humanRequest(startBody(ref), "application/json"), Mailbox, captureapi.StartConnectorHistoryFileParams{})
	eq(t, http.StatusConflict, w.Code)
	eq(t, []error{s.schedErr}, s.failed)
}

func TestAStartRefusesABodyItCannotReadAndAFileNobodyUploaded(t *testing.T) {
	s := newSeamed()
	w := httptest.NewRecorder()
	s.StartConnectorHistoryFile(w, humanRequest(strings.NewReader("{"), "application/json"), Mailbox, captureapi.StartConnectorHistoryFileParams{})
	isTrue(t, w.Code >= 400 && w.Code < 500, w.Code)
	w = httptest.NewRecorder()
	s.StartConnectorHistoryFile(w, humanRequest(startBody(ids.NewV7().String()), "application/json"), Mailbox, captureapi.StartConnectorHistoryFileParams{})
	eq(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	isTrue(t, !s.scheduled, "nothing may be scheduled for a file that is not there")
}

func TestSharedMailboxOperationsShareTheEntryChecks(t *testing.T) {
	run := func(h Handler) map[string]int {
		up, st := httptest.NewRecorder(), httptest.NewRecorder()
		h.UploadSharedMailboxHistoryFile(up, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("")), commonapi.Id{})
		h.StartSharedMailboxHistoryFile(st, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")), commonapi.Id{})
		return map[string]int{"upload": up.Code, "start": st.Code}
	}
	eq(t, map[string]int{"upload": http.StatusNotImplemented, "start": http.StatusNotImplemented}, run(Handler{Log: quietLog()}))
	unknown := func(w http.ResponseWriter, _ *http.Request) (ids.UserID, bool) {
		w.WriteHeader(http.StatusUnauthorized)
		return ids.UserID{}, false
	}
	eq(t, map[string]int{"upload": http.StatusUnauthorized, "start": http.StatusUnauthorized},
		run(Handler{Log: quietLog(), Wired: allow, Blob: blobstore.NewMemory(), Caller: unknown}))
}

func TestARefusalThatIsAnAnswerKeepsItsStatus(t *testing.T) {
	w := httptest.NewRecorder()
	Handler{Log: quietLog()}.fail(w, httptest.NewRequest(http.MethodPost, "/", nil), errNotOutlook)
	eq(t, http.StatusUnprocessableEntity, w.Code)
}

// sharedSeamed answers as an Outlook shared mailbox whose admin may import.
func sharedSeamed() *seamed {
	s := newSeamed()
	s.SharedProvider = func(context.Context, ids.UUID) (string, error) { return Mailbox, nil }
	s.SharedSeat = func(context.Context, ids.UUID, ids.UserID) (capture.FileSeat, error) {
		s.seats++
		return s.seat, nil
	}
	return s
}

func TestASharedMailboxUploadIsReadByTheSameReader(t *testing.T) {
	s := sharedSeamed()
	body, ct := upload(t, "file", bytes.Repeat([]byte("not a data file "), 200))
	w := httptest.NewRecorder()
	s.UploadSharedMailboxHistoryFile(w, humanRequest(body, ct), commonapi.Id{})
	eq(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	isTrue(t, strings.Contains(w.Body.String(), "pst_not_a_pst"), w.Body.String())
	eq(t, 1, s.seats, "the shared seat is asked before the body; the replace asks again only for a readable file")
	eq(t, 0, s.stored(t))
}

func TestASharedMailboxStartSchedulesTheRunOverAStoredFile(t *testing.T) {
	s := sharedSeamed()
	meta, err := json.Marshal(historyIndex)
	noErr(t, err)
	ref := ids.NewV7().String()
	noErr(t, s.blob.Put(t.Context(), Prefix(s.seat.Workspace, s.user)+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"))
	w := httptest.NewRecorder()
	s.StartSharedMailboxHistoryFile(w, humanRequest(startBody(ref), "application/json"), commonapi.Id{})
	eq(t, http.StatusAccepted, w.Code, w.Body.String())
	isTrue(t, s.scheduled && s.statusSeen)
}

func TestASharedMailboxThatIsNotOutlookTakesNoFile(t *testing.T) {
	s := sharedSeamed()
	s.SharedProvider = func(context.Context, ids.UUID) (string, error) { return "gmail", nil }
	body, ct := upload(t, "file", []byte("x"))
	w := httptest.NewRecorder()
	s.UploadSharedMailboxHistoryFile(w, humanRequest(body, ct), commonapi.Id{})
	eq(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	isTrue(t, strings.Contains(w.Body.String(), "connector_unsupported"), w.Body.String())
	eq(t, 0, s.seats, "the provider is checked before the seat")
}

func TestASharedMailboxRefusalIsTheCallersAnswer(t *testing.T) {
	for name, set := range map[string]func(*seamed, error){
		"lookup": func(s *seamed, err error) {
			s.SharedProvider = func(context.Context, ids.UUID) (string, error) { return "", err }
		},
		"seat": func(s *seamed, err error) {
			s.SharedSeat = func(context.Context, ids.UUID, ids.UserID) (capture.FileSeat, error) {
				return capture.FileSeat{}, err
			}
		},
	} {
		s := sharedSeamed()
		refusal := errors.New("not an admin")
		set(s, refusal)
		w := httptest.NewRecorder()
		s.StartSharedMailboxHistoryFile(w, humanRequest(startBody(ids.NewV7().String()), "application/json"), commonapi.Id{})
		eq(t, []error{refusal}, s.failed, name)
		isTrue(t, !s.scheduled, name)
	}
}

func TestAStartOverAFileReplacedMeanwhileAnswersItAsMissing(t *testing.T) {
	s := newSeamed()
	meta, err := json.Marshal(historyIndex)
	noErr(t, err)
	ref := ids.NewV7().String()
	noErr(t, s.blob.Put(t.Context(), Prefix(s.seat.Workspace, s.user)+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"))
	s.schedErr = ErrFileGone
	w := httptest.NewRecorder()
	s.StartConnectorHistoryFile(w, humanRequest(startBody(ref), "application/json"), Mailbox, captureapi.StartConnectorHistoryFileParams{})
	eq(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	eq(t, 0, len(s.failed))
}

func TestASharedMailboxReplaceAsksTheSharedSeatThenClears(t *testing.T) {
	s := sharedSeamed()
	cleared := false
	noErr(t, s.sharedReplace(ids.UUID{})(t.Context(), s.user, func(context.Context) error { cleared = true; return nil }))
	isTrue(t, cleared && s.seats == 1, cleared, s.seats)
	s.SharedSeat = func(context.Context, ids.UUID, ids.UserID) (capture.FileSeat, error) {
		return capture.FileSeat{}, capture.ErrBackfillRunning
	}
	cleared = false
	errIs(t, s.sharedReplace(ids.UUID{})(t.Context(), s.user, func(context.Context) error { cleared = true; return nil }), capture.ErrBackfillRunning)
	isTrue(t, !cleared, "a live run refuses before anything is cleared")
}

type failingLedger struct{}

func (failingLedger) Record(context.Context, storedobjects.Kind, string) error {
	return errors.New("ledger down")
}

func TestAFileWhoseKeysCannotBeDeclaredIsNotStored(t *testing.T) {
	s := newSeamed()
	prefix := Prefix(s.seat.Workspace, s.user)
	_, err := put(t.Context(), s.blob, failingLedger{}, prefix, bytes.NewReader([]byte("y")), 1, historyIndex, []byte("{}"), runClear)
	if err == nil {
		t.Fatal("want the declaration failure")
	}
	eq(t, 0, s.stored(t), "nothing is stored when the declaration failed")
}

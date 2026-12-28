// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	captureapi "github.com/margince/margince/backend/internal/contracts/capture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// flaky is a store whose chosen calls fail, so the error paths of a replace
// run without a broken disk.
type flaky struct {
	blobstore.Store
	get, deletePrefix error
	putFails          map[string]bool
}

func (f flaky) Get(ctx context.Context, key string) (io.ReadCloser, blobstore.Object, error) {
	if f.get != nil {
		return nil, blobstore.Object{}, f.get
	}
	return f.Store.Get(ctx, key)
}

func (f flaky) DeletePrefix(ctx context.Context, prefix string) (int, error) {
	if f.deletePrefix != nil {
		return 0, f.deletePrefix
	}
	return f.Store.DeletePrefix(ctx, prefix)
}

func (f flaky) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	for suffix := range f.putFails {
		if strings.HasSuffix(key, suffix) {
			return errors.New("store full")
		}
	}
	return f.Store.Put(ctx, key, r, size, contentType)
}

func TestAStartAnswersAStoreFaultAndNotAMissingFile(t *testing.T) {
	down := errors.New("store down")
	err := Present(t.Context(), flaky{Store: blobstore.NewMemory(), get: down}, "p/", ids.NewV7().String())
	errIs(t, err, down)
}

func TestAReplaceStopsOnTheFirstStoreFaultAndNamesIt(t *testing.T) {
	down := errors.New("store down")
	idx, body := historyIndex, []byte("y")
	for name, tc := range map[string]struct {
		blob flaky
		want string
	}{
		"clearing the old file": {flaky{Store: blobstore.NewMemory(), deletePrefix: down}, "clearing the previous data file"},
		"storing the file":      {flaky{Store: blobstore.NewMemory(), putFails: map[string]bool{".pst": true}}, "storing the data file"},
		"storing the index":     {flaky{Store: blobstore.NewMemory(), putFails: map[string]bool{".json": true}}, "storing the data file index"},
	} {
		_, err := put(t.Context(), tc.blob, nil, "p/", bytes.NewReader(body), 1, idx, []byte("{}"), runClear)
		isTrue(t, err != nil && strings.Contains(err.Error(), tc.want), name, err)
	}
}

func TestAnUploadRefusedForALiveRunOrACallerKeepsTheHistoryRunsAnswer(t *testing.T) {
	s := newSeamed()
	w := httptest.NewRecorder()
	s.storeFailed(w, httptest.NewRequest(http.MethodPost, "/", nil), capture.ErrBackfillRunning)
	eq(t, []error{capture.ErrBackfillRunning}, s.failed)
	w = httptest.NewRecorder()
	s.storeFailed(w, httptest.NewRequest(http.MethodPost, "/", nil), ErrFileGone)
	eq(t, http.StatusUnprocessableEntity, w.Code)
	eq(t, 1, len(s.failed))
}

func TestAMemberReplaceAsksTheSeatThenWipesAndRefusesWhenTheSeatDoes(t *testing.T) {
	s := newSeamed()
	wiped := false
	wipe := func(context.Context) error { wiped = true; return nil }
	noErr(t, s.memberReplace(capture.Mailbox{})(t.Context(), s.user, wipe))
	isTrue(t, wiped && s.seats == 1, wiped, s.seats)
	s.seatErrAt = 2
	wiped = false
	errIs(t, s.memberReplace(capture.Mailbox{})(t.Context(), s.user, wipe), s.seatErr)
	isTrue(t, !wiped, "a refused seat wipes nothing")
}

// A registry with no database refuses before it touches one, which is enough
// to run the handler's own wiring of the replace and the start.
func TestWithoutASeatTheReplaceAndTheStartGoThroughTheRegistry(t *testing.T) {
	s := sharedSeamed()
	seat, sharedSeat := s.Seat, s.SharedSeat
	s.Seat, s.SharedSeat = nil, nil
	s.Registry = capture.NewRegistry(nil, nil, nil, nil)
	s.Schedule = func(ctx context.Context, start func(context.Context, capture.EnqueueBackfill) (capture.BackfillRun, error)) (capture.BackfillRun, error) {
		return start(ctx, func(context.Context, pgx.Tx, ids.UUID) error { return nil })
	}
	wipe := func(context.Context) error { return nil }
	isTrue(t, s.memberReplace(capture.Mailbox{})(t.Context(), s.user, wipe) != nil, "no authority resolver")
	isTrue(t, s.sharedReplace(ids.NewV7())(t.Context(), s.user, wipe) != nil, "no admin caller")

	s.Seat, s.SharedSeat = seat, sharedSeat
	meta, err := json.Marshal(historyIndex)
	noErr(t, err)
	ref := ids.NewV7().String()
	noErr(t, s.blob.Put(t.Context(), Prefix(s.seat.Workspace, s.user)+ref+".json", bytes.NewReader(meta), int64(len(meta)), "application/json"))
	for name, start := range map[string]func(http.ResponseWriter, *http.Request){
		"member": func(w http.ResponseWriter, r *http.Request) {
			s.StartConnectorHistoryFile(w, r, Mailbox, captureapi.StartConnectorHistoryFileParams{})
		},
		"shared": func(w http.ResponseWriter, r *http.Request) {
			s.StartSharedMailboxHistoryFile(w, r, commonapi.Id{})
		},
	} {
		w := httptest.NewRecorder()
		start(w, humanRequest(startBody(ref), "application/json"))
		isTrue(t, w.Code >= 400 && !s.scheduled || len(s.failed) > 0, name, w.Code)
	}
}

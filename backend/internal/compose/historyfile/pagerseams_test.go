// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestThePagerRefusesASourceOrCredentialItCannotReadAndAFileThatIsGone(t *testing.T) {
	blobs := blobstore.NewMemory()
	page := NewPager(blobs)
	call := func(source, auth string) error {
		_, err := page(t.Context(), connector.Auth(auth), []byte(source), time.Time{}, "", nil)
		return err
	}
	if err := call("{", "{}"); err == nil {
		t.Error("an unreadable source must fail")
	}
	if err := call(`{"file":"k"}`, "{"); err == nil {
		t.Error("an unreadable credential bundle must fail")
	}
	if err := call(`{"file":"missing.pst"}`, "{}"); err == nil {
		t.Error("a file that is no longer stored must fail")
	}
}

// A stored file that is no data file ends the run for good.
// The refusal marks the source as refused, so the run is not retried.
func TestThePagerEndsTheRunOnAStoredFileThatIsNoDataFile(t *testing.T) {
	blobs := blobstore.NewMemory()
	junk := bytes.Repeat([]byte("not a data file "), 100)
	noErr(t, blobs.Put(t.Context(), "junk.pst", bytes.NewReader(junk), int64(len(junk)), "application/octet-stream"))
	_, err := NewPager(blobs)(t.Context(), connector.Auth("{}"), []byte(`{"file":"junk.pst"}`), time.Time{}, "", nil)
	errIs(t, err, connector.ErrSourceRefused)
}

func putFile(t *testing.T, blobs blobstore.Store, key string) {
	t.Helper()
	noErr(t, blobs.Put(t.Context(), key, bytes.NewReader([]byte("x")), 1, "application/octet-stream"))
}

func TestTheCacheKeepsOnlyItsLimitOfFilesAndDropsTheIdleOnesFirst(t *testing.T) {
	blobs := blobstore.NewMemory()
	cache := testCache(t)
	for _, k := range []string{"a", "b", "c", "d"} {
		putFile(t, blobs, k)
		_, release, err := cache.acquire(t.Context(), blobs, k)
		noErr(t, err)
		release()
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	eq(t, true, len(cache.entries) <= cache.limit, len(cache.entries))
}

// A file in use when the cache is over its limit is marked stale and leaves
// when its last page lets go.
func TestAFileInUseIsDroppedOnlyWhenItsLastPageLetsGo(t *testing.T) {
	blobs := blobstore.NewMemory()
	cache := testCache(t)
	cache.limit = 1
	putFile(t, blobs, "held")
	held, release, err := cache.acquire(t.Context(), blobs, "held")
	noErr(t, err)
	putFile(t, blobs, "next")
	_, rel, err := cache.acquire(t.Context(), blobs, "next")
	noErr(t, err)
	defer rel()
	cache.mu.Lock()
	_, kept := cache.entries["held"]
	cache.mu.Unlock()
	isTrue(t, !kept && held.stale, "a busy file over the limit leaves the cache and is marked stale")
	release()
}

func TestFoldersOfTheFileReaderAreTheImportsFolders(t *testing.T) {
	got := pstFolders([]pstfile.Folder{{ID: 7, Path: "Top/Inbox", Messages: 3}})
	eq(t, []pstimport.Folder{{ID: 7, Path: "Top/Inbox", Messages: 3}}, got)
}

type failingCloser struct{ closed *bool }

func (f failingCloser) Close() error {
	*f.closed = true
	return errors.New("close failed")
}

func TestAFailedCloseOfAReadStreamIsNotAnError(t *testing.T) {
	closed := false
	closeQuietly(failingCloser{&closed})
	isTrue(t, closed, "the stream must still be closed")
}

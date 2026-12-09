// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"bytes"
	"context"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// slowBlobs holds every Get open until released, and counts them.
type slowBlobs struct {
	blobstore.Store
	gets    atomic.Int32
	release chan struct{}
	started chan struct{}
}

func (s *slowBlobs) Get(ctx context.Context, key string) (io.ReadCloser, blobstore.Object, error) {
	s.gets.Add(1)
	s.started <- struct{}{}
	select {
	case <-s.release:
	case <-ctx.Done():
		return nil, blobstore.Object{}, ctx.Err()
	}
	return io.NopCloser(bytes.NewReader([]byte("data"))), blobstore.Object{}, nil
}

// testCache is a cache whose copies are real temporary files, so the test
// discards what its pages left once it ends.
func testCache(t *testing.T) *fileCache {
	t.Helper()
	c := newFileCache(2)
	c.open = func(io.ReaderAt, int64) (pstReader, error) { return pstReader{}, nil }
	t.Cleanup(func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		for k, e := range c.entries {
			delete(c.entries, k)
			discard(e)
		}
	})
	return c
}

func TestPagesOfOneFileShareOneDownloadAndAnotherFileIsNotHeldUp(t *testing.T) {
	blobs := &slowBlobs{Store: blobstore.NewMemory(), release: make(chan struct{}), started: make(chan struct{}, 8)}
	cache := testCache(t)
	type acquired struct {
		release func()
		err     error
	}
	var wg sync.WaitGroup
	got := make(chan acquired, 3)
	for range 3 {
		wg.Go(func() {
			// The error goes to the test goroutine, because Fatalf here would end
			// this worker before it reports and leave the test waiting for it.
			_, release, err := cache.acquire(t.Context(), blobs, "same")
			got <- acquired{release, err}
		})
	}
	blobs.awaitGet(t)

	// While "same" downloads, the cache lock is free: a different key reaches its own download.
	other := make(chan struct{})
	go func() {
		_, release, err := cache.acquire(t.Context(), blobs, "other")
		if err == nil {
			release()
		}
		close(other)
	}()
	blobs.awaitGet(t)

	close(blobs.release)
	wg.Wait()
	<-other
	eq(t, int32(2), blobs.gets.Load(), "three pages of one file made one download")
	for range 3 {
		a := <-got
		noErr(t, a.err)
		a.release()
	}
}

func TestAFailedDownloadIsNotCachedAndAWaitingPageStopsWithItsContext(t *testing.T) {
	blobs := &slowBlobs{Store: blobstore.NewMemory(), release: make(chan struct{}), started: make(chan struct{}, 8)}
	cache := testCache(t)
	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() { _, _, err := cache.acquire(ctx, blobs, "k"); first <- err }()
	blobs.awaitGet(t)

	waiterCtx, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	_, _, err := cache.acquire(waiterCtx, blobs, "k")
	errIs(t, err, context.DeadlineExceeded)

	cancel()
	if <-first == nil {
		t.Error("the first page must fail once cancelled")
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if len(cache.entries) != 0 {
		t.Errorf("%s: %v", "a failed copy leaves nothing for the next page to trust", cache.entries)
	}
}

// awaitGet blocks until one more Get has begun, so a test waits on the event rather than the clock.
func (s *slowBlobs) awaitGet(t *testing.T) {
	t.Helper()
	select {
	case <-s.started:
	case <-time.After(10 * time.Second):
		t.Fatal("no download began")
	}
}

// A page that waited on another page's copy, and whose own context is alive,
// makes the copy itself when that other page is cancelled.
func TestAWaitingPageDoesNotInheritTheCancellationOfTheCopyItWaitedOn(t *testing.T) {
	blobs := &slowBlobs{Store: blobstore.NewMemory(), release: make(chan struct{}), started: make(chan struct{}, 8)}
	cache := testCache(t)
	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() { _, _, err := cache.acquire(ctx, blobs, "k"); first <- err }()
	blobs.awaitGet(t)

	second := make(chan error, 1)
	go func() {
		_, release, err := cache.acquire(t.Context(), blobs, "k")
		if err == nil {
			release()
		}
		second <- err
	}()
	cache.awaitUsers(t, "k", 2)

	cancel()
	if err := <-first; err == nil {
		t.Fatal("the cancelled page must fail")
	}
	blobs.awaitGet(t)
	close(blobs.release)
	noErr(t, <-second)
}

// awaitUsers yields until n pages hold the key's entry, so the test goes on
// when the second page is waiting and not before.
func (c *fileCache) awaitUsers(t *testing.T, key string, n int) {
	t.Helper()
	for {
		c.mu.Lock()
		e := c.entries[key]
		users := 0
		if e != nil {
			users = e.users
		}
		c.mu.Unlock()
		if users == n {
			return
		}
		if t.Context().Err() != nil {
			t.Fatalf("no page joined the copy of %q", key)
		}
		runtime.Gosched()
	}
}

func TestAFileRefusalMeansTheRunEndsAndIsNotRetried(t *testing.T) {
	err := translatePST(pstfile.ErrDamaged)
	errIs(t, err, connector.ErrSourceRefused)
	errIs(t, err, pstimport.ErrDamaged)
}

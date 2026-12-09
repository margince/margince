// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"bytes"
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/blobstore"
)

// slowBlobs holds every Get open until released, and counts them.
type slowBlobs struct {
	blobstore.Store
	gets    atomic.Int32
	release chan struct{}
}

func (s *slowBlobs) Get(ctx context.Context, key string) (io.ReadCloser, blobstore.Object, error) {
	s.gets.Add(1)
	select {
	case <-s.release:
	case <-ctx.Done():
		return nil, blobstore.Object{}, ctx.Err()
	}
	return io.NopCloser(bytes.NewReader([]byte("data"))), blobstore.Object{}, nil
}

func testCache() *fileCache {
	c := newFileCache(2)
	c.open = func(io.ReaderAt, int64) (pstReader, error) { return pstReader{}, nil }
	return c
}

func TestPagesOfOneFileShareOneDownloadAndAnotherFileIsNotHeldUp(t *testing.T) {
	blobs := &slowBlobs{Store: blobstore.NewMemory(), release: make(chan struct{})}
	cache := testCache()
	var wg sync.WaitGroup
	got := make(chan func(), 3)
	for range 3 {
		wg.Go(func() {
			_, release, err := cache.acquire(t.Context(), blobs, "same")
			noErr(t, err)
			got <- release
		})
	}
	eventually(t, func() bool { return blobs.gets.Load() == 1 })

	// While "same" downloads, the cache lock is free: a different key reaches its own download.
	other := make(chan struct{})
	go func() {
		_, release, err := cache.acquire(t.Context(), blobs, "other")
		if err == nil {
			release()
		}
		close(other)
	}()
	eventually(t, func() bool { return blobs.gets.Load() == 2 })

	close(blobs.release)
	wg.Wait()
	<-other
	eq(t, int32(2), blobs.gets.Load(), "three pages of one file made one download")
	for range 3 {
		(<-got)()
	}
}

func TestAFailedDownloadIsNotCachedAndAWaitingPageStopsWithItsContext(t *testing.T) {
	blobs := &slowBlobs{Store: blobstore.NewMemory(), release: make(chan struct{})}
	cache := testCache()
	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() { _, _, err := cache.acquire(ctx, blobs, "k"); first <- err }()
	eventually(t, func() bool { return blobs.gets.Load() == 1 })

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

func eventually(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(time.Millisecond)
	}
}

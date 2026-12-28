// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/closing"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// tempPattern names the local copy of a stored data file.
const tempPattern = "margince-history-*.pst"

// pstReader adapts the file reader to the seam the import reads through.
type pstReader struct{ r *pstfile.Reader }

func pstFolders(in []pstfile.Folder) []pstimport.Folder {
	out := make([]pstimport.Folder, len(in))
	for i, f := range in {
		out[i] = pstimport.Folder(f)
	}
	return out
}

func (p pstReader) Folders() ([]pstimport.Folder, error) {
	listed, err := p.r.Folders()
	if err != nil {
		return nil, translatePST(err)
	}
	return pstFolders(listed), nil
}

func (p pstReader) Walk(ctx context.Context, folderIDs []uint64, fn func(pstimport.Message) error) error {
	return translatePST(p.r.Walk(ctx, folderIDs, func(m pstfile.Message) error {
		return fn(pstimport.Message(m))
	}))
}

// WalkFrom starts a folder at its skip-th message. A reader that can seek to a
// row of the contents table does, so a resumed page costs one page. One that
// cannot reads past the skipped messages.
func (p pstReader) WalkFrom(ctx context.Context, folderID uint64, skip, limit int, fn func(pstimport.Message) error) error {
	wrapped := func(m pstfile.Message) error { return fn(pstimport.Message(m)) }
	if seeker, ok := any(p.r).(interface {
		WalkFrom(ctx context.Context, folderID uint64, skip, limit int, fn func(pstfile.Message) error) error
	}); ok {
		return translatePST(seeker.WalkFrom(ctx, folderID, skip, limit, wrapped))
	}
	seen := 0
	return translatePST(p.r.Walk(ctx, []uint64{folderID}, func(m pstfile.Message) error {
		if seen++; seen <= skip {
			return nil
		}
		return wrapped(m)
	}))
}

// translatePST puts the file reader's refusals under the import's own, which
// are what a refusal is mapped from. Each also says the source is refused, so
// a run never retries a page of a file that cannot be read.
func translatePST(err error) error {
	for from, to := range map[error]error{
		pstfile.ErrNotPST: pstimport.ErrNotPST, pstfile.ErrANSI: pstimport.ErrANSI, pstfile.ErrFourK: pstimport.ErrFourK, pstfile.ErrEncrypted: pstimport.ErrEncrypted,
		pstfile.ErrDamaged: pstimport.ErrDamaged, pstfile.ErrTooLarge: pstimport.ErrTooLarge,
	} {
		if errors.Is(err, from) {
			return fmt.Errorf("%w: %w: %w", connector.ErrSourceRefused, to, err)
		}
	}
	return err
}

// cachedFile is a stored file copied to local disk, because the reader needs
// random access and the object store streams. The pages of every run that
// reads the file share it, and the last to let go removes it. ready closes
// once the copy is made or has failed. A second page for the same key waits
// for it instead of making its own copy.
type cachedFile struct {
	file   *os.File
	size   int64
	reader pstReader
	err    error
	ready  chan struct{}
	users  int
	stale  bool
	// use is held while a page reads. The file reader keeps a page cache and
	// must not be used by two readers at once. Runs of one member on two
	// mailboxes share this entry.
	use sync.Mutex
}

// fileCache holds the files being read. ponytail: one local copy per file per
// process, removed when idle. A worker killed mid-page leaves its copy in the
// temp directory for the host's temp cleaning.
type fileCache struct {
	mu      sync.Mutex
	entries map[string]*cachedFile
	limit   int
	// open reads a copied file's structure; a seam so the copy logic is testable
	// without a data file.
	open func(io.ReaderAt, int64) (pstReader, error)
}

func newFileCache(limit int) *fileCache {
	return &fileCache{entries: map[string]*cachedFile{}, limit: limit, open: func(r io.ReaderAt, size int64) (pstReader, error) {
		rd, err := pstfile.Open(r, size, pstfile.Limits{})
		return pstReader{rd}, translatePST(err)
	}}
}

// acquire returns the key's local copy. The download runs outside the lock, so
// a long copy of one file never holds up a page of another.
func (c *fileCache) acquire(ctx context.Context, blobs blobstore.Store, key string) (*cachedFile, func(), error) {
	for {
		e, release, waited, err := c.acquireOnce(ctx, blobs, key)
		// A page that only waited on someone else's copy must not take over the
		// failure of a copy that other page's own cancellation broke. It tries
		// again, and the failed entry is already gone, so it makes the copy.
		if err != nil && waited && ctx.Err() == nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
			continue
		}
		return e, release, err
	}
}

func (c *fileCache) acquireOnce(ctx context.Context, blobs blobstore.Store, key string) (*cachedFile, func(), bool, error) {
	c.mu.Lock()
	e, found := c.entries[key]
	if !found {
		e = &cachedFile{ready: make(chan struct{})}
		c.entries[key] = e
		c.evictLocked(key)
	}
	e.users++
	c.mu.Unlock()
	release := func() { c.release(key, e) }
	if !found {
		e.fill(ctx, blobs, key, c.open)
		if e.err != nil {
			c.forget(key, e)
		}
	} else {
		select {
		case <-e.ready:
		case <-ctx.Done():
			release()
			return nil, nil, true, ctx.Err()
		}
	}
	if e.err != nil {
		release()
		return nil, nil, found, e.err
	}
	return e, release, found, nil
}

// forget takes a failed copy out of the cache at once. The next page for the
// key then starts afresh and does not wait on, or inherit, the failure.
func (c *fileCache) forget(key string, e *cachedFile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[key] == e {
		delete(c.entries, key)
	}
}

func (e *cachedFile) fill(ctx context.Context, blobs blobstore.Store, key string, open func(io.ReaderAt, int64) (pstReader, error)) {
	defer close(e.ready)
	e.err = openCached(ctx, blobs, key, e, open)
}

func (c *fileCache) release(key string, e *cachedFile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e.users--
	if e.users > 0 {
		return
	}
	if e.err != nil || e.stale || len(c.entries) > c.limit {
		if c.entries[key] == e {
			delete(c.entries, key)
		}
		discard(e)
	}
}

// evictLocked drops idle entries over the cap; one in use is marked stale and
// goes when its last page lets go.
func (c *fileCache) evictLocked(keep string) {
	for k, e := range c.entries {
		if len(c.entries) <= c.limit {
			return
		}
		if k == keep {
			continue
		}
		delete(c.entries, k)
		if e.users == 0 {
			discard(e)
		} else {
			e.stale = true
		}
	}
}

func discard(e *cachedFile) {
	if e.file == nil {
		return
	}
	name := e.file.Name()
	if err := e.file.Close(); err != nil {
		return
	}
	if err := os.Remove(name); err != nil {
		return
	}
}

func openCached(ctx context.Context, blobs blobstore.Store, key string, into *cachedFile, open func(io.ReaderAt, int64) (pstReader, error)) error {
	body, _, err := blobs.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("reading the stored data file: %w", err)
	}
	defer closing.Logged(body)
	f, err := os.CreateTemp("", tempPattern)
	if err != nil {
		return fmt.Errorf("making room for the data file: %w", err)
	}
	into.file = f
	size, err := io.Copy(f, body)
	if err != nil {
		return fmt.Errorf("copying the stored data file: %w", err)
	}
	rd, err := open(f, size)
	if err != nil {
		return err
	}
	into.size, into.reader = size, rd
	return nil
}

// NewPager is the registry's reader of file runs. The owner address
// comes from the run's own credential bundle, never from the file. The mail is
// attributed to the mailbox that started the import.
func NewPager(blobs blobstore.Store) capture.FilePager {
	sweepTemp(os.TempDir(), time.Now())
	cache := newFileCache(2)
	return func(ctx context.Context, auth connector.Auth, raw json.RawMessage, after time.Time, token string, sink connector.Sink) (connector.BackfillPageResult, error) {
		var src pstimport.Source
		if err := json.Unmarshal(raw, &src); err != nil {
			return connector.BackfillPageResult{}, fmt.Errorf("unreadable file import source: %w", err)
		}
		st, err := graphconn.Read(Mailbox, auth)
		if err != nil {
			return connector.BackfillPageResult{}, err
		}
		file, release, err := cache.acquire(ctx, blobs, src.File)
		if err != nil {
			return connector.BackfillPageResult{}, err
		}
		defer release()
		file.use.Lock()
		defer file.use.Unlock()
		all, err := file.reader.Folders()
		if err != nil {
			return connector.BackfillPageResult{}, err
		}
		return pstimport.Page(ctx, file.reader, pstimport.Plan(all, src.Folders),
			pstimport.Mailbox{Provider: Mailbox, Owner: st.Owner, After: after}, token, sink)
	}
}

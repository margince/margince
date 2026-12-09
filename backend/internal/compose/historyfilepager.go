// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/pstfile"
	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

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

// translatePST puts the file reader's refusals under the import's own, which
// are what a refusal is mapped from.
func translatePST(err error) error {
	for from, to := range map[error]error{
		pstfile.ErrNotPST: pstimport.ErrNotPST, pstfile.ErrANSI: pstimport.ErrANSI, pstfile.ErrEncrypted: pstimport.ErrEncrypted,
		pstfile.ErrDamaged: pstimport.ErrDamaged, pstfile.ErrTooLarge: pstimport.ErrTooLarge,
	} {
		if errors.Is(err, from) {
			return fmt.Errorf("%w: %w", to, err)
		}
	}
	return err
}

// cachedFile is a stored file copied to local disk, because the reader needs
// random access and the object store streams. It is shared by the pages of
// every run that reads the file and removed when the last one lets go.
type cachedFile struct {
	file   *os.File
	size   int64
	reader pstReader
	users  int
	stale  bool
}

// fileCache holds the files being read. ponytail: one local copy per file per
// process, removed when idle; a worker killed mid-page leaves its copy in the
// temp directory, which the host's temp cleaning reaps.
type fileCache struct {
	mu      sync.Mutex
	entries map[string]*cachedFile
	max     int
}

func newFileCache(max int) *fileCache { return &fileCache{entries: map[string]*cachedFile{}, max: max} }

func (c *fileCache) acquire(ctx context.Context, blobs blobstore.Store, key string) (*cachedFile, func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		var err error
		if e, err = openCached(ctx, blobs, key); err != nil {
			return nil, nil, err
		}
		c.entries[key] = e
		c.evictLocked(key)
	}
	e.users++
	return e, func() { c.release(key, e) }, nil
}

func (c *fileCache) release(key string, e *cachedFile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e.users--
	if e.users == 0 && e.stale {
		discard(e)
	}
	if e.users == 0 && len(c.entries) > c.max && c.entries[key] == e {
		delete(c.entries, key)
		discard(e)
	}
}

// evictLocked drops idle entries over the cap; one in use is marked stale and
// goes when its last page lets go.
func (c *fileCache) evictLocked(keep string) {
	for k, e := range c.entries {
		if len(c.entries) <= c.max {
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
	name := e.file.Name()
	if err := e.file.Close(); err != nil {
		return
	}
	if err := os.Remove(name); err != nil {
		return
	}
}

func openCached(ctx context.Context, blobs blobstore.Store, key string) (*cachedFile, error) {
	body, _, err := blobs.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("reading the stored data file: %w", err)
	}
	defer func() { _ = body.Close() }() //nolint:errcheck // a failed close of a read leaves nothing to undo
	f, err := os.CreateTemp("", "margince-history-*.pst")
	if err != nil {
		return nil, fmt.Errorf("making room for the data file: %w", err)
	}
	size, err := io.Copy(f, body)
	if err != nil {
		e := &cachedFile{file: f}
		discard(e)
		return nil, fmt.Errorf("copying the stored data file: %w", err)
	}
	rd, err := pstfile.Open(f, size, pstfile.Limits{})
	if err != nil {
		discard(&cachedFile{file: f})
		return nil, translatePST(err)
	}
	return &cachedFile{file: f, size: size, reader: pstReader{rd}}, nil
}

// newHistoryFilePager is the registry's reader of file runs. The mailbox's
// owner address comes from the run's own credential bundle, never from the
// file, so the mail is attributed to the mailbox that started the import.
func newHistoryFilePager(blobs blobstore.Store) capture.FilePager {
	cache := newFileCache(2)
	return func(ctx context.Context, auth connector.Auth, raw json.RawMessage, token string, sink connector.Sink) (connector.BackfillPageResult, error) {
		var src pstimport.Source
		if err := json.Unmarshal(raw, &src); err != nil {
			return connector.BackfillPageResult{}, fmt.Errorf("unreadable file import source: %w", err)
		}
		st, err := graphconn.Read(historyFileMailbox, auth)
		if err != nil {
			return connector.BackfillPageResult{}, err
		}
		file, release, err := cache.acquire(ctx, blobs, src.File)
		if err != nil {
			return connector.BackfillPageResult{}, err
		}
		defer release()
		all, err := file.reader.Folders()
		if err != nil {
			return connector.BackfillPageResult{}, err
		}
		return pstimport.Page(ctx, file.reader, pstimport.Plan(all, src.Folders),
			pstimport.Mailbox{Provider: historyFileMailbox, Owner: st.Owner}, token, sink)
	}
}

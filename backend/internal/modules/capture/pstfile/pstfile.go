// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package pstfile reads Outlook Unicode (64-bit, 512-byte page) PST files
// without loading them. Every block is fetched through an io.ReaderAt, and
// every offset and size read from the file is bounds-checked before use. It
// turns each mail message into a complete RFC 5322 message.
//
// The layers follow the MS-PST specification: header, block B-trees, data
// blocks and subnodes, heap-on-node, property and table contexts, then
// folders, messages and MIME assembly.
package pstfile

import (
	"errors"
	"fmt"
	"io"
)

// Refusals a caller can show to the contact who uploaded the file. Each is
// wrapped with detail, so test with errors.Is.
var (
	ErrNotPST    = errors.New("pstfile: not an Outlook data file")
	ErrANSI      = errors.New("pstfile: only the 64-bit Unicode format is supported")
	ErrFourK     = errors.New("pstfile: the 4K-page format is not supported")
	ErrEncrypted = errors.New("pstfile: file is password protected or encrypted")
	ErrDamaged   = errors.New("pstfile: file is damaged")
	ErrTooLarge  = errors.New("pstfile: file exceeds an import limit")
)

// Package defaults for a zero Limits field.
const (
	DefaultMaxFolders      = 10_000
	DefaultMaxMessages     = 1_000_000
	DefaultMaxDepth        = 32
	DefaultMaxMessageBytes = 32 << 20
	DefaultMemoryBudget    = 64 << 20

	// A sound file is decoded about once over. The default decode budget is
	// this many times its size, plus a floor for small files.
	decodeFactor = 8
	decodeFloor  = 256 << 20
)

// Limits bounds one reader. A zero field takes the package default above.
// MaxMessageBytes caps one assembled message. Attachments that do not fit
// become a note, and a message whose text alone does not fit is passed as
// Damaged with ErrTooLarge. MemoryBudget caps what is held in memory at once: the
// page cache and any single node's data. DecodeBudget caps the block bytes one
// reader decodes, because nodes may share blocks, so the file's size does not
// bound the work. Past it no further message or folder is decoded.
type Limits struct {
	MaxFolders, MaxMessages, MaxDepth int
	MaxMessageBytes                   int64
	MemoryBudget                      int64
	DecodeBudget                      int64
}

func (l Limits) withDefaults() Limits {
	if l.MaxFolders <= 0 {
		l.MaxFolders = DefaultMaxFolders
	}
	if l.MaxMessages <= 0 {
		l.MaxMessages = DefaultMaxMessages
	}
	if l.MaxDepth <= 0 {
		l.MaxDepth = DefaultMaxDepth
	}
	if l.MaxMessageBytes <= 0 {
		l.MaxMessageBytes = DefaultMaxMessageBytes
	}
	if l.MemoryBudget <= 0 {
		l.MemoryBudget = DefaultMemoryBudget
	}
	return l
}

// Reader reads one PST file. It is not safe for concurrent use.
type Reader struct {
	ra   io.ReaderAt
	size int64
	// decoded is the block bytes read so far, counted against DecodeBudget.
	decoded int64
	// reading is the message being read, nil between messages.
	reading *readAllowance
	lim     Limits
	hdr     header
	pages   map[int64][]byte
	subtree uint32
	loaded  bool
	folders []folderInfo
	roleNID map[string]uint32
	// active is the contents table of the folder read last.
	active   *tc
	activeID uint32
}

// damaged builds an ErrDamaged that says where the structure broke, so a
// report can point at the broken part instead of just refusing the file.
func damaged(where, what string) error {
	return fmt.Errorf("%w: %s: %s", ErrDamaged, where, what)
}

// errShared tags damage to a structure many messages go through, such as the
// B-trees. Such damage refuses the file, while damage inside one message only
// fails that message.
var errShared = errors.New("shared structure")

func shared(err error) error { return fmt.Errorf("%w: %w", errShared, err) }

const (
	// A message is read about twice over at most, as UTF-16 text or as an
	// attachment and its table. The allowance is this many times its size
	// limit, plus a floor for small limits.
	readFactor = 4
	readFloor  = 8 << 20
	// blockCost is charged for each block besides its bytes, because finding
	// a small block costs more than decoding it.
	blockCost = 512
)

// readAllowance is the block bytes one message may still read. The size limit
// does not bound them: cells may share blocks, and padding decodes to nothing.
type readAllowance struct{ left int64 }

func (a *readAllowance) take(n int64) error {
	if a == nil {
		return nil
	}
	if a.left -= n + blockCost; a.left < 0 {
		return fmt.Errorf("%w: one message reads more data than its size limit allows", ErrTooLarge)
	}
	return nil
}

// overread reports that the reader has decoded its whole budget.
func (r *Reader) overread() error {
	if r.decoded <= r.lim.DecodeBudget {
		return nil
	}
	return fmt.Errorf("%w: more data decoded than a file of this size holds", ErrTooLarge)
}

// Open validates the header and the message store, and refuses files the
// reader does not support before any folder is walked.
func Open(r io.ReaderAt, size int64, lim Limits) (*Reader, error) {
	if size < 4 {
		return nil, fmt.Errorf("%w: file is too short", ErrNotPST)
	}
	if lim.DecodeBudget <= 0 {
		lim.DecodeBudget = decodeFactor*size + decodeFloor
	}
	rd := &Reader{ra: r, size: size, lim: lim.withDefaults(), pages: map[int64][]byte{}, roleNID: map[string]uint32{}}
	buf, err := rd.readAt(0, min(headerSize, int(size)), "header")
	if err != nil {
		return nil, err
	}
	if rd.hdr, err = parseHeader(buf, size); err != nil {
		return nil, err
	}
	if err := rd.checkStore(); err != nil {
		return nil, err
	}
	return rd, nil
}

// readAt reads n bytes, no fewer. The bounds check comes first so a size read
// from a damaged file can never ask the underlying reader for a huge buffer.
func (r *Reader) readAt(off int64, n int, where string) ([]byte, error) {
	if off < 0 || n < 0 || off > r.size || int64(n) > r.size-off {
		return nil, damaged(where, "read outside the file")
	}
	buf := make([]byte, n)
	got, err := r.ra.ReadAt(buf, off)
	if got < n {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("pstfile: reading %s: %w", where, err)
	}
	return buf, nil
}

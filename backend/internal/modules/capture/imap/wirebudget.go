// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imap

// What a server the member typed may make this process hold. go-imap and
// net/smtp keep a reply of any size. go-imap also descends once for each "(" of
// a BODYSTRUCTURE nobody asked for, and a Go stack overflow ends the process
// past any recover.

import (
	"errors"
	"io"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
)

const (
	// sessionReadBudget is what a server may send in one session besides the
	// message bodies a pull reads: room for over ten thousand mailbox names.
	sessionReadBudget = 1 << 20 // 1 MiB

	// processReadBudget is what the open sessions may hold together before each
	// one over sessionFairShare is cut off. So a flood ends itself, and the
	// ordinary sessions beside it go on, at no more than that share each.
	processReadBudget = 8 << 20  // 8 MiB
	sessionFairShare  = 64 << 10 // 64 KiB

	// readChunk is the most one Read returns, so a parser descends at most that
	// many levels before the next Read looks at the stack.
	readChunk = 1 << 10 // 1 KiB

	// maxReadFrames is more calls than any parse of a well-formed reply stands on.
	maxReadFrames = 256
)

var (
	errReadBudget    = errors.New("imap: the server sent more than the session allows")
	errReplyTooDeep  = errors.New("imap: the server's reply is nested too deeply")
	processReadBytes atomic.Int64
)

// budgetConn fails the read of a reply that is too large or too deep. It must be
// closed, which returns its bytes to the process budget.
type budgetConn struct {
	net.Conn
	mu     sync.Mutex
	held   int64
	closed bool
}

func (b *budgetConn) Read(p []byte) (int, error) {
	// The reader parses as it reads, so its nesting is the depth of this call.
	var frame [1]uintptr
	if runtime.Callers(maxReadFrames, frame[:]) > 0 {
		return 0, errReplyTooDeep
	}
	// Checked before the read and not after it, so a message body has been given
	// back by then. A session can pass its budget by one readChunk.
	if b.overBudget() {
		return 0, errReadBudget
	}
	n, err := b.Conn.Read(p[:min(len(p), readChunk)])
	b.hold(int64(n))
	return n, err
}

func (b *budgetConn) overBudget() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.held > sessionReadBudget || b.held > sessionFairShare && processReadBytes.Load() > processReadBudget
}

// hold counts n bytes against both budgets, or gives them back when n is
// negative.
func (b *budgetConn) hold(n int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed {
		b.held += n
		processReadBytes.Add(n)
	}
}

func (b *budgetConn) Close() error {
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		processReadBytes.Add(-b.held)
	}
	b.mu.Unlock()
	return b.Conn.Close()
}

// streamedBody reads a message body off conn and gives its bytes back to the
// budget. The parser passes them through and never holds them.
type streamedBody struct {
	io.Reader
	conn net.Conn
}

func (s streamedBody) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p)
	if budgeted, ok := s.conn.(*budgetConn); ok {
		budgeted.hold(-int64(n))
	}
	return n, err
}

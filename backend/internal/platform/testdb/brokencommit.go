// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testdb

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
)

// commitMessage is the simple-query COMMIT pgx sends to end a transaction.
var commitMessage = []byte("Q\x00\x00\x00\x0bcommit\x00")

// OwnPoolBreakingCommit opens a pool whose connections break at the first
// COMMIT after a statement holding marker. With landed set, the server
// finishes the COMMIT, and then the client is told the connection dropped.
// Without it, the COMMIT never reaches the server, which rolls back. fired
// reports that the break happened.
func OwnPoolBreakingCommit(ctx context.Context, dsn, marker string, landed bool) (pool *pgxpool.Pool, fired *atomic.Bool, err error) {
	fired = &atomic.Bool{}
	pool, err = OwnPoolWith(ctx, dsn, func(cfg *pgxpool.Config) {
		dialer := &net.Dialer{}
		cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			return &brokenCommit{Conn: conn, marker: []byte(marker), landed: landed, fired: fired}, nil
		}
		cfg.MinConns = 0
	})
	return pool, fired, err
}

type brokenCommit struct {
	net.Conn
	marker   []byte
	landed   bool
	marked   bool
	dropping bool
	fired    *atomic.Bool
}

func (c *brokenCommit) Write(b []byte) (int, error) {
	if bytes.Contains(b, c.marker) {
		c.marked = true
	}
	if !c.marked || !bytes.Contains(b, commitMessage) {
		return c.Conn.Write(b)
	}
	c.fired.Store(true)
	if !c.landed {
		if err := c.Close(); err != nil {
			return 0, err
		}
		return 0, io.ErrUnexpectedEOF
	}
	c.dropping = true
	return c.Conn.Write(b)
}

func (c *brokenCommit) Read(b []byte) (int, error) {
	if !c.dropping {
		return c.Conn.Read(b)
	}
	// Wait for the server's answer to the COMMIT, so the commit has landed.
	drainCommitAnswer(c.Conn)
	if err := c.Close(); err != nil {
		return 0, err
	}
	return 0, io.ErrUnexpectedEOF
}

// readyForQuery opens the message that ends every answer to a COMMIT, a
// committed one or a refused one.
var readyForQuery = []byte("Z\x00\x00\x00\x05")

func drainCommitAnswer(conn net.Conn) {
	var got []byte
	buf := make([]byte, 4096)
	for !bytes.Contains(got, readyForQuery) {
		n, err := conn.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil {
			return
		}
	}
}

// OwnPoolHoldingCommit opens a pool whose connection holds back the first
// COMMIT after a statement holding marker and tells the client it dropped.
// The server keeps the transaction and its row locks open until release sends
// the COMMIT on. A test acts in between, while the outcome is pending.
func OwnPoolHoldingCommit(ctx context.Context, dsn, marker string) (pool *pgxpool.Pool, fired *atomic.Bool, release func() error, err error) {
	held := &heldCommit{}
	pool, err = OwnPoolWith(ctx, dsn, func(cfg *pgxpool.Config) {
		dialer := &net.Dialer{}
		cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			return &holdingConn{Conn: conn, marker: []byte(marker), held: held}, nil
		}
		cfg.MinConns = 0
	})
	return pool, &held.fired, held.release, err
}

// heldCommit is the one COMMIT a holding pool keeps back, and its connection.
type heldCommit struct {
	mu       sync.Mutex
	fired    atomic.Bool
	released bool
	message  []byte
	conn     net.Conn
}

func (h *heldCommit) release() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.released {
		return nil
	}
	if h.conn == nil {
		return errors.New("testdb: no COMMIT was held")
	}
	h.released = true
	_, err := h.conn.Write(h.message)
	if err == nil {
		drainCommitAnswer(h.conn)
	}
	err = errors.Join(err, h.conn.Close())
	h.conn = nil
	return err
}

type holdingConn struct {
	net.Conn
	marker  []byte
	marked  bool
	holding bool
	held    *heldCommit
}

func (c *holdingConn) Write(b []byte) (int, error) {
	if c.holding {
		// The client's goodbye would end the session and roll the COMMIT back.
		return len(b), nil
	}
	if bytes.Contains(b, c.marker) {
		c.marked = true
	}
	if !c.marked || !bytes.Contains(b, commitMessage) || !c.held.fired.CompareAndSwap(false, true) {
		return c.Conn.Write(b)
	}
	c.held.mu.Lock()
	c.held.message, c.held.conn = append([]byte(nil), b...), c.Conn
	c.held.mu.Unlock()
	c.holding = true
	return len(b), nil
}

func (c *holdingConn) Read(b []byte) (int, error) {
	if c.holding {
		return 0, io.ErrUnexpectedEOF
	}
	return c.Conn.Read(b)
}

// Close leaves a held connection open for release; the server must not see
// the client go before the COMMIT arrives.
func (c *holdingConn) Close() error {
	if c.holding {
		return nil
	}
	return c.Conn.Close()
}

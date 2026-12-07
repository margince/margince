// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testdb

import (
	"bytes"
	"context"
	"io"
	"net"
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
		if err := c.Conn.Close(); err != nil {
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
	// Wait for the server's COMMIT completion, so the commit has landed.
	var got []byte
	buf := make([]byte, 4096)
	for !bytes.Contains(got, []byte("COMMIT\x00")) {
		n, err := c.Conn.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil {
			break
		}
	}
	if err := c.Conn.Close(); err != nil {
		return 0, err
	}
	return 0, io.ErrUnexpectedEOF
}

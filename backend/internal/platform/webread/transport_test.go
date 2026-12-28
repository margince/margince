// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// openConn counts itself out of open when it closes.
type openConn struct {
	net.Conn
	open   *atomic.Int64
	closed atomic.Bool
}

func (c *openConn) Close() error {
	if c.closed.CompareAndSwap(false, true) {
		c.open.Add(-1)
	}
	return c.Conn.Close()
}

// everyHostIs dials server whatever host is named, and counts the connections
// still open.
func everyHostIs(server *httptest.Server, open *atomic.Int64) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, _ string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		if err != nil {
			return nil, err
		}
		open.Add(1)
		return &openConn{Conn: conn, open: open}, nil
	}
}

func TestReadingManyHostsKeepsABoundedNumberOfConnections(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	var open atomic.Int64
	transport := pageTransport(everyHostIs(server, &open))
	t.Cleanup(transport.CloseIdleConnections)
	fetcher := newFetcher(transport)

	const hosts = 2 * maxIdleConns
	for i := range hosts {
		page := fmt.Sprintf("http://h%d.example.test/", i)
		if _, err := fetcher.FetchPage(context.Background(), page); err == nil {
			t.Fatalf("%s answered a page, want its 404", page)
		}
	}
	if kept := open.Load(); kept > maxIdleConns {
		t.Errorf("%d hosts left %d connections open, want at most %d", hosts, kept, maxIdleConns)
	}
}

func TestAnIdleConnectionExpires(t *testing.T) {
	if got := pageTransport(nil).IdleConnTimeout; got <= 0 || got > time.Minute {
		t.Errorf("an unused connection is kept for %s, want a limit of at most a minute", got)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestAnAnswerWithOversizedHeadersIsRefused(t *testing.T) {
	for name, padding := range map[string]int{"ordinary": 16 << 10, "oversized": 2 * maxResponseHeaderBytes} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.Header().Set("X-Padding", strings.Repeat("p", padding))
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte("<p>Acme</p>"))
			}))
			t.Cleanup(server.Close)
			var open atomic.Int64
			transport := pageTransport(everyHostIs(server, &open))
			t.Cleanup(transport.CloseIdleConnections)

			page, err := newFetcher(transport).FetchPage(context.Background(), "http://acme.example.test/")
			if padding > maxResponseHeaderBytes {
				if err == nil || !strings.Contains(err.Error(), "server response headers exceeded") {
					t.Errorf("read a page with %d bytes of headers: %v", padding, err)
				}
				return
			}
			if err != nil || page.Text != "Acme" {
				t.Errorf("an ordinary page read as (%q, %v)", page.Text, err)
			}
		})
	}
}

func TestAFingerprintCarriesABoundedNumberOfHeaders(t *testing.T) {
	header := http.Header{"X-Powered-By": {"PHP"}, "Set-Cookie": {"shop=1"}}
	if kept := withoutCookies(header); kept.Get("X-Powered-By") != "PHP" || len(kept) != 1 {
		t.Errorf("an ordinary answer kept %v", kept)
	}
	for i := range maxKeptHeaders {
		header[fmt.Sprintf("X-%d", i)] = []string{""}
	}
	if kept := withoutCookies(header); len(kept) != 0 {
		t.Errorf("an answer with %d header names kept %d of them", len(header), len(kept))
	}
}

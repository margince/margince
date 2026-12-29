// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// openConns counts the connections still open, and signals after each close.
type openConns struct {
	count  atomic.Int64
	closed chan struct{}
}

type openConn struct {
	net.Conn
	conns *openConns
	once  sync.Once
}

func (c *openConn) Close() error {
	c.once.Do(func() {
		c.conns.count.Add(-1)
		select {
		case c.conns.closed <- struct{}{}:
		default:
		}
	})
	return c.Conn.Close()
}

// everyHostIs dials server whatever host is named, and counts the connections
// still open.
func everyHostIs(server *httptest.Server, conns *openConns) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, _ string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		if err != nil {
			return nil, err
		}
		conns.count.Add(1)
		return &openConn{Conn: conn, conns: conns}, nil
	}
}

func TestReadingManyHostsKeepsABoundedNumberOfConnections(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	conns := &openConns{closed: make(chan struct{}, 1)}
	transport := pageTransport(everyHostIs(server, conns))
	t.Cleanup(transport.CloseIdleConnections)
	fetcher := newFetcher(transport)

	const hosts = 2 * maxIdleConns
	for i := range hosts {
		page := fmt.Sprintf("http://h%d.example.test/", i)
		_, err := fetcher.FetchPage(context.Background(), page)
		var status *StatusError
		if !errors.As(err, &status) || status.Status != http.StatusNotFound {
			t.Fatalf("reading %s: %v, want its 404", page, err)
		}
	}
	// The transport drops a surplus connection after the read has returned.
	giveUp := time.After(10 * time.Second)
	for conns.count.Load() > maxIdleConns {
		select {
		case <-conns.closed:
		case <-giveUp:
			t.Fatalf("%d hosts left %d connections open, want at most %d", hosts, conns.count.Load(), maxIdleConns)
		}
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
			transport := pageTransport(everyHostIs(server, &openConns{}))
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

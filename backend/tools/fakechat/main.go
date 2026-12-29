// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command fakechat serves an in-memory Dispact in native mode for the e2e/llm
// lane. It answers the bot API and each member's own API, over the channels and
// members of a fixture file. It writes its address to the -ready file once it
// accepts connections, and stops on SIGINT or SIGTERM.
//
//	go run ./tools/fakechat -fixture ../e2e/llm/fakechat.json -ready /tmp/fakechat.url
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listen address; port 0 picks a free one")
	fixturePath := flag.String("fixture", "", "the JSON fixture of the team, its members and its channels")
	ready := flag.String("ready", "", "file the listening URL is written to")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *addr, *fixturePath, *ready); err != nil {
		log.Fatal(err) //nolint:gocritic // stop only unregisters the signals, and the process is ending
	}
}

// run serves until ctx ends.
func run(ctx context.Context, addr, fixturePath, ready string) error {
	srv, listener, err := listen(ctx, addr, fixturePath, ready)
	if err != nil {
		return err
	}
	return serve(ctx, srv, listener)
}

// listen loads the fixture and opens the port, and writes the address to
// ready once a connection would be accepted.
func listen(ctx context.Context, addr, fixturePath, ready string) (*http.Server, net.Listener, error) {
	raw, err := os.ReadFile(fixturePath) //nolint:gosec // the lane names its own fixture
	if err != nil {
		return nil, nil, err
	}
	chat, err := load(raw, time.Now())
	if err != nil {
		return nil, nil, err
	}
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	if bound, ok := listener.Addr().(*net.TCPAddr); !ok || !bound.IP.IsLoopback() {
		return nil, nil, errors.Join(fmt.Errorf("fakechat listens on loopback only, not %s", listener.Addr()), listener.Close())
	}
	url := "http://" + listener.Addr().String() // NOSONAR(go:S5332) plain HTTP on loopback, which listen refuses to leave
	if ready != "" {
		if err := os.WriteFile(ready, []byte(url+"\n"), 0o600); err != nil {
			return nil, nil, errors.Join(err, listener.Close())
		}
	}
	log.Printf("fakechat on %s", url)
	return &http.Server{Handler: chat, ReadHeaderTimeout: 10 * time.Second}, listener, nil
}

func serve(ctx context.Context, srv *http.Server, listener net.Listener) error {
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			log.Print(err)
		}
	}()
	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

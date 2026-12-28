// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imap

// The member typed the mail server, so every session with it is bounded in
// time. Outside a pull's fetch, its bytes are bounded too.

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	imapv2 "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Every session outside the pull closes itself when it runs past its bound.
func TestASessionThatOutlivesItsBoundIsClosed(t *testing.T) {
	sessions := map[string]func(*Connector, Credentials) error{
		"list containers": func(c *Connector, creds Credentials) error {
			_, _, err := c.ListContainers(context.Background(), sealCreds(t, creds))
			return err
		},
		"look in Sent": func(c *Connector, creds Credentials) error {
			_, err := c.filedInSent(context.Background(), creds, "id@example.test")
			return err
		},
		"file the Sent copy": func(c *Connector, creds Credentials) error {
			return c.appendSent(context.Background(), creds, "id@example.test", []byte(rfc822(1)))
		},
	}
	for name, run := range sessions {
		t.Run(name, func(t *testing.T) {
			addr, listed := listenStallingList(t)
			held := &heldTimer{}
			c := NewStanding().withDialer(plainDialer(addr)).withPhaseTimer(held.schedule)
			go func() {
				<-listed
				held.fire()
			}()

			if err := run(c, standingCreds(t)); err == nil {
				t.Fatal("a session past its bound answered normally")
			}
			if !held.didFire() {
				t.Fatal("the session armed no abort, so nothing bounds it")
			}
		})
	}
}

// The probe and the health check only log out and close, and both arm the bound.
func TestTheProbeSessionsArmTheBound(t *testing.T) {
	addr, _ := startMemServer(t, 1)
	sessions := map[string]func(*Connector) error{
		"authenticate": func(c *Connector) error {
			_, err := c.Authenticate(context.Background(), connector.AuthRequest{Payload: standingAuth(t)})
			return err
		},
		"health check": func(c *Connector) error {
			return c.HealthCheck(context.Background(), standingAuth(t))
		},
	}
	for name, run := range sessions {
		t.Run(name, func(t *testing.T) {
			held := &heldTimer{}
			c := NewStanding().withDialer(plainDialer(addr)).withPhaseTimer(held.schedule)
			if err := run(c); err != nil {
				t.Fatalf("a probe inside its bound was refused: %v", err)
			}
			if !held.didArm() || !held.didDisarm() {
				t.Fatal("the probe session did not arm and disarm its bound")
			}
		})
	}
}

// A login the server never answers is cut off, by its context or by the read
// budget, and reported as unreachable. Calling it a refused login would park the
// connection.
func TestALoginCutOffIsNotARefusedLogin(t *testing.T) {
	cases := map[string]struct {
		filler string
		cancel bool
	}{
		"context cancelled": {filler: "* OK still working\r\n", cancel: true},
		"budget exceeded":   {filler: "* OK " + strings.Repeat("a", 4096) + "\r\n"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			asked := make(chan struct{})
			conn := neverAnsweringLogin(t, tc.filler, asked)
			if tc.cancel {
				go func() {
					<-asked
					cancel()
				}()
			}

			_, _, err := openSession(ctx, conn, standingCreds(t))
			if !errors.Is(err, ErrUnreachable) || errors.Is(err, ErrLoginRejected) {
				t.Fatalf("err = %v, want unreachable", err)
			}
		})
	}
}

// neverAnsweringLogin greets, takes the LOGIN, and then repeats filler for as
// long as the client reads.
func neverAnsweringLogin(t *testing.T, filler string, asked chan<- struct{}) net.Conn {
	t.Helper()
	server, conn := net.Pipe()
	t.Cleanup(func() {
		//craft:ignore swallowed-errors test pipe teardown; the assertions already ran
		_ = server.Close()
	})
	go func() {
		lines := bufio.NewReader(server)
		if _, err := io.WriteString(server, "* OK [CAPABILITY IMAP4rev1] ready\r\n"); err != nil {
			return
		}
		if _, err := lines.ReadString('\n'); err != nil {
			return
		}
		close(asked)
		for {
			if _, err := io.WriteString(server, filler); err != nil {
				return
			}
		}
	}()
	return conn
}

// A listing larger than a short session may read fails, rather than being
// buffered whole.
func TestAListingPastTheSessionBudgetFails(t *testing.T) {
	addr := listenFlooding(t)
	c := NewStanding().withDialer(func(ctx context.Context, creds Credentials) (*imapclient.Client, net.Conn, error) {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			return nil, nil, err
		}
		return openSession(ctx, conn, creds)
	})

	got, _, err := c.ListContainers(context.Background(), standingAuth(t))
	if !errors.Is(err, connector.ErrUnreachable) {
		t.Fatalf("listed %d mailboxes with err = %v, want the session cut off", len(got), err)
	}
}

// floodingSession lists more names than a short session's budget holds.
type floodingSession struct{ imapserver.Session }

func (s *floodingSession) List(w *imapserver.ListWriter, _ string, _ []string, _ *imapv2.ListOptions) error {
	name := strings.Repeat("a", 1024)
	for sent := 0; sent <= sessionReadBudget; sent += len(name) {
		if err := w.WriteList(&imapv2.ListData{Mailbox: name, Delim: '/'}); err != nil {
			return err
		}
	}
	return nil
}

func listenFlooding(t *testing.T) string {
	t.Helper()
	mem := imapmemserver.New()
	mem.AddUser(imapmemserver.NewUser(memUser, memPass))
	return listenMemWith(t, mem, imapserver.Options{}, func(s imapserver.Session) imapserver.Session {
		return &floodingSession{Session: s}
	})
}

// stallingSession takes a LIST and never answers it.
type stallingSession struct {
	imapserver.Session
	listed  chan<- struct{}
	release <-chan struct{}
}

func (s *stallingSession) List(*imapserver.ListWriter, string, []string, *imapv2.ListOptions) error {
	s.listed <- struct{}{}
	<-s.release
	return errors.New("the test is over")
}

func listenStallingList(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	mem := imapmemserver.New()
	mem.AddUser(imapmemserver.NewUser(memUser, memPass))
	listed, release := make(chan struct{}, 1), make(chan struct{})
	addr := listenMemWith(t, mem, imapserver.Options{}, func(s imapserver.Session) imapserver.Session {
		return &stallingSession{Session: s, listed: listed, release: release}
	})
	// Registered after the server's own cleanup, so it runs first.
	t.Cleanup(func() { close(release) })
	return addr, listed
}

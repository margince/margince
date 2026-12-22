// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imap

// What bounds a whole session with a server the member typed. The client's
// per-response timeout bounds neither its length nor its volume. go-imap also
// accepts a literal of any size.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"

	imapv2 "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

const (
	// sessionReadBudget is what a server may send in a session that reads no
	// message body: room for tens of thousands of mailbox names.
	sessionReadBudget = 4 << 20 // 4 MiB

	// fileDeadline bounds filing a Sent copy, which uploads the attachments and
	// so may outlast a pull on a slow link.
	fileDeadline = 5 * time.Minute
)

var errReadBudget = errors.New("imap: the server sent more than the session allows")

// budgetConn fails the read once the server has sent the session's budget.
type budgetConn struct {
	net.Conn
	read     atomic.Int64
	unbudget atomic.Bool
}

func (b *budgetConn) Read(p []byte) (int, error) {
	n, err := b.Conn.Read(p)
	if b.read.Add(int64(n)) > sessionReadBudget && !b.unbudget.Load() {
		return 0, errReadBudget
	}
	return n, err
}

// liftReadBudget is for the pull's fetch, whose bodies readCapped and the
// window bound instead.
func liftReadBudget(conn net.Conn) {
	if budgeted, ok := conn.(*budgetConn); ok {
		budgeted.unbudget.Store(true)
	}
}

// openSession logs in over conn, within the read budget and ctx. The returned
// connection is the one the client reads.
func openSession(ctx context.Context, conn net.Conn, creds Credentials) (*imapclient.Client, net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, pullDeadline)
	defer cancel()
	budgeted := &budgetConn{Conn: conn}
	client := imapclient.New(budgeted, &imapclient.Options{})
	stop := context.AfterFunc(ctx, func() {
		//craft:ignore swallowed-errors the close IS the cancellation; the command in flight reports the failure
		_ = conn.Close()
	})
	defer stop()
	announceClient(client)
	if err := client.Login(creds.Email, creds.Password).Wait(); err != nil {
		//craft:ignore swallowed-errors best-effort close of a session whose login already failed; the failure below is the one to report
		_ = client.Close()
		// Only the server's own answer refuses a login, and a refusal parks the
		// connection. A login cut off by a bound is retried.
		if _, answered := errors.AsType[*imapv2.Error](err); answered {
			return nil, nil, ErrLoginRejected
		}
		return nil, nil, fmt.Errorf("imap: logging in: %w", errors.Join(ErrUnreachable, err, ctx.Err()))
	}
	return client, budgeted, nil
}

// boundedSession dials a session that closes itself after the given time, or
// when ctx is cancelled. end closes it and must run on every path; a command
// issued before end, a LOGOUT included, is inside the bound.
func (c *Connector) boundedSession(
	ctx context.Context, creds Credentials, after time.Duration,
) (client *imapclient.Client, conn net.Conn, end func(), err error) {
	client, conn, err = c.dial(ctx, creds)
	if err != nil {
		return nil, nil, nil, err
	}
	disarm := abortAfter(conn, after, c.phaseTimerOr())
	stop := context.AfterFunc(ctx, func() {
		//craft:ignore swallowed-errors the close IS the cancellation; the command in flight reports the failure
		_ = conn.Close()
	})
	return client, conn, func() {
		//craft:ignore swallowed-errors best-effort close, after the session has already answered
		_ = client.Close()
		stop()
		disarm()
	}, nil
}

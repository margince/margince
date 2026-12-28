// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imap

// A server the member typed can send any reply. None of them may make this
// process hold more than its budget or end it.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// replies is what a scripted server sends for a command before it answers OK.
// <tag> in one stands for the tag of the command.
type replies map[string]string

// scriptedDialer opens real sessions on a server that answers from the script.
func scriptedDialer(t *testing.T, script replies) func(context.Context, Credentials) (*imapclient.Client, net.Conn, error) {
	t.Helper()
	return func(ctx context.Context, creds Credentials) (*imapclient.Client, net.Conn, error) {
		server, conn := net.Pipe()
		t.Cleanup(func() {
			//craft:ignore swallowed-errors test pipe teardown; the assertions already ran
			_ = server.Close()
		})
		go answerFrom(server, script)
		return openSession(ctx, conn, creds)
	}
}

// answerFrom ends when the client hangs up, which is how a cut-off session looks
// from the server.
func answerFrom(server net.Conn, script replies) {
	if _, err := io.WriteString(server, "* OK [CAPABILITY IMAP4rev1] ready\r\n"); err != nil {
		return
	}
	lines := bufio.NewScanner(server)
	for lines.Scan() {
		tag, command, _ := strings.Cut(lines.Text(), " ")
		for name, reply := range script {
			if !strings.HasPrefix(command, name) {
				continue
			}
			if _, err := io.WriteString(server, strings.ReplaceAll(reply, "<tag>", tag)); err != nil {
				return
			}
		}
		if _, err := io.WriteString(server, tag+" OK done\r\n"); err != nil {
			return
		}
	}
}

const oneMessage = "* 1 EXISTS\r\n* OK [UIDVALIDITY 1] valid\r\n"

// Unbounded, the nested reply ends the test binary: a stack overflow passes
// every recover.
func TestAReplyNestedTooDeeplyEndsTheSessionAndNotTheProcess(t *testing.T) {
	nested := "* 1 FETCH (BODYSTRUCTURE " + strings.Repeat("(", 4<<20) + "\r\n"
	sessions := map[string]struct {
		script replies
		run    func(*Connector) error
	}{
		"list containers": {replies{"LIST": nested}, func(c *Connector) error {
			_, _, err := c.ListContainers(context.Background(), standingAuth(t))
			return err
		}},
		"look in Sent": {replies{"LIST": nested}, func(c *Connector) error {
			_, err := c.filedInSent(context.Background(), standingCreds(t), "id@example.test")
			return err
		}},
		"a pull's fetch": {replies{"EXAMINE": oneMessage, "FETCH": nested}, func(c *Connector) error {
			_, err := c.Sync(context.Background(), standingAuth(t), nil, &recordingSink{})
			return err
		}},
	}
	for name, tc := range sessions {
		t.Run(name, func(t *testing.T) {
			c := NewStanding().withDialer(scriptedDialer(t, tc.script))
			if err := tc.run(c); !errors.Is(err, connector.ErrUnreachable) {
				t.Fatalf("err = %v, want the session cut off", err)
			}
		})
	}
}

// Only a body is streamed. The parser holds every other part of a fetched
// message whole, so those stay inside the budget during a pull too.
func TestAFetchedPartTheParserHoldsIsInsideTheBudget(t *testing.T) {
	size := 4 * sessionReadBudget
	envelope := fmt.Sprintf("* 1 FETCH (ENVELOPE (NIL {%d}\r\n%s", size, strings.Repeat("a", size))
	c := NewStanding().withDialer(scriptedDialer(t, replies{"EXAMINE": oneMessage, "FETCH": envelope}))

	if _, err := c.Sync(context.Background(), standingAuth(t), nil, &recordingSink{}); !errors.Is(err, connector.ErrUnreachable) {
		t.Fatalf("err = %v, want the session cut off", err)
	}
}

// Bodies are given back to the budget, those of a message too large to capture
// included. So one oversized message costs a pull that message and no other.
func TestAPullReadsBodiesPastTheSessionBudget(t *testing.T) {
	var fetched strings.Builder
	oversized := rfc822(1) + strings.Repeat("a", maxRawLen+sessionReadBudget)
	for n, raw := range []string{oversized, rfc822(2) + strings.Repeat("b", sessionReadBudget), rfc822(3) + strings.Repeat("c", sessionReadBudget)} {
		fmt.Fprintf(&fetched, "* %d FETCH (UID %d BODY[] {%d}\r\n%s)\r\n", n+1, n+1, len(raw), raw)
	}
	c := NewStanding().withDialer(scriptedDialer(t, replies{
		"EXAMINE": "* 3 EXISTS\r\n* OK [UIDVALIDITY 1] valid\r\n", "FETCH": fetched.String(),
	}))
	sink := &recordingSink{}

	if _, err := c.Sync(context.Background(), standingAuth(t), nil, sink); err != nil {
		t.Fatalf("the pull failed: %v", err)
	}
	if len(sink.records) != 2 {
		t.Fatalf("captured %d messages, want the 2 that are not oversized", len(sink.records))
	}
}

// Listing the set the server names would fill memory: this one holds every UID.
func TestASearchAnsweredWithEveryUIDIsNotExpanded(t *testing.T) {
	c := NewStanding().withDialer(scriptedDialer(t, replies{
		"LIST":       "* LIST (\\Sent) NIL Sent\r\n",
		"UID SEARCH": "* ESEARCH (TAG \"<tag>\") UID ALL 1:4294967295\r\n",
	}))

	filed, err := c.filedInSent(context.Background(), standingCreds(t), "id@example.test")
	if err != nil || !filed {
		t.Fatalf("filed = %v, err = %v, want the message found", filed, err)
	}
}

// Sessions share one budget. When a flood has spent it, a large session is cut
// off, an ordinary one goes on, and closing gives the bytes back.
func TestEverySessionTogetherIsBounded(t *testing.T) {
	flood := &budgetConn{Conn: endlessConn{}}
	flood.hold(processReadBudget)

	large, ordinary := &budgetConn{Conn: endlessConn{}}, &budgetConn{Conn: endlessConn{}}
	t.Cleanup(func() { closeAll(t, large, ordinary) })
	if _, err := io.CopyN(io.Discard, ordinary, sessionFairShare); err != nil {
		t.Fatalf("a session inside its share was cut off: %v", err)
	}
	if _, err := io.CopyN(io.Discard, large, 2*sessionFairShare); !errors.Is(err, errReadBudget) {
		t.Fatalf("err = %v, want a session past its share cut off", err)
	}

	closeAll(t, flood, flood)
	after := &budgetConn{Conn: endlessConn{}}
	t.Cleanup(func() { closeAll(t, after) })
	if _, err := io.CopyN(io.Discard, after, 2*sessionFairShare); err != nil {
		t.Fatalf("the closed flood still holds the budget: %v", err)
	}
}

func closeAll(t *testing.T, conns ...net.Conn) {
	t.Helper()
	for _, conn := range conns {
		if err := conn.Close(); err != nil {
			t.Errorf("closing: %v", err)
		}
	}
}

// endlessConn is a server that never stops sending.
type endlessConn struct{ net.Conn }

func (endlessConn) Read(p []byte) (int, error) { return len(p), nil }
func (endlessConn) Close() error               { return nil }

// The SMTP server is the member's to type as well, and net/smtp keeps a
// multi-line reply of any length.
func TestAnEndlessSMTPReplyIsCutOff(t *testing.T) {
	server, conn := net.Pipe()
	t.Cleanup(func() {
		//craft:ignore swallowed-errors test pipe teardown; the assertions already ran
		_ = server.Close()
	})
	sent := make(chan int, 1)
	go func() {
		total, line := 0, "220-"+strings.Repeat("a", 1020)+"\r\n"
		for {
			n, err := io.WriteString(server, line)
			total += n
			if err != nil {
				sent <- total
				return
			}
		}
	}()
	c := NewStanding().WithSMTPTransport(func(context.Context, string, string) (net.Conn, error) { return conn, nil }, nil)
	creds := standingCreds(t)
	creds.SMTP = &SMTPSettings{Host: creds.Host, Port: defaultSMTPPortStartTLS, Security: SMTPSecurityStartTLS}

	if err := c.checkSMTP(context.Background(), creds); !errors.Is(err, ErrSendUnreachable) {
		t.Fatalf("err = %v, want unreachable", err)
	}
	if got := <-sent; got > 2*sessionReadBudget {
		t.Fatalf("read %d bytes of the reply, want the session budget to stop it", got)
	}
}

// Body bytes come off the wire before they can be given back, so a session near
// its budget still reads a body.
func TestABodyIsReadByASessionNearItsBudget(t *testing.T) {
	conn := &budgetConn{Conn: endlessConn{}}
	t.Cleanup(func() { closeAll(t, conn) })
	conn.hold(sessionReadBudget - readChunk/2)

	body := streamedBody{Reader: conn, conn: conn}
	if _, err := io.CopyN(io.Discard, body, 8*readChunk); err != nil {
		t.Fatalf("the body was cut off: %v", err)
	}
	if _, err := io.CopyN(io.Discard, conn, 2*readChunk); !errors.Is(err, errReadBudget) {
		t.Fatalf("err = %v, want bytes outside a body cut off", err)
	}
}

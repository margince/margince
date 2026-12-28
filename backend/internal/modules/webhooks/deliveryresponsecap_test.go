// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// rawReceiver reads one delivery and answers with the given bytes.
func rawReceiver(t *testing.T, answer string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
		<-done
	})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		req, err := http.ReadRequest(bufio.NewReader(conn))
		if err == nil {
			_, err = io.Copy(io.Discard, req.Body)
		}
		if err == nil {
			// The sender may hang up mid-answer, which is the behaviour under test.
			_, err = io.WriteString(conn, answer)
		}
		if closeErr := conn.Close(); err != nil || closeErr != nil {
			t.Log(err, closeErr)
		}
	}()
	return "http://" + ln.Addr().String()
}

func TestAReceiversResponseHeaderIsReadOnlyUpToTheCap(t *testing.T) {
	fill := func(n int) string { return "HTTP/1.1 200 OK\r\nX-Fill: " + strings.Repeat("a", n) + "\r\n\r\n" }
	for _, tc := range []struct {
		name, answer, failure string
	}{
		{"a header past the cap", fill(maxResponseHeaderBytes), errResponseHeaderTooLarge.Error()},
		{"a large header under the cap", fill(maxResponseHeaderBytes / 2), ""},
	} {
		d, sealed := testDeliverer(t, loopbackClient(nil))
		target := attemptTarget{
			deliveryID: ids.NewV7(), subID: ids.NewV7(), targetURL: rawReceiver(t, tc.answer),
			sealedSecret: sealed, payload: []byte(`{}`),
		}
		got := d.attempt(context.Background(), target, allowSend)
		if tc.failure == "" && got != (outcome{statusCode: http.StatusOK}) {
			t.Errorf("%s: attempt = %+v, want 200", tc.name, got)
		}
		if tc.failure != "" && !strings.Contains(got.failure, tc.failure) {
			t.Errorf("%s: failure = %q, want %q", tc.name, got.failure, tc.failure)
		}
	}
}

// A receiver that sends more than is read and then keeps the connection open
// must not hold the delivery: closing the answer ends it.
func TestAnAnswerThatNeverEndsIsLeftAtTheCap(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hungUp := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			hungUp <- err
			return
		}
		reader := bufio.NewReader(conn)
		giveUp := time.AfterFunc(10*time.Second, func() { hungUp <- errors.Join(errors.New("the sender did not hang up"), conn.Close()) })
		defer giveUp.Stop()
		req, err := http.ReadRequest(reader)
		if err == nil {
			_, err = io.Copy(io.Discard, req.Body)
		}
		if err == nil {
			_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 1000000\r\n\r\n"+strings.Repeat("a", maxResponseBytes+100))
		}
		if err == nil {
			// Blocks until the sender hangs up.
			_, _ = reader.ReadByte()
		}
		hungUp <- errors.Join(err, conn.Close(), ln.Close())
	}()
	d, sealed := testDeliverer(t, loopbackClient(nil))
	got := d.attempt(context.Background(), attemptTarget{
		deliveryID: ids.NewV7(), subID: ids.NewV7(), targetURL: "http://" + ln.Addr().String(),
		sealedSecret: sealed, payload: []byte(`{}`),
	}, allowSend)
	if got != (outcome{statusCode: http.StatusOK}) {
		t.Errorf("attempt = %+v, want 200", got)
	}
	if err := <-hungUp; err != nil {
		t.Error(err)
	}
}

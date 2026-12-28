// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package closing releases a stream or connection whose result is already settled.
//
// Held by: TestTheQuietCloseIsWrittenOnce (backend/gates/onequietclose_test.go)
package closing

import (
	"errors"
	"io"
	"log/slog"
	"net"

	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// A mail server writes part of its error text, up to the client's read limit.
const loggedErrorBytes = 512

// Logged closes c and logs a failure at debug level, unless c was already closed.
// Use it after a read, or on an error path. A written file needs its close error checked.
// Defer a response body inside a func literal, because bodyclose misses `defer closing.Logged(resp.Body)`.
func Logged(c io.Closer) {
	err := c.Close()
	if err == nil || errors.Is(err, net.ErrClosed) {
		return
	}
	slog.Debug("closing a finished stream failed", "err", textcut.BytesMarked(err.Error(), loggedErrorBytes, "…"))
}

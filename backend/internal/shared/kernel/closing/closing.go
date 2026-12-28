// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package closing releases a stream or connection whose result is already settled.
//
// Held by: TestTheQuietCloseIsWrittenOnce (backend/gates/onequietclose_test.go)
package closing

import (
	"io"
	"log/slog"
)

// Logged closes c and logs a failure at debug level. Use it after a read, or on
// an error path. A written file needs its close error checked.
func Logged(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("closing a finished stream failed", "err", err)
	}
}

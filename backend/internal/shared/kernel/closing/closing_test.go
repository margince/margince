// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package closing

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

type countingCloser struct {
	closes int
	err    error
}

func (c *countingCloser) Close() error {
	c.closes++
	return c.err
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &out
}

func TestACleanCloseHappensOnceAndLogsNothing(t *testing.T) {
	logged := captureLog(t)
	c := &countingCloser{}
	Logged(c)
	if c.closes != 1 {
		t.Errorf("closed %d times, want 1", c.closes)
	}
	if logged.Len() != 0 {
		t.Errorf("a clean close logged %q", logged)
	}
}

func TestAFailedCloseIsLoggedAtDebug(t *testing.T) {
	logged := captureLog(t)
	c := &countingCloser{err: errors.New("already gone")}
	Logged(c)
	if c.closes != 1 {
		t.Errorf("closed %d times, want 1", c.closes)
	}
	if line := logged.String(); !strings.Contains(line, "level=DEBUG") || !strings.Contains(line, "already gone") {
		t.Errorf("log = %q, want one debug line with the close error", line)
	}
}

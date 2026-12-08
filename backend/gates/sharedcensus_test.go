// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

// A census more than one gate reads, built once per test binary. The tree does
// not change while the gates run, so a second build gives the first build's
// answer at the first build's cost.

import (
	"sync"
	"testing"
)

// sharedCensus holds one census for every gate that reads it. Readers share the
// value, so none may modify it.
type sharedCensus[T any] struct {
	mu    sync.Mutex
	built bool
	value T
}

// get answers the census, and the first caller builds it. A build in a failed
// test is not kept. The next caller builds again and fails the same way, and
// never reads a census that missed part of the tree.
func (c *sharedCensus[T]) get(t testing.TB, build func() T) T {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.built {
		return c.value
	}
	value := build()
	if t.Failed() {
		return value
	}
	c.value, c.built = value, true
	return value
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package clock is the time source a caller injects, so a test sets the instant.
package clock

import "time"

// Clock reads the current instant.
type Clock func() time.Time

// Now lets a Clock stand where an interface with a Now method is asked for.
func (c Clock) Now() time.Time { return c() }

// System reads the process's wall clock.
func System() time.Time { return time.Now() }

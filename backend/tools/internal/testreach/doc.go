// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package testreach reads a `git diff -U0` and finds the Go tests it reaches
// through the tests' own code. changed-tests repeats those tests, and
// test-select adds them to what coverage picks.
package testreach

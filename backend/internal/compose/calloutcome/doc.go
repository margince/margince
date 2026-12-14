// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package calloutcome holds the scheduling rules of a recorded call outcome.
// It decides when the next attempt falls and which time a seller may enter.
// It reads no database, so the clock and the seller's working hours come in as arguments.
package calloutcome

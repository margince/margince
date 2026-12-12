// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package deliverystop keeps stopped email deliveries out of automatic retries.
package deliverystop

// State records whether a waiting delivery has begun sending or been handed over.
type State struct{ Waiting, Running, Handover bool }

// Allowed excludes a running attempt and every handover whose outcome may be unknown.
func Allowed(state State) bool { return state.Waiting && !state.Running && !state.Handover }

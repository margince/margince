// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package deliverystop keeps stopped email deliveries out of automatic retries.
package deliverystop

// SenderReason is the stored reason of a delivery its sender took back before it left.
const SenderReason = "the sender stopped this message before it left"

// State records whether a waiting delivery has begun sending or been handed over.
type State struct{ Waiting, Running, Handover bool }

// Allowed excludes a running attempt and every handover whose outcome may be unknown.
func Allowed(state State) bool { return state.Waiting && !state.Running && !state.Handover }

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package timeorder keeps missing dates last in either direction.
package timeorder

import "time"

// SoonestFirst puts dated obligations ahead of undated ones.
func SoonestFirst(a, b *time.Time) int {
	switch {
	case a == b:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	default:
		return a.Compare(*b)
	}
}

// NewestFirst keeps an unknown event time behind every known event.
func NewestFirst(a, b *time.Time) int {
	if a == nil || b == nil {
		return SoonestFirst(a, b)
	}
	return b.Compare(*a)
}

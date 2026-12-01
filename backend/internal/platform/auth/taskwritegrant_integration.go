// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package auth

// LimitWorkGiversForTest lowers the cap on distinct task givers one check asks
// about, and returns what restores it. A test needs it because filling the real
// cap takes dozens of members.
func LimitWorkGiversForTest(limit int) (restore func()) {
	previous := maxWorkGivers
	maxWorkGivers = limit
	return func() { maxWorkGivers = previous }
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegram

import "strings"

// IsBareStart says text is what Telegram itself sends when someone presses
// Start on a bot. A start command with a value after it came from a link, and a
// link names what its reader wanted.
func IsBareStart(text string) bool { return strings.TrimSpace(text) == "/start" }

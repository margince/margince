// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegram

import "strings"

// StartPayload is the value a t.me link put in its `start` parameter. Telegram
// sends it to the bot as "/start <value>" when the reader presses Start. Any
// other text comes back unchanged.
func StartPayload(text string) string {
	if payload, linked := strings.CutPrefix(text, "/start "); linked {
		return payload
	}
	return text
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestImportedMeetingRemindersKeepTheirIdentity(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 8, 6, 9, 0, 0, 0, time.UTC)
	for _, lang := range Languages() {
		notice := For(string(lang)).MeetingMessage("Renewal call", "", "", "https://example.com/meeting", at, at.Add(time.Hour))
		body := "From: a@example.com\nTo: b@example.com\n\n" + notice.Text
		if !IsMeetingReminder(notice.Title, textlang.MessageOpening(body, 128)) {
			t.Errorf("%s: imported reminder was lost", lang)
		}
		if IsMeetingReminder("Reminder: offer", "Your meeting is coming up. I will send the offer today.") || IsMeetingReminder(notice.Title, "I will send the offer today.\n\n"+notice.Text) {
			t.Errorf("%s: a human promise was lost", lang)
		}
	}
}

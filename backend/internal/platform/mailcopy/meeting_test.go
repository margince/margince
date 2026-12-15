// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestImportedMeetingRemindersKeepTheirIdentity(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 8, 6, 9, 0, 0, 0, time.UTC)
	for _, lang := range Languages() {
		// A title may start with a space, which the subject and the body both keep.
		for _, title := range []string{"Renewal call", " Renewal", strings.Repeat("Quarterly renewal review ", 8)} {
			notice := For(string(lang)).MeetingMessage(title, "", "", "https://example.com/meeting", at, at.Add(time.Hour))
			body := "From: a@example.com\nTo: b@example.com\n\n" + notice.Text
			if !IsMeetingReminder(notice.Title, textlang.OwnWords(body)) {
				t.Errorf("%s: imported reminder %q was lost", lang, title)
			}
		}
		notice := For(string(lang)).MeetingMessage("Renewal call", "", "", "https://example.com/meeting", at, at.Add(time.Hour))
		if IsMeetingReminder("Reminder: offer", "Your meeting is coming up. I will send the offer today.") || IsMeetingReminder(notice.Title, "I will send the offer today.\n\n"+notice.Text) {
			t.Errorf("%s: a human promise was lost", lang)
		}
		prefix, intro, _ := For(string(lang)).meetingWords()
		if IsMeetingReminder(prefix+"Renewal · 4 Jun 2026", intro+" I will send the offer today.") {
			t.Errorf("%s: a human mail that reuses the reminder's subject and intro lost its promise", lang)
		}
		if IsMeetingReminder(prefix+"Renewal · 4 Jun 2026", intro+"\n\nRenewal offer: I will send the offer today.") {
			t.Errorf("%s: a human mail whose line only starts with the title lost its promise", lang)
		}
		if IsMeetingReminder(prefix+"I will send the offer today. Renewal discussion · 4 Jun 2026", intro+"\n\nI will send the offer today.") {
			t.Errorf("%s: a human mail whose line only starts the subject's title lost its promise", lang)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheChannelGuardBlocksWhatTheContactGuardBlocks(t *testing.T) {
	t.Parallel()
	mail := PurposeRow{ID: ids.UUID{1}.String(), Class: ClassBusinessCorrespondence}
	phone := PurposeRow{ID: ids.UUID{2}.String(), Class: ClassPhoneOutreach}
	cases := []struct {
		name    string
		purpose PurposeRow
		answer  recordedAnswer
		want    string
		reason  string
	}{
		{"withdrawn mail", mail, recordedAnswer{state: string(StateWithdrawn)}, VerdictBlocked, ReasonObjection},
		{"granted mail", mail, recordedAnswer{state: string(StateGranted), confirmed: true}, VerdictAllowed, ReasonSaidWeMayWrite},
		{"nothing recorded", mail, recordedAnswer{}, VerdictUnknown, ReasonNoConnection},
		{"phone has no path", phone, recordedAnswer{}, VerdictBlocked, ReasonNoCallPath},
		{"withdrawn phone", phone, recordedAnswer{state: string(StateWithdrawn)}, VerdictBlocked, ReasonObjection},
	}
	for _, c := range cases {
		got, err := channelGuardOf(c.purpose, c.answer, contactStopView{}, eventGrounds{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Verdict != c.want || got.ReasonCode != c.reason {
			t.Errorf("%s: %+v, want %s %s", c.name, got, c.want, c.reason)
		}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import "testing"

func TestHomeShowsTheSendersWordsWithoutTheQuotedThread(t *testing.T) {
	text := "Please wait until next week.\n\nOn Tuesday, Ada wrote:\n> Call today."
	if got := homeEmailExcerpt(&text, nil, "complete"); got == nil || *got != "Please wait until next week." {
		t.Errorf("got %v", got)
	}
	for _, body := range []string{"On Tuesday, Ada wrote:\n> Call now.\n\nNext week.", "Hi\n > Call today.\nTomorrow.", "", "> Call today.", "\n  > Please send the file."} {
		if got := homeEmailExcerpt(&body, nil, "complete"); got != nil {
			t.Errorf("quoted text became an excerpt: %s", *got)
		}
	}
}

func TestHomeQuotesOnlyABodyKnownToBeTheSendersOwn(t *testing.T) {
	text := "Please wait until next week."
	for _, own := range []string{"complete", "partial"} {
		if homeEmailExcerpt(&text, nil, own) == nil {
			t.Errorf("a %s body lost its excerpt", own)
		}
	}
	for _, other := range []string{"forwarded", "unreadable", "unverifiable", "unassessed"} {
		if got := homeEmailExcerpt(&text, nil, other); got != nil {
			t.Errorf("a %s body was quoted as the sender's words: %s", other, *got)
		}
	}
}

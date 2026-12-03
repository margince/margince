// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/stateddeadline"
)

// held is how firmly a draft already asks for an answer by some time.
type held int

const (
	heldNone held = iota
	// heldInWords may be a duration the text only reports: "we delivered within
	// eleven days". So the answer may keep it alone or add the sentence.
	heldInWords
	heldDated
)

// deadlineHeld reads whether a draft already asks for an answer by a date
// still ahead, or by a time it names in words. Only a date after a deadline
// word counts. A meeting date or a passed deadline leaves room for the sentence.
func deadlineHeld(today time.Time, source string) held {
	sent := stateddeadline.Day{}
	if !today.IsZero() {
		sent = stateddeadline.SentDay(today, today.Location())
	}
	if due, named := stateddeadline.In(source, sent); named && (today.IsZero() || due.String() >= sent.String()) {
		return heldDated
	}
	if stateddeadline.AskedInWords(source) {
		return heldInWords
	}
	return heldNone
}

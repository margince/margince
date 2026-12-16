// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcore

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// TurnTextRunes bounds the text of every turn a draft reads, whoever wrote it.
// One bound for all of them keeps a follow-up from reading our own earlier
// mail at half the length it reads theirs.
const TurnTextRunes = 800

// Turn is one exchange of the conversation as a drafting prompt reads it.
type Turn struct {
	ID   string
	Kind crmcontracts.ActivityKind
	// Ours and SideKnown are activities.WroteItOurSide for the row: who wrote
	// it, never which way it travelled.
	Ours, SideKnown bool
	At              time.Time
	// DateOnly says At is a day entry's anchor, so only its date is known.
	DateOnly bool
	Subject  string
	// Text is the authored opening of the message or note. A task or a call
	// has none and carries only a subject.
	Text string
	// Logged marks a note or meeting a rep wrote down. It is context for the
	// draft, never the message being continued.
	Logged bool
	// SenderID is the contact who sent the message, empty when capture did not
	// resolve one. Conversation leaves it empty; a caller that knows senders
	// fills it so LanguageEvidence can prefer the addressee's mail.
	SenderID string
}

// TurnText is the opening of a stored body, bounded the way every turn is.
func TurnText(body string) string {
	return Opening(body, TurnTextRunes)
}

// Opening is textlang.MessageOpening, cut before a link the bound would split.
// A cut link names another address, and the link check would accept it as ours.
// Only the run the bound splits is read.
func Opening(body string, maxRunes int) string {
	opening := textlang.MessageOpening(body, maxRunes)
	rest := strings.TrimPrefix(textlang.OwnWords(body), opening)
	if next, _ := utf8.DecodeRuneInString(rest); rest == "" || unicode.IsSpace(next) {
		return opening
	}
	runStart := 0
	if at := strings.LastIndexFunc(opening, unicode.IsSpace); at >= 0 {
		_, size := utf8.DecodeRuneInString(opening[at:])
		runStart = at + size
	}
	if specifics.LinkPattern.MatchString(opening[runStart:]) {
		return strings.TrimSpace(opening[:runStart])
	}
	return opening
}

// TheirWord says the other side wrote this turn.
func (t Turn) TheirWord() bool {
	return t.SideKnown && !t.Ours
}

// OurWord says our side wrote this turn.
func (t Turn) OurWord() bool {
	return t.SideKnown && t.Ours
}

// FromThem says the other side wrote this activity: the row's voice where it
// names a side, and the transport where it does not. A row neither answers is
// not theirs, so a draft that cannot tell treats it as context.
func FromThem(activity crmcontracts.Activity) bool {
	ours, known := activities.WroteItOurSide(activity)
	return known && !ours
}

// Conversation folds newest-first activities into at most limit turns. It
// decides which rows a draft reads and how much of each. The reply drafter
// hands it a thread. The contact and lead drafters hand it recent activity.
//
// A row is left out in three cases. Its content is withheld from this reader.
// It is the anchor itself. It is a note or meeting that records no contact
// (see IsLoggedTouch). Our own sent mail keeps its text, so a follow-up knows
// what we already asked.
func Conversation(rows []crmcontracts.Activity, anchor *crmcontracts.Activity, now time.Time, zone *time.Location, limit int) []Turn {
	var turns []Turn
	for _, activity := range rows {
		if len(turns) == limit {
			break
		}
		if anchor != nil && activity.Id == anchor.Id {
			continue
		}
		if activity.ContentState != nil && *activity.ContentState == crmcontracts.ActivityContentStateWithheld {
			continue
		}
		logged := IsLoggedKind(activity.Kind)
		if logged && !IsLoggedTouch(activity, now, zone) {
			continue
		}
		turn := Turn{
			ID:       activity.Id.String(),
			Kind:     activity.Kind,
			At:       activity.OccurredAt,
			DateOnly: occurredday.IsDay(activity.OccurredPrecision),
			Logged:   logged,
		}
		turn.Ours, turn.SideKnown = activities.WroteItOurSide(activity)
		if activity.Subject != nil {
			turn.Subject = *activity.Subject
		}
		if record := activities.MeetingRecordBody(activity); record != nil && (logged || activity.Kind == crmcontracts.ActivityKindEmail) {
			turn.Text = TurnText(*record)
		}
		turns = append(turns, turn)
	}
	return turns
}

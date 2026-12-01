// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// What the buyer said they want, read from their own words.
//
// Only a contact in this meeting's room can state it, matched by contact id.
// A seller's message, a colleague's note, a referrer, a shared mailbox, an
// invitation or an invitation reply never does, whatever its text says.

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// Intent is the buyer's stated request, quoted and cited.
type Intent struct {
	Sentence Sentence
	// Author names who asked, for the lines built on the request.
	Author string
}

const (
	intentQuoteRunes = 280
	// A message shorter than this after its greeting is an acknowledgement.
	intentMinRunes = 40
	// A first line this short that ends in a comma or "!" is a greeting.
	greetingMaxRunes = 40
	// A request older than this before the meeting is not why it was booked.
	intentWindow = 90 * 24 * time.Hour
)

// statedIntentFor reads the buyer's request: an open priority or success
// criterion they named first, else the newest message one of them wrote.
func statedIntentFor(in Input, ranked *rankedClaims) *Intent {
	said := in.words()
	for _, claim := range ranked.all(openOfKind(kindPriority, kindSuccessCriterion)) {
		quote := intentQuote(claim.Body)
		if quote == "" || (claim.OccurredAt != nil && !recentForIntent(in, claim.OccurredAt.At)) {
			continue
		}
		return &Intent{
			Sentence: Sentence{
				Text:     fmt.Sprintf(said.Say(intentWords.Claim), said.whom(claim), quote),
				Nature:   natureFact,
				Evidence: []Evidence{{EntityType: citeActivity, EntityID: claim.SourceID}},
			},
			Author: claim.ContactName,
		}
	}
	for i := len(in.Excerpts) - 1; i >= 0; i-- {
		excerpt := in.Excerpts[i]
		if !buyerWrote(in, excerpt) {
			continue
		}
		quote := intentQuote(ownText(excerpt))
		if quote == "" {
			continue
		}
		return &Intent{
			Sentence: Sentence{
				Text:     fmt.Sprintf(said.Say(intentWords.Message), excerpt.RoomAuthor, said.dates.Day(excerpt.At), quote),
				Nature:   natureFact,
				Evidence: []Evidence{{EntityType: citeActivity, EntityID: excerpt.ActivityID}},
			},
			Author: excerpt.RoomAuthor,
		}
	}
	return nil
}

// buyerWrote reports a recent message a room contact wrote that is not
// calendar traffic.
func buyerWrote(in Input, excerpt ExcerptIn) bool {
	return excerpt.RoomAuthor != "" && excerpt.CalendarMethod == "" && recentForIntent(in, excerpt.At)
}

func recentForIntent(in Input, at time.Time) bool {
	return !at.Before(in.StartsAt.Add(-intentWindow))
}

// buyerStated reports whether every record a sentence cites is a request the
// buyer made: the floor's intent source, or a message a room contact wrote.
func buyerStated(in Input, floor *Intent, cited []Evidence) bool {
	if len(cited) == 0 {
		return false
	}
	for _, one := range cited {
		if floor != nil && one == floor.Sentence.Evidence[0] {
			continue
		}
		if !roomContactWrote(in, one) {
			return false
		}
	}
	return true
}

func roomContactWrote(in Input, cited Evidence) bool {
	if cited.EntityType != citeActivity {
		return false
	}
	for _, excerpt := range in.Excerpts {
		if excerpt.ActivityID == cited.EntityID {
			return buyerWrote(in, excerpt)
		}
	}
	return false
}

// ownText is the message without the quoted or forwarded thread under it. The
// mail quote rules apply to every kind: a pasted reply quotes the same way.
func ownText(excerpt ExcerptIn) string {
	text := excerpt.Text
	runes := mailquote.OwnEnd(mailquote.MailKind, excerpt.Subject, &text)
	if runes == nil {
		return text
	}
	return textcut.Runes(text, *runes)
}

// intentQuote is the first two sentences of what they wrote, greeting
// dropped, or "" when too little is left to be a request.
func intentQuote(body string) string {
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) > 1 && isGreeting(lines[0]) {
		lines = lines[1:]
	}
	text := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	text = leadSentences(text, 2)
	if utf8.RuneCountInString(text) < intentMinRunes {
		return ""
	}
	return textcut.RunesMarked(text, intentQuoteRunes, "…")
}

func isGreeting(line string) bool {
	line = strings.TrimSpace(line)
	return utf8.RuneCountInString(line) <= greetingMaxRunes &&
		(strings.HasSuffix(line, ",") || strings.HasSuffix(line, "!"))
}

// leadSentences keeps the first n sentences of text.
func leadSentences(text string, n int) string {
	count := 0
	for i, r := range text {
		if r != '.' && r != '?' && r != '!' {
			continue
		}
		next := i + 1
		if next < len(text) && text[next] != ' ' {
			continue
		}
		count++
		if count == n {
			return text[:next]
		}
	}
	return text
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// What the buyer said they want, read from their own words.
//
// Only the other side can state it. A seller's message, a colleague's note, an
// invitation or an invitation reply never does, whatever its text says, and a
// sender matched to nobody in the room is shown as unmatched.

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// Intent is the buyer's stated request, quoted and cited.
type Intent struct {
	Sentence Sentence
	// Author names who asked, for the lines built on the request. Empty when
	// the sender matched nobody in the room.
	Author string
	// Unmatched marks a request whose sender matched nobody in the room.
	Unmatched bool
}

const (
	intentQuoteRunes = 280
	// A message shorter than this after its greeting is an acknowledgement.
	intentMinRunes = 40
	// A first line this short that ends in a comma or "!" is a greeting.
	greetingMaxRunes = 40
)

// statedIntentFor reads the buyer's request: an open priority or success
// criterion they named first, else the newest message one of them wrote.
func statedIntentFor(in Input, ranked *rankedClaims) *Intent {
	said := in.words()
	for _, claim := range ranked.all(openOfKind(kindPriority, kindSuccessCriterion)) {
		quote := intentQuote(claim.Body)
		if quote == "" {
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
	var unmatched *Intent
	for i := len(in.Excerpts) - 1; i >= 0; i-- {
		excerpt := in.Excerpts[i]
		author, known := buyerAuthor(in, excerpt)
		if !known && (unmatched != nil || !unmatchedInbound(excerpt)) {
			continue
		}
		quote := intentQuote(ownText(excerpt))
		if quote == "" {
			continue
		}
		cite := []Evidence{{EntityType: citeActivity, EntityID: excerpt.ActivityID}}
		if known {
			return &Intent{
				Sentence: Sentence{
					Text:     fmt.Sprintf(said.Say(intentWords.Message), author, said.dates.Day(excerpt.At), quote),
					Nature:   natureFact,
					Evidence: cite,
				},
				Author: author,
			}
		}
		unmatched = &Intent{
			Sentence: Sentence{
				Text:     fmt.Sprintf(said.Say(intentWords.Unmatched), said.dates.Day(excerpt.At), quote),
				Nature:   natureFact,
				Evidence: cite,
			},
			Unmatched: true,
		}
	}
	return unmatched
}

// buyerAuthor names the attendee who wrote this message, when one did and the
// message is not calendar traffic.
func buyerAuthor(in Input, excerpt ExcerptIn) (string, bool) {
	if excerpt.CalendarMethod != "" || excerpt.Speaker == nil {
		return "", false
	}
	switch excerpt.Speaker.Kind {
	case contactbrief.SpeakerThem:
		if len(in.Attendees) == 1 {
			return in.Attendees[0].FullName, true
		}
	case contactbrief.SpeakerContact:
		for _, attendee := range in.Attendees {
			if strings.EqualFold(attendee.FullName, excerpt.Speaker.Name) {
				return attendee.FullName, true
			}
		}
	}
	return "", false
}

// unmatchedInbound is a message from outside that names no author the records
// know, and is not calendar traffic.
func unmatchedInbound(excerpt ExcerptIn) bool {
	return excerpt.CalendarMethod == "" && excerpt.Speaker != nil &&
		excerpt.Speaker.Kind == contactbrief.SpeakerUnresolved &&
		excerpt.Direction == string(crmcontracts.ActivityDirectionInbound)
}

// buyerStated reports whether a cited record is a request the buyer made: the
// floor's intent source, or a message an attendee wrote.
func buyerStated(in Input, floor *Intent, cited []Evidence) bool {
	if len(cited) == 0 {
		return false
	}
	for _, one := range cited {
		if floor != nil && one == floor.Sentence.Evidence[0] {
			continue
		}
		if !attendeeWrote(in, one) {
			return false
		}
	}
	return true
}

func attendeeWrote(in Input, cited Evidence) bool {
	if cited.EntityType != citeActivity {
		return false
	}
	for _, excerpt := range in.Excerpts {
		if excerpt.ActivityID == cited.EntityID {
			_, known := buyerAuthor(in, excerpt)
			return known
		}
	}
	return false
}

// ownText is the message without the quoted thread under it.
func ownText(excerpt ExcerptIn) string {
	text := excerpt.Text
	if end := mailquote.OwnEnd(excerpt.Kind, excerpt.Subject, &text); end != nil && *end <= len(text) {
		text = text[:*end]
	}
	return text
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

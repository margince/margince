// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// What the buyer said they want, read from their own words.
//
// Only the buyer's side can state it (buyerSide), matched by contact id. Our own
// messages never do, whatever the text says. Nor does a referrer's coworker at
// another company, or an invitation or its reply. A priority one of our
// colleagues recorded is shown as their note, never as the buyer's words.

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// Intent is the buyer's stated request, quoted and cited.
type Intent struct {
	Sentence Sentence
	// Author names who asked, for the lines built on the request.
	Author string
	// claimBody is the claim the request was read from, empty for a message.
	claimBody string
	// colleagueNoted marks a priority one of our colleagues recorded, not the
	// buyer's own words, so no other sentence may cite it as the buyer's.
	colleagueNoted bool
}

const (
	intentQuoteRunes = 280
	// A message shorter than this after its greeting is an acknowledgement.
	intentMinRunes = 40
	// A first line this short that ends in a comma or "!" is a greeting.
	greetingMaxRunes = 40
	// A comma-ended greeting is a salutation and a name, not a wrapped request.
	greetingMaxWords = 4
	// A request older than this before the meeting is not why it was booked.
	intentWindow = 90 * 24 * time.Hour
)

// statedIntentFor reads the buyer's request: an open priority or success
// criterion they named first, else the newest message one of them wrote.
func statedIntentFor(in Input, ranked *rankedClaims) *Intent {
	said := in.words()
	for _, claim := range ranked.all(openOfKind(kindPriority, kindSuccessCriterion)) {
		quote := intentQuote(claim.Body)
		if quote == "" || (claim.OccurredAt != nil && !recentForIntent(in, claim.OccurredAt.At)) ||
			onAnotherDeal(in, claim.SourceID) {
			continue
		}
		intent := &Intent{
			Sentence: Sentence{
				Text:     fmt.Sprintf(said.Say(intentWords.Noted), quote),
				Nature:   natureFact,
				Evidence: []Evidence{{EntityType: citeActivity, EntityID: claim.SourceID}},
			},
			colleagueNoted: true,
			claimBody:      claim.Body,
		}
		if claim.StatedBy != "" {
			intent.Sentence.Text = fmt.Sprintf(said.Say(intentWords.Claim), claim.StatedBy, quote)
			intent.Author, intent.colleagueNoted = claim.StatedBy, false
		}
		return intent
	}
	for _, excerpt := range slices.Backward(in.Excerpts) {
		if !buyerWrote(in, excerpt) {
			continue
		}
		quote := intentQuote(ownText(excerpt))
		if quote == "" {
			continue
		}
		return &Intent{
			Sentence: Sentence{
				Text:     fmt.Sprintf(said.Say(intentWords.Message), excerpt.BuyerAuthor, said.dates.Day(excerpt.At), quote),
				Nature:   natureFact,
				Evidence: []Evidence{{EntityType: citeActivity, EntityID: excerpt.ActivityID}},
			},
			Author: excerpt.BuyerAuthor,
		}
	}
	return nil
}

// buyerWrote reports a recent message the buyer's side wrote that is not
// calendar traffic. A request filed under another deal was made for that deal.
func buyerWrote(in Input, excerpt ExcerptIn) bool {
	return excerpt.BuyerAuthor != "" && excerpt.CalendarMethod == "" && recentForIntent(in, excerpt.At) &&
		!onAnotherDeal(in, excerpt.ActivityID)
}

// recentForIntent reports a request made in the window before the meeting. For
// a past meeting, what was said after it started cannot be why it was booked.
func recentForIntent(in Input, at time.Time) bool {
	if at.Before(in.StartsAt.Add(-intentWindow)) {
		return false
	}
	started := in.StartsAt
	if in.StartsDateOnly {
		started = started.AddDate(0, 0, 1)
	}
	return !started.Before(in.Now) || !at.After(started)
}

// onAnotherDeal reports a conversation filed under a deal that is not this
// brief's. A meeting with no deal has no deal of its own, so every filed one is
// another deal's (fileUnderDeal).
func onAnotherDeal(in Input, activityID string) bool {
	for _, row := range in.History {
		if row.ID == activityID {
			return row.OtherDeal != nil
		}
	}
	return false
}

// buyerStated reports whether every record a sentence cites is a request the
// buyer made: the floor's intent source, or a message the buyer's side wrote.
func buyerStated(in Input, floor *Intent, cited []Evidence) bool {
	if len(cited) == 0 {
		return false
	}
	for _, one := range cited {
		if floor != nil && !floor.colleagueNoted && one == floor.Sentence.Evidence[0] {
			continue
		}
		if !buyerSideWrote(in, one) {
			return false
		}
	}
	return true
}

func buyerSideWrote(in Input, cited Evidence) bool {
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
	if utf8.RuneCountInString(line) > greetingMaxRunes {
		return false
	}
	if strings.HasSuffix(line, ",") {
		if greeting, ok := salutation.Opening(line); ok && greeting.Closed {
			return greeting.End == len(line)
		}
		return len(strings.Fields(line)) <= greetingMaxWords
	}
	return strings.HasSuffix(line, "!")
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
		if r == '.' && endsInTitle(text[:i]) {
			continue
		}
		count++
		if count == n {
			return text[:next]
		}
	}
	return text
}

// periodTitles are the titles written with a period that abbreviates. An address
// form such as "Team" or "Sir" ends a sentence with its period.
var periodTitles = map[string]bool{"dr": true, "prof": true, "mr": true, "mrs": true, "ms": true, "mx": true, "hr": true, "fr": true}

// endsInTitle reports text whose last word is a title such as "Dr" or "Hr",
// whose period abbreviates and does not end the sentence.
func endsInTitle(text string) bool {
	word := text[strings.LastIndexByte(text, ' ')+1:]
	first, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(first) && periodTitles[strings.ToLower(word)]
}

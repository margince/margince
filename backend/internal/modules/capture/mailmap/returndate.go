// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

// The day an out-of-office reply says its sender is back. Only a date with a
// cue word before it counts, so a date in a quoted signature or an address
// reads as nothing. English and German, the languages of the product's copy.

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// returnHorizon is how far ahead a return day may lie. A later date is more
// likely a year typed wrongly, or a forged reply, than a seller's plan.
const returnHorizon = 30 * 24 * time.Hour

// cueWindow is how many characters before a date a cue word may stand.
const cueWindow = 60

var (
	months = map[string]time.Month{
		"jan": 1, "january": 1, "januar": 1, "feb": 2, "february": 2, "februar": 2,
		"mar": 3, "march": 3, "märz": 3, "maerz": 3, "apr": 4, "april": 4,
		"may": 5, "mai": 5, "jun": 6, "june": 6, "juni": 6, "jul": 7, "july": 7, "juli": 7,
		"aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9, "oct": 10, "october": 10, "okt": 10, "oktober": 10,
		"nov": 11, "november": 11, "dec": 12, "december": 12, "dez": 12, "dezember": 12,
	}
	monthWords = `jan(?:uary|uar)?|feb(?:ruary|ruar)?|m(?:a|ae|ä)rz|mar(?:ch)?|apr(?:il)?|ma[iy]|jun[ei]?|jul[iy]?|aug(?:ust)?|sep(?:t(?:ember)?)?|o[ck]t(?:ober)?|nov(?:ember)?|de[cz](?:ember)?`
	dateISO    = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	dateDots   = regexp.MustCompile(`\b(\d{1,2})\.\s?(\d{1,2})\.(?:\s?(\d{4}))?`)
	dayMonth   = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?\.?\s+(?:of\s+)?(` + monthWords + `)\b\.?(?:,?\s+(\d{4}))?`)
	monthDay   = regexp.MustCompile(`(?i)\b(` + monthWords + `)\b\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b(?:,?\s+(\d{4}))?`)
	cue        = regexp.MustCompile(`(?i)\b(back|return|returning|until|till|through|zurück|zurueck|rückkehr|wieder|bis|ab dem|erreichbar|available)`)
	lastDay    = regexp.MustCompile(`(?i)\b(until|till|through|bis(?: zum)?)\W*$`)
)

// foundDate is one date read from the text.
type foundDate struct {
	at  int
	day time.Time
}

// ReturnDate is the first day the sender of an out-of-office text is back, or
// false when it names none after sentAt. A date after "until" or "bis" is the
// last day away, so the return is the day after.
func ReturnDate(text string, sentAt time.Time) (time.Time, bool) {
	text = strings.ToLower(text)
	var best time.Time
	for _, d := range datesIn(text, sentAt) {
		start := max(0, d.at-cueWindow)
		window := text[start:d.at]
		if !cue.MatchString(window) {
			continue
		}
		day := d.day
		if lastDay.MatchString(window) {
			day = day.AddDate(0, 0, 1)
		}
		if day.After(sentAt) && day.Sub(sentAt) <= returnHorizon && day.After(best) {
			best = day
		}
	}
	return best, !best.IsZero()
}

// dayNamed is the date a text names. An unwritten year is the next time that
// day comes round. It is false for a day that does not exist.
func dayNamed(sentAt time.Time, y, m, d int, year string) (time.Time, bool) {
	if m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	if year != "" {
		y, _ = strconv.Atoi(year)
	}
	day := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	sent := sentAt.UTC()
	if year == "" && day.Before(time.Date(sent.Year(), sent.Month(), sent.Day(), 0, 0, 0, 0, time.UTC)) {
		day = day.AddDate(1, 0, 0)
	}
	return day, day.Month() == time.Month(m)
}

func datesIn(text string, sentAt time.Time) []foundDate {
	var out []foundDate
	add := func(at int, y, m, d int, year string) {
		if day, ok := dayNamed(sentAt, y, m, d, year); ok {
			out = append(out, foundDate{at: at, day: day})
		}
	}
	for _, m := range dateISO.FindAllStringSubmatchIndex(text, -1) {
		y, _ := strconv.Atoi(text[m[2]:m[3]])
		mo, _ := strconv.Atoi(text[m[4]:m[5]])
		d, _ := strconv.Atoi(text[m[6]:m[7]])
		add(m[0], y, mo, d, "")
	}
	for _, m := range dateDots.FindAllStringSubmatchIndex(text, -1) {
		d, _ := strconv.Atoi(text[m[2]:m[3]])
		mo, _ := strconv.Atoi(text[m[4]:m[5]])
		year := ""
		if m[6] >= 0 {
			year = text[m[6]:m[7]]
		}
		add(m[0], sentAt.UTC().Year(), mo, d, year)
	}
	for _, m := range dayMonth.FindAllStringSubmatchIndex(text, -1) {
		d, _ := strconv.Atoi(text[m[2]:m[3]])
		year := ""
		if m[6] >= 0 {
			year = text[m[6]:m[7]]
		}
		add(m[0], sentAt.UTC().Year(), int(months[strings.TrimRight(text[m[4]:m[5]], ".")]), d, year)
	}
	for _, m := range monthDay.FindAllStringSubmatchIndex(text, -1) {
		d, _ := strconv.Atoi(text[m[4]:m[5]])
		year := ""
		if m[6] >= 0 {
			year = text[m[6]:m[7]]
		}
		add(m[0], sentAt.UTC().Year(), int(months[strings.TrimRight(text[m[2]:m[3]], ".")]), d, year)
	}
	return out
}

// ParseAutoReply reads an automatic reply that names the day its sender is back.
// A message that is no automatic reply, or names no day, answers false.
func ParseAutoReply(raw []byte) (connector.AutoReplyReport, bool) {
	msg, err := Parse(raw, "")
	if err != nil || !msg.autoReply || msg.from == "" || len(msg.replyTo) == 0 || !senderAligned(msg.from, msg.senderAuth) {
		return connector.AutoReplyReport{}, false
	}
	sent := msg.occurredAt
	if sent.IsZero() {
		return connector.AutoReplyReport{}, false
	}
	back, ok := ReturnDate(msg.subject+"\n"+msg.body, sent)
	if !ok {
		return connector.AutoReplyReport{}, false
	}
	return connector.AutoReplyReport{From: msg.from, SentAt: sent, ReturnsOn: back, Answers: msg.replyTo}, true
}

// senderAligned says the receiving server did not contradict the From address.
// A message with no authentication result is judged by what it answers alone.
// One with a result needs DMARC to have passed for the From domain.
func senderAligned(from string, auth connector.SenderAuthentication) bool {
	if auth.Server == "" {
		return true
	}
	_, domain, found := strings.Cut(strings.ToLower(from), "@")
	pass := strings.ToLower(auth.DMARCPassDomain)
	return found && pass != "" && (domain == pass || strings.HasSuffix(domain, "."+pass))
}

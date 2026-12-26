// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package stateddeadline

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
)

// Hours is when the seat who must answer works. A request for "next week"
// lands on the first of their working days, at the start of their hours.
type Hours struct {
	// StartMinute is the first working minute of the day, counted from midnight.
	StartMinute int
	// Workdays are ISO weekday numbers, 1 = Monday. None means Monday to Friday.
	Workdays []int
}

// Window is the moment a request asks to be answered by.
type Window struct {
	Day Day
	// Minute is the minute of the day, counted from midnight. It is read only when Timed.
	Minute int
	// Timed is true when the words, or the start of the working hours, give a
	// time of day. Otherwise the caller ends the day in its own zone.
	Timed bool
}

// Request reads when a request wants its answer, as of the day it was sent.
// A day named after a deadline word comes from In. A time of day alone, as in
// "call before 11:00", means the day it was sent. "Next week" with no day
// named means the first working day of the following week. It starts with the
// working hours unless the words state a time. It names nothing for a request
// with none of these, and never guesses.
func Request(text string, sent Day, hours Hours) (Window, bool) {
	minute, timed := clockTime(text)
	if !timed && weekdayNoon.MatchString(text) {
		minute, timed = 12*60, true
	}
	if !timed && clockNoon.MatchString(text) {
		// Leave the day parser the same words for "by noon tomorrow" as for "by tomorrow".
		text = clockNoon.ReplaceAllString(text, "by ")
		minute, timed = 12*60, true
	}
	if day, ok := In(text, sent); ok {
		return Window{Day: day, Minute: minute, Timed: timed}, true
	}
	if sent.Year == 0 {
		return Window{}, false
	}
	if day, ok := nextWeekStart(text, sent, hours.Workdays); ok {
		if !timed {
			minute, timed = hours.StartMinute, true
		}
		return Window{Day: day, Minute: minute, Timed: timed}, true
	}
	if timed {
		folded := specifics.Fold(text)
		if m := clockWeekday.FindStringSubmatch(folded); m != nil {
			day := time.Date(sent.Year, sent.Month, sent.Day, 0, 0, 0, 0, time.UTC)
			for offset := range 7 {
				candidate := day.AddDate(0, 0, offset)
				if strings.EqualFold(candidate.Weekday().String(), m[1]) {
					return Window{Day: dayOf(candidate), Minute: minute, Timed: true}, true
				}
			}
			return Window{}, false
		}
		return Window{Day: sent, Minute: minute, Timed: true}, true
	}
	return Window{}, false
}

const clockLead = `\b(?:before|by|until|till|no\s+later\s+than|deadline|due|bis|vor|spatestens|frist|fallig|truoc|han(?:\s+chot)?)\s*[:\-–]?\s*(?:(?:um|at|about|ca\.?|gegen)\s+)?`

var (
	weekdayNoon  = regexp.MustCompile("(?i)" + clockLead + `(?:` + weekdayWords + `)\s+at\s+noon\b`)
	clockWeekday = regexp.MustCompile(clockLead + `(?:(?:\d{1,2}:\d{2}(?:\s*(?:am|pm))?|\d{1,2}\s*(?:am|pm))\s+)?(?:on\s+)?(` + weekdayWords + `)\b`)
	clockNoon    = regexp.MustCompile("(?i)" + clockLead + `\bnoon\b`)
	clockColon   = regexp.MustCompile(clockLead + `(\d{1,2}):(\d{2})(?:\s*(am|pm)\b)?`)
	clockSuffix  = regexp.MustCompile(clockLead + `(\d{1,2})(?:[:.](\d{2}))?\s*(am|pm|uhr|h|gio)\b`)
)

// clockTime is the minute of the day a text asks for after a deadline word, as
// in "before 11:00", "by 11am", "bis 11 Uhr" or "vor 11:00". A bare number with
// no colon, no am or pm and no word for the hour names no time.
func clockTime(text string) (int, bool) {
	folded := specifics.Fold(text)
	if m := clockColon.FindStringSubmatch(folded); m != nil {
		return minuteOf(atoi(m[1]), atoi(m[2]), m[3])
	}
	if m := clockSuffix.FindStringSubmatch(folded); m != nil {
		meridian := ""
		if m[3] == "am" || m[3] == "pm" {
			meridian = m[3]
		}
		minutes := 0
		if m[2] != "" {
			minutes, _ = strconv.Atoi(m[2])
		}
		return minuteOf(atoi(m[1]), minutes, meridian)
	}
	return 0, false
}

func minuteOf(hour, minute int, meridian string) (int, bool) {
	if meridian != "" {
		if hour < 1 || hour > 12 {
			return 0, false
		}
		hour %= 12
		if meridian == "pm" {
			hour += 12
		}
	}
	if hour > 23 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

const weekdayWords = `monday|tuesday|wednesday|thursday|friday|saturday|sunday|` +
	`montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonnabend|sonntag|` +
	`thu\s+(?:hai|ba|tu|nam|sau|bay)|chu\s+nhat`

var (
	nextWeek = regexp.MustCompile(`\b(?:next\s+week|(?:nachste|naechste)[nmrs]?\s+woche|tuan\s+(?:sau|toi))\b`)
	// weekdayAfter and weekdayBefore name a day inside that week: the day wins.
	weekdayAfter  = regexp.MustCompile(`^[\s,]*(?:(?:on|at|am|um|vao)\s+)?(?:` + weekdayWords + `)\b`)
	weekdayBefore = regexp.MustCompile(`\b(?:` + weekdayWords + `)[\s,]+(?:of\s+)?$`)
	// endOfBefore is a deadline for the end of the period, not its start.
	endOfBefore = regexp.MustCompile(`\b(?:end\s+of|ende|cuoi|by\s+the\s+end|spatestens\s+ende)\s+(?:the\s+|this\s+)?$`)
)

// nextWeekStart is the first working day of the week after the sent week. It
// applies when the words say "next week" and name no day of it.
func nextWeekStart(text string, sent Day, workdays []int) (Day, bool) {
	folded := specifics.Fold(text)
	for _, at := range nextWeek.FindAllStringIndex(folded, -1) {
		before, after := folded[:at[0]], folded[at[1]:]
		if weekdayAfter.MatchString(after) || weekdayBefore.MatchString(before) || endOfBefore.MatchString(before) {
			continue
		}
		first := 1
		if len(workdays) > 0 {
			first = slices.Min(workdays)
		}
		day := time.Date(sent.Year, sent.Month, sent.Day, 12, 0, 0, 0, time.UTC)
		sinceMonday := (int(day.Weekday()) + 6) % 7
		return dayOf(day.AddDate(0, 0, 7-sinceMonday+first-1)), true
	}
	return Day{}, false
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	isoDate     = regexp.MustCompile(`^((?:19|20)\d{2})-(\d{1,2})-(\d{1,2})$`)
	numericDate = regexp.MustCompile(`^(\d{1,2})[./-](\d{1,2})[./-]((?:19|20)\d{2})$`)
	clockTime   = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
	// clockBefore and clockAfter find the rest of a time the phone shape cut
	// off at its colon.
	clockBefore = regexp.MustCompile(`\d{1,2}:$`)
	clockAfter  = regexp.MustCompile(`^:\d{2}`)
)

// withClockMinutes widens a phone-shaped span of text by the clock time a
// colon split from it, so "2026-12-02 10:00" is read whole.
func withClockMinutes(text string, span []int) string {
	start, end := span[0], span[1]
	if hour := clockBefore.FindString(text[:start]); hour != "" {
		start -= len(hour)
	}
	end += len(clockAfter.FindString(text[end:]))
	return text[start:end]
}

// isDateOrTime reports a phone-shaped candidate made only of real dates and
// clock times, joined by spaces or a range dash. Anything else stays a
// possible phone number, so a phone cannot hide behind a date-like tail.
func isDateOrTime(candidate string) bool {
	tokens := strings.Fields(candidate)
	if len(tokens) == 0 || tokens[0] == "-" || tokens[len(tokens)-1] == "-" {
		return false
	}
	for _, token := range tokens {
		if token != "-" && !isDateToken(token) && !isClockToken(token) {
			return false
		}
	}
	return true
}

func isDateToken(token string) bool {
	if parts := isoDate.FindStringSubmatch(token); parts != nil {
		return calendarDay(parts[1], parts[2], parts[3])
	}
	parts := numericDate.FindStringSubmatch(token)
	if parts == nil {
		return false
	}
	return calendarDay(parts[3], parts[2], parts[1]) || calendarDay(parts[3], parts[1], parts[2])
}

// calendarDay reports a day that exists in that month of that year, so
// "31/02/2026" stays a possible phone number.
func calendarDay(year, month, day string) bool {
	y, yErr := strconv.Atoi(year)
	m, mErr := strconv.Atoi(month)
	d, dErr := strconv.Atoi(day)
	if yErr != nil || mErr != nil || dErr != nil || m < 1 || m > 12 || d < 1 {
		return false
	}
	date := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return date.Month() == time.Month(m) && date.Day() == d
}

func isClockToken(token string) bool {
	parts := clockTime.FindStringSubmatch(token)
	return parts != nil && inRange(parts[1], 0, 23) && inRange(parts[2], 0, 59)
}

func inRange(digits string, low, high int) bool {
	n, err := strconv.Atoi(digits)
	return err == nil && n >= low && n <= high
}

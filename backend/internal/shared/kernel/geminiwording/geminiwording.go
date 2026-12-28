// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package geminiwording is how Google words the notes Gemini writes for a
// meeting. The wording follows the language of the Google account. It covers
// the subject of the notes mail and the titles of the notes and transcript Docs.
// The mail path (activities) and the Doc path (capture/meetingmap) both read
// it here, so a language is added once.
//
// Stdlib only, which the shared tier requires.
package geminiwording

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NotesSender identifies Google’s notes service only after inbound sender authentication.
const NotesSender = "gemini-notes@google.com"

// quotes are the marks Google puts around the meeting title in the subject.
// They are straight, English curly, German low and high, single, French
// guillemets (either way round) and Japanese corner brackets.
const quotes = `"„“”‚‘’«»「」『』`

// notesSubject matches Gemini's subject. Its shape is
// "<word for notes>: <quote><title><quote> <date>".
// The word for notes is not listed. Google translates it into every account
// language, and the mail is already known to come from Gemini's own sender.
// The title sits between the first opening quote and the last closing one, so
// a quote inside the title survives.
var notesSubject = regexp.MustCompile(`^\s*([^:` + quotes + `]{1,40}):\s*[` + quotes + `](.+)[` + quotes + `]([^` + quotes + `]*)$`)

// Notes is what a Gemini notes subject names.
type Notes struct {
	// Title is the meeting title, whitespace folded and case dropped.
	Title string
	// Date is the day the subject names, as that date at UTC midnight. It is
	// the zero time when the subject's date is in a form not read, or when it
	// could mean two days (11/12/2026).
	Date time.Time
}

// ParseNotes reads a Gemini notes subject. A subject in any other shape, with a
// forward or reply label in front, or with an empty title names no meeting.
func ParseNotes(subject string) (Notes, bool) {
	found := notesSubject.FindStringSubmatch(subject)
	if found == nil || isForwardLabel(found[1]) {
		return Notes{}, false
	}
	title := strings.ToLower(strings.Join(strings.Fields(found[2]), " "))
	if title == "" {
		return Notes{}, false
	}
	return Notes{Title: title, Date: parseDate(found[3])}, true
}

// forwardLabels are the labels mail clients put before a forwarded or answered
// subject, in lower case, for the shipped languages and the common others.
// A notes mail carrying one is somebody's copy, not Google's own.
var forwardLabels = map[string]bool{
	"fwd": true, "fw": true, "re": true, "wg": true, "aw": true, "antw": true, "tr": true, "rv": true,
	"rif": true, "i": true, "enc": true, "sv": true, "vs": true, "vb": true, "doorgestuurd": true,
	"chuyển tiếp": true, "ch": true, "trả lời": true, "tl": true,
}

func isForwardLabel(label string) bool {
	return forwardLabels[strings.ToLower(strings.Join(strings.Fields(label), " "))]
}

// IsForwardedSubject reports whether the subject starts with a forward or
// reply label, stacked or not ("Re: Fwd: ...").
func IsForwardedSubject(subject string) bool {
	label, _, found := strings.Cut(subject, ":")
	return found && isForwardLabel(label)
}

var (
	numericDate = regexp.MustCompile(`(\d{1,4})\s*([./-])\s*(\d{1,2})\s*[./-]\s*(\d{1,4})`)
	dateToken   = regexp.MustCompile(`\p{L}+|\d+`)
)

// monthWords are month names by their first three letters, English and German.
var monthWords = map[string]time.Month{
	"jan": 1, "feb": 2, "mar": 3, "mär": 3, "mrz": 3, "apr": 4, "may": 5, "mai": 5, "jun": 6, "jul": 7,
	"aug": 8, "sep": 9, "okt": 10, "oct": 10, "nov": 11, "dec": 12, "dez": 12,
}

// parseDate reads the date Google writes after the title: "Nov 12, 2026",
// "12.11.2026", "2026/11/12", "12 thg 11, 2026". A date that could be day-first
// or month-first (11/12/2026) is not read, so the caller falls back to the
// time the mail was sent.
func parseDate(text string) time.Time {
	if m := numericDate.FindStringSubmatch(text); m != nil {
		return numericDay(m)
	}
	var year, month, day int
	tokens := dateToken.FindAllString(strings.ToLower(text), -1)
	for i := 0; i < len(tokens); i++ {
		number, err := strconv.Atoi(tokens[i])
		switch {
		case err != nil && (tokens[i] == "thg" || tokens[i] == "tháng") && i+1 < len(tokens):
			month, _ = strconv.Atoi(tokens[i+1])
			i++
		case err != nil:
			if named, ok := monthWords[firstRunes(tokens[i], 3)]; ok && month == 0 {
				month = int(named)
			}
		case len(tokens[i]) == 4:
			year = number
		case day == 0:
			day = number
		}
	}
	return validDate(year, month, day)
}

func numericDay(m []string) time.Time {
	a, _ := strconv.Atoi(m[1])
	sep := m[2]
	b, _ := strconv.Atoi(m[3])
	c, _ := strconv.Atoi(m[4])
	switch {
	case len(m[1]) == 4:
		return validDate(a, b, c)
	case len(m[4]) != 4:
		return time.Time{}
	case sep == "." || a > 12:
		return validDate(c, b, a)
	case b > 12 || a == b:
		return validDate(c, a, b)
	}
	return time.Time{}
}

func firstRunes(word string, n int) string {
	runes := []rune(word)
	if len(runes) > n {
		runes = runes[:n]
	}
	return string(runes)
}

// validDate is the date at UTC midnight, or the zero time when the numbers are no calendar day.
func validDate(year, month, day int) time.Time {
	if year < 2000 || year > 2100 {
		return time.Time{}
	}
	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if date.Year() != year || int(date.Month()) != month || date.Day() != day {
		return time.Time{}
	}
	return date
}

// notesDocSuffixes are the endings Google gives the notes Doc of a meeting,
// "<meeting> - <date> - Notes by Gemini", in the organizer's language.
var notesDocSuffixes = []string{"notes by gemini", "notizen von gemini", "ghi chú của gemini"}

// transcriptDocSuffixes are the endings of the transcript Doc, "<meeting> - Transcript".
var transcriptDocSuffixes = []string{"transcript", "transkript"} //nolint:misspell // German: Google's title for a transcript

// IsNotesDocTitle reports whether a Doc title ends the way Google titles the
// notes of a meeting. An agenda attached by hand carries no such ending.
// A language not listed here is never matched.
func IsNotesDocTitle(title string) bool { return endsWithAny(title, notesDocSuffixes) }

// IsTranscriptDocTitle reports whether a Doc title ends the way Google titles
// the transcript of a meeting.
func IsTranscriptDocTitle(title string) bool { return endsWithAny(title, transcriptDocSuffixes) }

func endsWithAny(title string, suffixes []string) bool {
	folded := strings.ToLower(strings.Join(strings.Fields(title), " "))
	for _, suffix := range suffixes {
		if strings.HasSuffix(folded, suffix) {
			return true
		}
	}
	return false
}

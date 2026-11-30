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
	"strings"
)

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
var notesSubject = regexp.MustCompile(`^\s*[^:` + quotes + `]{1,40}:\s*[` + quotes + `](.+)[` + quotes + `][^` + quotes + `]*$`)

// NotesTitle is the meeting title a Gemini notes subject names, with whitespace
// folded and case dropped. A subject in any other shape names no meeting.
func NotesTitle(subject string) (string, bool) {
	found := notesSubject.FindStringSubmatch(subject)
	if found == nil {
		return "", false
	}
	title := strings.ToLower(strings.Join(strings.Fields(found[1]), " "))
	return title, title != ""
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

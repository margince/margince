// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package salutation

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
)

// ownTextRunesMax bounds the text a closing can be: past it the sender said something.
const ownTextRunesMax = 400

// acknowledgements are the words that close a thread without a thanks: the
// sender confirms and asks nothing more.
var acknowledgements = foldedSet(
	"all good", "all done", "all set", "done", "confirmed", "noted", "got it", "received", "perfect", "great",
	"sounds good", "ok", "okay", "understood", "much appreciated",
	"danke dir", "danke ihnen", "danke euch", "erledigt", "bestätigt", "alles klar", "passt", "super", "perfekt",
	"prima", "verstanden", "alles gut", "ist erledigt", "ist bestätigt", "ist ok",
	"đã xong", "xong rồi", "đã xác nhận", "được rồi", "tuyệt vời", "đã nhận", "đã rõ", "ổn rồi",
)

// closingCompanions only stand beside a closing or an acknowledgement, so a
// mail of them alone, as "Again.", still asks for something.
var closingCompanions = foldedSet(
	"so much", "very much", "a lot", "again", "sehr", "vielen", "herzlichen", "bạn", "anh", "chị", "em", "nhiều", "rồi",
)

// closingAddresseeWordsMax is how many capitalised words may name the one thanked.
const closingAddresseeWordsMax = 2

// ClosingMail reports whether the sender's own words in a mail body are only a
// closing: an optional greeting, thanks or a confirmation, and a sign-off. A
// question mark, a forwarded block, or any other word makes it a message, so
// the mail keeps waiting for an answer. The body may start with capture's
// From and To lines.
func ClosingMail(subject, body string) bool {
	_, text := mailquote.Preamble(body)
	lines := strings.Split(text, "\n")
	end := mailquote.OwnTextEnd(lines, subject)
	// A forward the sender wrote opens at the own text's end; a marker further
	// down sits in reply history someone else wrote.
	if len(mailquote.ForwardedBlocks(lines, subject)) > 0 || forwards(subject, lines[:min(end+1, len(lines))]) {
		return false
	}
	own := beforeSignatureDelimiter(lines[:end])
	if strings.TrimSpace(own) == "" || utf8.RuneCountInString(own) > ownTextRunesMax || strings.ContainsAny(own, "?？¿") {
		return false
	}
	rest := Strip(own)
	if rest == "" {
		return slicesAnyClosing(strings.Split(own, "\n"))
	}
	return onlyClosingWords(rest)
}

var forwardMarkers = []string{"forwarded message", "weitergeleitete nachricht", "tin nhắn được chuyển tiếp"}

var forwardSubjects = []string{"fwd:", "fw:", "wg:", "tr:"}

// forwards reports a mail that carries another message along, whose words are not ours.
func forwards(subject string, lines []string) bool {
	lowered := strings.ToLower(strings.TrimSpace(subject))
	for _, prefix := range forwardSubjects {
		if strings.HasPrefix(lowered, prefix) {
			return true
		}
	}
	for _, line := range lines {
		lowered = strings.ToLower(line)
		for _, marker := range forwardMarkers {
			if strings.Contains(lowered, marker) {
				return true
			}
		}
	}
	return false
}

func slicesAnyClosing(lines []string) bool {
	for _, line := range lines {
		if IsClosing(strings.TrimSpace(line)) {
			return true
		}
	}
	return false
}

// beforeSignatureDelimiter is the lines above RFC 3676's "-- " line.
func beforeSignatureDelimiter(lines []string) string {
	for i, line := range lines {
		if strings.TrimRight(line, " \t\r") == "--" {
			return strings.Join(lines[:i], "\n")
		}
	}
	return strings.Join(lines, "\n")
}

// onlyClosingWords reads text word by word. Each run of words is a closing, an
// acknowledgement, a companion, or a short name in the sentence of the one before.
func onlyClosingWords(text string) bool {
	words, stops := lineWords(text), sentenceStops(text)
	phraseWordsMax := max(closingWordsMax, 3)
	seenClosing, afterClosing, names := false, false, 0
	for i := 0; i < len(words); {
		matched := 0
		for n := min(len(words)-i, phraseWordsMax); n > 0; n-- {
			phrase := FoldName(strings.Join(words[i:i+n], " "))
			if closings[phrase] || acknowledgements[phrase] || closingCompanions[phrase] {
				matched = n
				seenClosing = seenClosing || closings[phrase] || acknowledgements[phrase]
				break
			}
		}
		switch {
		case matched > 0:
			i, afterClosing, names = i+matched, true, 0
		case afterClosing && !stops[i] && names < closingAddresseeWordsMax && capitalised(words[i]):
			i, names = i+1, names+1
		default:
			return false
		}
	}
	return seenClosing
}

func capitalised(word string) bool {
	first, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(first)
}

// ClosesThread is what a writer stores beside a mail body. It is true when the
// sender's own words are only a closing, and false when they say more. Anything
// but a mail of ours with a body gets nil and stays undecided.
func ClosesThread(kind, direction, subject string, body *string) *bool {
	if kind != mailquote.MailKind || direction != "outbound" || body == nil {
		return nil
	}
	closes := ClosingMail(subject, *body)
	return &closes
}

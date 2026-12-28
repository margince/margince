// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealverdict

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Match the commitment and day together. A deadline elsewhere in the same
// message cannot supply the day, even when the model quotes only part of it.
const (
	decisionEN = `(?:we|I|our board|our committee)(?: will|['’]ll)? (?:sign(?: the (?:contract|agreement))?|decide|make (?:our |the )?(?:final )?decision) on`
	decisionDE = `wir (?:(?:unterschreiben|unterzeichnen)(?: den vertrag)?|entscheiden|treffen (?:unsere |die )?entscheidung) am`
	decisionVI = `(?:chúng tôi|tôi) (?:sẽ )?(?:ký hợp đồng|quyết định) (?:vào )?ngày`
	exactDay   = `\d{4}-\d{2}-\d{2}|\d{1,2}\.\d{1,2}\.\d{4}|\d{1,2}\.? \pL+\.? \d{4}|\pL+ \d{1,2},? \d{4}|\d{1,2} tháng \d{1,2} năm \d{4}`
)

var (
	commitment = regexp.MustCompile(`(?i)(?:` + decisionEN + `|` + decisionDE + `|` + decisionVI + `) (` + exactDay + `)`)
	// Leave questions, conditions and alternatives to the owner.
	uncertain = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:if|unless|subject to|pending|not|nothing|no|cannot|\pL*n['’]t|kein\pL*|ohne|unconfirmed|provisional|tentative|example|falls|wenn|vorbehaltlich|nicht|noch offen|nếu|chưa|không)(?:$|[^\pL])`)
	leadIn    = regexp.MustCompile(`(?i)(?:^|[.!] |, so |^(?:hi|dear|hello|hallo|guten tag|chào)(?: [\pL-]+){0,3}, )$`)
	ending    = regexp.MustCompile(`(?i)^(?: and (?:start|launch|begin) in (\pL+))?[.!]?(?: (?:thanks|thank you|best regards|regards|vielen dank|viele grüße|cảm ơn|trân trọng)[,!]?(?: [\pL-]+){0,2})?$`)
	dateParts = strings.NewReplacer(".", " ", ",", " ", " tháng ", " ", " năm ", " ")
)

// DecisionQuote returns the source clause, never a model paraphrase. More
// than one commitment needs a human to disambiguate it.
func DecisionQuote(body string, day time.Time) string {
	text := strings.Join(strings.Fields(textlang.OwnWords(body)), " ")
	matches := commitment.FindAllStringSubmatchIndex(text, 2)
	if len(matches) != 1 {
		return ""
	}
	m := matches[0]
	tail := ending.FindStringSubmatch(text[m[1]:])
	prefix := text[:m[0]]
	if tail == nil || !leadIn.MatchString(prefix) || uncertain.MatchString(prefix) || !namesDay(text[m[2]:m[3]], day) {
		return ""
	}
	if _, ok := textlang.MonthWord(strings.ToLower(tail[1])); tail[1] != "" && !ok {
		return ""
	}
	return text[m[0]:m[1]]
}

func namesDay(words string, day time.Time) bool {
	if words == day.Format(time.DateOnly) {
		return true
	}
	parts := strings.Fields(dateParts.Replace(strings.ToLower(words)))
	if len(parts) != 3 || parts[2] != strconv.Itoa(day.Year()) {
		return false
	}
	if _, ok := textlang.MonthWord(parts[0]); ok {
		parts[0], parts[1] = parts[1], parts[0]
	}
	d, err := strconv.Atoi(parts[0])
	if err != nil || d != day.Day() {
		return false
	}
	if month, ok := textlang.MonthWord(parts[1]); ok {
		return month == day.Month()
	}
	month, err := strconv.Atoi(parts[1])
	return err == nil && month == int(day.Month())
}

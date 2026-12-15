// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck

import (
	"regexp"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const (
	englishSilenceCount  = `(?:[0-9]+|one|two|three|four|five|six|seven|eight|nine|ten|several|a few|a|an)\s+(?:days?|weeks?|months?)`
	germanSilenceCount   = `(?:[0-9]+|ein(?:em|er|en)?|zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|mehreren)\s+(?:tag(?:e|en)?|wochen?|monat(?:e|en)?)`
	germanSilenceContext = `(?:nichts[^.!?\n]{0,40}gehört|keine (?:antwort|rückmeldung|reaktion)|nicht (?:geantwortet|gemeldet)|(?:mail|nachricht)[^.!?\n]{0,30}(?:geschrieben|gesendet))`
)

var silenceCounts = map[textlang.Lang]*regexp.Regexp{
	textlang.English: regexp.MustCompile(`(?i)(?:haven['’]t heard|have not heard|no (?:reply|response)|without (?:a )?(?:reply|response))[^.!?\n]{0,90}` + englishSilenceCount +
		`|` + englishSilenceCount + `\s+(?:since (?:my|our|i|we)|without (?:a )?(?:reply|response))\b` +
		`|(?:it['’]s|it has) been (?:over |more than |about )?` + englishSilenceCount + `(?:[.!?]|$|\s+since (?:my|our|i|we)\b)` +
		`|(?:wrote|emailed|contacted|sent)[^.!?\n]{0,60}` + englishSilenceCount + `\s+ago\b`),
	textlang.German: regexp.MustCompile(`(?i)\bseit (?:über |mehr als |fast |gut )?` + germanSilenceCount + `[^.!?\n]{0,90}` + germanSilenceContext +
		`|` + germanSilenceContext + `[^.!?\n]{0,90}\bseit (?:über |mehr als )?` + germanSilenceCount +
		`|\bvor ` + germanSilenceCount + `[^.!?\n]{0,90}(?:geschrieben|gesendet)` +
		`|(?:geschrieben|gesendet)[^.!?\n]{0,90}\bvor ` + germanSilenceCount),
	textlang.Vietnamese: regexp.MustCompile(`(?i)(?:[0-9]+|một|hai|ba|bốn|năm|sáu|bảy|tám|chín|mười|nhiều)\s+(?:ngày|tuần|tháng)[^.!?\n]{0,90}(?:chưa|không)[^.!?\n]{0,40}(?:phản hồi|trả lời|tin)|(?:chưa|không)[^.!?\n]{0,40}(?:phản hồi|trả lời|tin)[^.!?\n]{0,90}(?:[0-9]+|một|hai|ba|mười|nhiều)\s+(?:ngày|tuần|tháng)`),
}

func statedSilence(body string, lang textlang.Lang) []Finding {
	pattern := silenceCounts[lang]
	if pattern == nil {
		return nil
	}
	phrase := pattern.FindString(body)
	if phrase == "" {
		return nil
	}
	return []Finding{{
		Rule: RuleSilenceCount, Phrase: "a count of the silence",
		Why: "never count the days, weeks or months of silence back at the recipient; refer politely to the earlier message by its date or subject",
	}}
}

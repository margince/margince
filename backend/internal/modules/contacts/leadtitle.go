// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/margince/margince/backend/internal/platform/database/textbounds"
)

// titleWords matches whole words of a normalized title. `\b` knows only ASCII
// letters, so it finds a word limit inside "đốc".
func titleWords(alternatives ...string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^| )(?:` + strings.Join(alternatives, "|") + `)(?: |$)`)
}

var (
	pastRole = regexp.MustCompile(`(?:^| )(?:former|retired|ehemalige[rs]?|cựu|nguyên (?:phó|tổng|giám|chủ|trưởng))(?: [^,]*|$)`)

	supportTitle = titleWords(`[ep]a to`, `secretary`, `intern`, `trainee`, `office of`, `chief of staff`,
		`(?:executive|personal) assistant`, `assistant to`,
		`assistent(?:in)?`, `assistenz`, `sekretär(?:in)?`, `referent(?:in)? (?:de[rs]|für|beim|im)`, `praktikant(?:in)?`,
		`trợ lý`, `thư ký`, `thực tập sinh`)
	assistantTitle = titleWords(`assistant`)
	// Here "assistant" is a grade of the rank that follows it.
	assistantRank = titleWords(`assistant (?:(?:managing|general|executive|regional|finance|financial|sales|marketing|operations|commercial|technical|creative|hr|it) )?(?:director|vice president|vp)`)

	// Someone owns these inside a company, so the title says nothing about who owns the company.
	functionalOwner = titleWords(`(?:product|process|service|data|system|platform|project|program(?:me)?|application|app|account|` +
		`budget|cost|category|risk|control|compliance|quality|policy|content|feature|backlog|release|epic|solution|domain|capability|` +
		`asset|information|knowledge|journey|value stream|portfolio|kpi|metric|model|tool|workflow|contract|channel|campaign|technical|requirements?) owner`)
	// These hold the word for the top rank and stand below it.
	lowerDirector = titleWords(`non executive director`, `phó giám đốc`)

	decisionMakerTitle = titleWords(`chief`, `[es]?vp`, `president`, `(?:co ?)?founder`, `owner`,
		`chair(?:man|woman|person)`, `(?:managing|general|executive) director`, `managing partner`,
		`c(?:c|e|f|o|t|i|m|r|p|s|d|h|l)o`, `chro`, `ciso`,
		`geschäftsführer(?:in)?`, `geschäftsführende[rn]? gesellschafter(?:in)?`,
		`(?:mit|allein|firmen|betriebs|geschäfts)?inhaber(?:in)?`, `(?:mit)?gründer(?:in)?`,
		`vorstand(?:smitglied|svorsitzende[rn]?|ssprecher(?:in)?)?`, `mitglied des vorstand(?:e?s)`,
		`tổng giám đốc`, `giám đốc(?: (?:điều hành|tài chính|công nghệ|công ty|doanh nghiệp|tại)| ,|$)`,
		`chủ tịch`, `sáng lập(?: viên)?`, `chủ (?:sở hữu|doanh nghiệp|công ty|cửa hàng|nhà hàng)`)
	departmentTitle = titleWords(`head`, `director`, `general manager`, `department lead`, `team lead`,
		`(?:vertriebs|abteilungs|bereichs|team|geschäfts)?leiter(?:in)?`,
		`giám đốc`, `trưởng (?:phòng|bộ phận|ban|nhóm)`)
	managerTitle = titleWords(`manager`, `product owner`, `projektleiter(?:in)?`, `quản lý`)
)

// A spaced dash or a bracket starts another part. A plain hyphen joins one word.
var titlePartBreak = regexp.MustCompile(`\s[-–—]\s|[()\[\]]`)

// normalizeTitle leaves lower-case words and a comma between two parts.
func normalizeTitle(title string) string {
	var b strings.Builder
	for _, r := range titlePartBreak.ReplaceAllString(strings.ToLower(norm.NFC.String(title)), ",") {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(r)
		case strings.ContainsRune(",|;/", r):
			b.WriteString(" , ")
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// without removes every match in two passes. Two matches side by side share one
// space, so the first pass takes every other one and leaves room for the rest.
func without(words *regexp.Regexp, title string) string {
	rest := words.ReplaceAllString(words.ReplaceAllString(title, "  "), " ")
	return strings.Join(strings.Fields(rest), " ")
}

// An assistant's title may name the executive they support.
func supportsAnExecutive(title string) bool {
	return supportTitle.MatchString(title) || assistantTitle.MatchString(without(assistantRank, title))
}

func titleFactor(raw string) ScoreFactor {
	title := pastRole.ReplaceAllString(normalizeTitle(textbounds.Fit("public.lead.title", raw)), " ")
	top := without(lowerDirector, without(functionalOwner, title))
	switch {
	case supportsAnExecutive(title):
		return ScoreFactor{}
	case decisionMakerTitle.MatchString(top):
		return ScoreFactor{Factor: "decision_maker_title", Points: fitDecisionMakerPoints}
	case departmentTitle.MatchString(title):
		return ScoreFactor{Factor: "department_lead_title", Points: 10}
	case managerTitle.MatchString(title):
		return ScoreFactor{Factor: "manager_title", Points: 5}
	default:
		return ScoreFactor{}
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"maps"
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

var (
	certificate      = cueWords(`(?:ssl|tls|domain) certificates?|(?:ssl|tls)-zertifikat|chứng chỉ (?:ssl|tls)`)
	validationRecord = cueWords(`cname|dns records?|domain validation|dns-eintrag|bản ghi dns`)
	linkText         = regexp.MustCompile(`(?i)(?:https?://|www\.)\S+`)
	staffTopic       = cueWords(`payroll|severance|offboarding|payslips?|employee benefits|salary|salaries|abfindung|gehaltsabrechnung|bảng lương`)
	invoiceWord      = cueWords(`invoices?|rechnungen|rechnung|hóa đơn`)
	currencyAmount   = regexp.MustCompile(`(?i)(?:[$€£₫]|\b(?:usd|eur|gbp|vnd)\b)\s*\d|\d\s*(?:[$€£₫]|(?:usd|eur|gbp|vnd)\b)`)
	promotion        = cueWords(`salary guide|salary survey|unsubscribe|view in browser|newsletter|abmelden|hủy đăng ký`)
	requestReview    = cueWords(`please (?:check|review|approve)|(?:review|check|xem|kiểm tra) (?:giùm|dùm|giúp)|bitte (?:prüfen|freigeben)|(?:we|you) (?:really )?need to (?:improve|fix|resolve|correct|change)`)
	conditionalAsk   = cueWords(`if|unless|falls|wenn|nếu`)
	meetingChange    = regexp.MustCompile(`(?im)^(?:could|can|shall|would) we (?:please )?(?:move|reschedule|postpone|bring forward|change) [^.!?\n]{0,64}\b(?:meeting|call|appointment|session|interview|demo)\b[^.!?\n]{0,170}\?`)
	accountAccess    = cueWords(`sign[- ]in|log[- ]in|access key|credentials?|private key|kennwort|password|passcode|đăng nhập`)
	agreementSubject = cueWords(`contracts?|confidentiality|agreement|vertrag|nda|legal|employment|hợp đồng`)
	confidentialText = cueWords(`secret|confidential|vertraulich|geheim|privileged|bảo mật`)
)

// A word boundary in Go's regular expressions counts only ASCII letters.
func cueWords(words string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:` + words + `)(?:$|[^\pL\pN])`)
}

// WithCurrentText derives flags before archiving. Keep message text out of
// the replay and never use a previous sender's words as a local cue.
func (e OwnerEvidence) WithCurrentText(subject, body string) OwnerEvidence {
	if !e.Readable || e.Flags == nil {
		return e
	}
	f := maps.Clone(e.Flags)
	e.Flags = f
	delete(f, "groupChoice")
	delete(f, "staffReply")
	delete(f, "verifyRequest")
	current := textlang.NewTextOnly(textlang.SenderText(body))
	plain := linkText.ReplaceAllString(current, "")
	subject = linkText.ReplaceAllString(subject, "")
	if e.broadcast() {
		if e.Role == "list" && e.Direction == labelInbound && !f.has("auto", "sent", "calendar", "forward") && f["thread"] && f["reply"] && staffTopic.MatchString(subject) &&
			!promotion.MatchString(subject+" "+plain) && strings.TrimSpace(plain) != "" {
			f["staffReply"] = true
		}
		return e
	}
	if f["authenticated"] && f["auto"] && e.Role == roleDirect && certificate.MatchString(subject) && validationRecord.MatchString(plain) {
		f["security"] = true
	}
	verifiedReply := f["authenticated"] && f["reply"] || f["sent"] && e.Role == roleAuthor
	if verifiedReply && !f["auto"] && invoiceWord.MatchString(subject+" "+plain) && currencyAmount.MatchString(plain) {
		f["financial"] = true
	}
	if e.Direction == labelInbound && !f.has("calendar", "forward", "sent") {
		if e.Role == roleDirect && hasReviewRequest(plain) && (f["authenticated"] || f["reply"]) {
			f["verifyRequest"] = true
		}
		if e.Role == "multiple" && meetingChange.MatchString(plain) && !f["auto"] {
			f["groupChoice"] = true
		}
	}
	delete(f, "followup")
	delete(f, "directQuestion")
	if e.canAskDirectly() && OwnerQuestion(current) != "" {
		f["directQuestion"] = true
	}
	if e.Role == roleAuthor && e.Direction == labelOutbound && f["sent"] && !f.has("auto", "forward", "calendar") && OwnerFollowup(current) != "" {
		f["followup"] = true
	}
	e.addMessageCues(subject, plain)
	return e
}

func (e OwnerEvidence) canAskDirectly() bool {
	f := e.Flags
	return e.Role == roleDirect && e.Direction == labelInbound && f["authenticated"] && f["reply"] &&
		!f.has("auto", "sent", "forward", "calendar", "service", "bulk")
}

func (e OwnerEvidence) addMessageCues(subject, current string) {
	f := e.Flags
	if f["reply"] && !f["auto"] {
		if f["sent"] && e.Role == roleAuthor && accountAccess.MatchString(current) {
			f["security"] = true
		}
		if f["document"] && agreementSubject.MatchString(subject) && confidentialText.MatchString(current) {
			f["sensitive"] = true
		}
	}
}

var (
	promiseOfNews = cueWords(`you(?: will|['’]ll)? hear from (?:me|us)|(?:i|we)(?: will|['’]ll) (?:update you|report back|get back to you)`)
	promiseTime   = cueWords(`when|once|as soon as|will|today|tomorrow|next (?:week|month|year)`)
	uncertainNews = cueWords(`if|unless|never|not|wrote|said|might|mightn't|won['’]t|don['’]t|should|could|would`)
	sentenceEnd   = regexp.MustCompile(`[.!?。？！]+["”’)]?(?:\s+|$)|[\r\n]+`)
)

// OwnerFollowup returns one unambiguous passage for a private candidate.
// Keep its wording out of the vote archive.
func OwnerFollowup(current string) string {
	found := ""
	start := 0
	ends := sentenceEnd.FindAllStringIndex(current, -1)
	for _, end := range append(ends, []int{len(current), len(current)}) {
		passage := strings.TrimSpace(current[start:end[1]])
		start = end[1]
		if !promiseOfNews.MatchString(passage) {
			continue
		}
		if found != "" || !promiseTime.MatchString(passage) || uncertainNews.MatchString(passage) || strings.ContainsAny(passage, "?？") {
			return ""
		}
		found = passage
	}
	return activities.OriginalMailClause(current, found, "promise")
}

var (
	timeProposal   = regexp.MustCompile(`(?i)^(today|tomorrow|heute|morgen|hôm nay|ngày mai) (?:at |um )?([01]?[0-9]|2[0-3]):[0-5][0-9] *(?:-|–|to|bis) *([01]?[0-9]|2[0-3]):[0-5][0-9] *(?:uhr)?[?]$`)
	politeQuestion = regexp.MustCompile(`(?i)^(?:(?:can|could|would) (?:you|we) please |(?:könntest du|könnten sie|könnten wir|könnt ihr) (?:[^.!?]{1,72} )?bitte )[^.!?]{4,240}[?]$`)
)

// OwnerQuestion requires a standalone question in the current reply. A quoted
// passage, condition or competing request cannot identify a single action.
func OwnerQuestion(current string) string {
	var found string
	for line := range strings.SplitSeq(current, "\n") {
		line = strings.TrimSpace(line)
		if !timeProposal.MatchString(line) && !politeQuestion.MatchString(line) {
			continue
		}
		_, body, _ := strings.Cut(line, " ")
		if found != "" || uncertainNews.MatchString(body) || strings.ContainsAny(line, "“”>") {
			return ""
		}
		found = line
	}
	return activities.OriginalMailClause(current, found, "request")
}

func hasReviewRequest(text string) bool {
	for _, sentence := range sentenceEnd.Split(strings.ReplaceAll(text, "\n", " "), -1) {
		if requestReview.MatchString(sentence) && !conditionalAsk.MatchString(sentence) {
			return true
		}
	}
	return false
}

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
	accessInvite     = cueWords(`invited you to collaborate|invited you to join`)
	accessObject     = cueWords(`repository|organization|organisation|workspace|project`)
	accessRemoval    = cueWords(`you(?: have|['’]ve) been removed from|your access (?:to .{1,120} )?has been revoked`)
	editGranted      = cueWords(`your request to edit|your request for edit access`)
	financialSheet   = cueWords(`cash[ -]?flow|payroll|gehaltsabrechnung|liquiditätsplanung|balance sheet`)
	sharedSheet      = cueWords(`spreadsheet shared with you|tabelle wurde für sie freigegeben`)
	billedDocument   = regexp.MustCompile(`(?i)\b(?:invoice|rechnung|hóa đơn)\b[ \t]*(?:(?:no|nr|number|nummer)\.?)?[ \t]*:?[ \t]*(#?[a-z-]*\d{2,}(?:[-/]\d{3,})?)\b`)
	invoiceDispute   = cueWords(`disput(?:e|ed|ing)|(?:do not|don['’]t) owe|(?:did not|didn['’]t) order|never ordered|incorrect charge|widerspruch|widersprech(?:e|en)|nicht vereinbart|nicht bestellt|unberechtigt|kein(?:e|en)? (?:auftrag|vertrag|kunde|sponsor|bestellung)`)
	invoiceQuestion  = cueWords(`rechnung (?:muss ich |müssen wir |zu )?klären`)
	taxTerms         = cueWords(`withholding tax(?:es)?|tax liability|tax return|quellensteuer|steuererklärung`)
	serviceFailure   = cueWords(`missing|failed|failure|expired|invalid|blocked`)
	serviceRemedy    = cueWords(`upload|configure|renew|restore|reconnect|update your`)
	projectArtifact  = cueWords(`debug symbols?|dsym|source maps?|build artifacts?|deployment|software certificate`)
	changeNotice     = regexp.MustCompile(`(?i)^new activity in the following document\b`)
	changeState      = cueWords(`resolved|accepted suggestion|rejected suggestion`)
	changeText       = regexp.MustCompile(`(?im)^[ \t]*(?:add:|delete:|replace:)[ \t]+[^\n]{16,}`)
	confirmation     = regexp.MustCompile(`(?i)\b(?:are we|we are|should we|do we|could you confirm|can you confirm|is it correct|sollen wir|stimmt es)\b(?:[^.?!\n]|\.\d){2,160}\?`)
	certificate      = cueWords(`(?:ssl|tls|domain) certificates?|(?:ssl|tls)-zertifikat|chứng chỉ (?:ssl|tls)`)
	validationRecord = cueWords(`cname|dns records?|domain validation|dns-eintrag|bản ghi dns`)
	linkText         = regexp.MustCompile(`(?i)(?:https?://|www\.)\S+`)
	employmentStatus = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:(?:is|was) (?:a|an|our) (?:former |ex[- ])employee|(?:ist|war) (?:ein|eine|unser|unsere) (?:ehemaliger|ehemalige) mitarbeiter(?:in)?|no longer works here)(?:$|[.,;:!?)]| (?:of|at|bei|von) )`)
	staffTopic       = cueWords(`payroll|severance|offboarding|payslips?|employee benefits|salary|salaries|abfindung|gehaltsabrechnung|bảng lương`)
	invoiceWord      = cueWords(`invoices?|rechnungen|rechnung|hóa đơn`)
	currencyAmount   = regexp.MustCompile(`(?i)(?:[$€£₫]|\b(?:usd|eur|gbp|vnd)\b)\s*\d|\d\s*(?:[$€£₫]|(?:usd|eur|gbp|vnd)\b)`)
	promotion        = cueWords(`salary guide|salary survey|unsubscribe|view in browser|newsletter|abmelden|hủy đăng ký`)
	requestReview    = cueWords(`please (?:check|review|approve)|(?:review|check|xem|kiểm tra) (?:giùm|dùm|giúp)|bitte (?:prüfen|freigeben)|(?:we|you) (?:really )?need to (?:improve|fix|resolve|correct|change)`)
	conditionalAsk   = cueWords(`if|unless|falls|wenn|nếu`)
	groupApproval    = regexp.MustCompile(`(?im)(?:^|[.!?][ \t]+)[ \t]*(?:passt (?:das|der vorschlag|die fassung) (?:aus eurer sicht|für euch)|seid ihr (?:damit|mit dem vorschlag) einverstanden|does (?:this|the proposal) (?:work|look good) (?:for|to) (?:everyone|you all)|do you all approve)\b[^.?!\n]{0,125}\?`)
	paymentRecord    = cueWords(`payment run|payment batch|payment (?:initiated|processed|received)|paid in full|zahlungslauf|zahlung (?:eingegangen|veranlasst|ausgeführt)`)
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
	delete(f, "deferredWork")
	delete(f, "accessChange")
	delete(f, "recordedChange")
	delete(f, "operationalRequest")
	delete(f, "confirmTerms")
	delete(f, "groupChoice")
	delete(f, "privateListReply")
	delete(f, "verifyRequest")
	current := textlang.NewTextOnly(textlang.SenderText(body))
	plain := linkText.ReplaceAllString(current, "")
	subject = linkText.ReplaceAllString(subject, "")
	if e.broadcast() {
		staff := f["thread"] && f["reply"] && staffTopic.MatchString(subject)
		invoice := f["authenticated"] && f["document"] && hasInvoiceNumber(subject+"\n"+plain)
		if e.Role == roleList && e.Direction == labelInbound && !f.has("auto", "sent", "calendar", "forward") && (staff || invoice) &&
			!promotion.MatchString(subject+" "+plain) && strings.TrimSpace(plain) != "" {
			f["privateListReply"] = true
		}
		return e
	}
	if f["authenticated"] && f["auto"] && e.Role == roleDirect && certificate.MatchString(subject) && validationRecord.MatchString(plain) {
		f["security"] = true
	}
	verifiedReply := f["authenticated"] && f["reply"] || f["sent"] && e.Role == roleAuthor
	if verifiedReply && !f["auto"] && (invoiceWord.MatchString(subject+" "+plain) && currencyAmount.MatchString(plain) || paymentRecord.MatchString(plain) && hasInvoiceNumber(subject+"\n"+plain) || disputedInvoice(plain) || taxTerms.MatchString(plain)) {
		f["financial"] = true
	}
	if e.Direction == labelInbound && !f.has("calendar", "forward", "sent") {
		if f["authenticated"] && e.Role == roleDirect {
			e.addReviewCues(subject, plain)
			e.addAccessCues(subject, plain)
		}
		if e.Role == roleDirect && hasReviewRequest(plain) && (f["authenticated"] || f["reply"]) {
			f["verifyRequest"] = true
		}
		if e.Role == "multiple" && !f["auto"] && (meetingChange.MatchString(plain) || f["authenticated"] && groupApproval.MatchString(plain)) {
			f["groupChoice"] = true
		}
	}
	delete(f, "followup")
	delete(f, "directQuestion")
	if e.canAskDirectly() && OwnerQuestion(current) != "" {
		f["directQuestion"] = true
	}
	if e.Role == roleAuthor && e.Direction == labelOutbound && f["sent"] && !f.has("auto", "forward", "calendar") {
		if OwnerFollowup(current) != "" {
			f["followup"] = true
		}
		if deferredWork.MatchString(plain) && futurePeriod.MatchString(plain) {
			f["deferredWork"] = true
		}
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
		if (f["authenticated"] || f["sent"]) && !f.has("calendar", "forward") && employmentStatus.MatchString(strings.Join(strings.Fields(current), " ")) {
			f["personnel"] = true
		}
		if f["sent"] && e.Role == roleAuthor && accountAccess.MatchString(current) {
			f["security"] = true
		}
		if f["document"] && agreementSubject.MatchString(subject) && confidentialText.MatchString(current) {
			f["sensitive"] = true
		}
	}
}

var (
	deferredWork  = regexp.MustCompile(`(?i)\b(?:ich hole|wir holen|hole ich|holen wir)\b[^.!?]{2,170}\bnach\b`)
	futurePeriod  = cueWords(`morgen|nächste[snmr]? (?:woche|monat|jahr)|im neuen jahr|kommende[nsrm]? (?:woche|monat|jahr)`)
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

func (e OwnerEvidence) addReviewCues(subject, body string) {
	f := e.Flags
	switch {
	case f["auto"] && changeNotice.MatchString(body) && changeState.MatchString(body) && changeText.MatchString(body):
		f["recordedChange"] = true
	case f["auto"] && serviceFailure.MatchString(subject) && projectArtifact.MatchString(body) && serviceRemedy.MatchString(body) && !promotion.MatchString(body):
		f["operationalRequest"] = true
	case !f["auto"] && f["reply"] && f["document"] && confirmation.MatchString(body):
		f["confirmTerms"] = true
	}
}

func hasInvoiceNumber(text string) bool {
	for _, match := range billedDocument.FindAllStringSubmatch(text, -1) {
		id := match[1]
		if len(id) != 4 || id < "1900" || id > "2099" {
			return true
		}
	}
	return false
}

func disputedInvoice(body string) bool {
	// A period in an invoice number abbreviation does not end the sentence.
	body = billedDocument.ReplaceAllString(strings.ReplaceAll(body, ";", ". "), "invoice")
	for _, sentence := range sentenceEnd.Split(strings.ReplaceAll(body, "\n", " "), -1) {
		if invoiceWord.MatchString(sentence) && (invoiceDispute.MatchString(sentence) || invoiceQuestion.MatchString(sentence)) {
			return true
		}
	}
	return false
}

func (e OwnerEvidence) addAccessCues(subject, body string) {
	f := e.Flags
	body = strings.Join(strings.Fields(body), " ")
	if !f["auto"] || f.has("discussion", "signature") || promotion.MatchString(subject+" "+body) {
		return
	}
	if projectAccess(subject, body) || sharedSheet.MatchString(subject) && financialSheet.MatchString(subject) && financialSheet.MatchString(body) {
		f["accessChange"] = true
	}
}

func projectAccess(subject, body string) bool {
	return strings.Contains(strings.ToLower(subject), "invited you to") && accessInvite.MatchString(body) && accessObject.MatchString(body) && strings.Contains(strings.ToLower(body), "accept or decline") ||
		accessRemoval.MatchString(subject) && accessRemoval.MatchString(body) && accessObject.MatchString(body) ||
		editGranted.MatchString(body) && strings.Contains(strings.ToLower(body), "has been approved") && strings.Contains(strings.ToLower(subject), "can now edit")
}

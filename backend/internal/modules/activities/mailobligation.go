// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// MailAct is a claim about one clause. Separate clauses may leave different work open.
type MailAct struct {
	Kind, Actor, Target, Clause, Condition, State string
}

// MailFollowup withdraws only the matching clause at or before the review cutoff.
type MailFollowup struct {
	At                    time.Time
	Digest, Clause, State string
}

// MailWorkWindow separates the original evidence from subsequent fulfillment.
type MailWorkWindow struct {
	AsOf                         time.Time
	Digest                       string
	OwnerVisible, LifecycleKnown bool
	Admission                    CommitmentAdmissionEvidence
	Later                        []MailFollowup
}

// MailSuggestions counts proposals without exposing their text to other readers.
type MailSuggestions struct {
	Requests, Promises, Unresolved, Withdrawn, Duplicates int
}

// CurrentMailSuggestions only reports evidence for review. The commitment writer owns tasks.
func CurrentMailSuggestions(e MailEvidence, proposals []MailAct, w MailWorkWindow) MailSuggestions {
	var result MailSuggestions
	if !w.canReview(e) {
		result.Unresolved = len(proposals)
		return result
	}
	seen := make(map[string]bool)
	for _, p := range proposals {
		if p.State == "delivered" || p.State == "completed" || p.Target == "third_party" || p.Kind == "offer" {
			continue
		}
		if !p.supportedBy(e) {
			result.Unresolved++
			continue
		}
		if seen[p.Clause] {
			result.Duplicates++
			continue
		}
		seen[p.Clause] = true
		switch w.remaining(p, e.At) {
		case "withdrawn":
			result.Withdrawn++
		case mailUnknown:
			result.Unresolved++
		default:
			if p.Kind == mailRequest {
				result.Requests++
			} else {
				result.Promises++
			}
		}
	}
	return result
}

// A substring can omit a condition or attribute reported speech to the reader.
var (
	qualifiedMailAct = regexp.MustCompile(`(?i)\b(unless|provided that|sofern|as long as|assuming|in case|vorausgesetzt|sobald|will not|won['’]t|cannot|never|nothing|no further|no more|nicht|nichts|kein(e|en|er|em|es)?|do not|don['’]t)\b|^(should you|falls)\b`)
	conditionalAct   = regexp.MustCompile(`(?i)\b(if|wenn|once|falls)\b`)
	reminder         = regexp.MustCompile(`(?i)\b(don[’']t forget to|nicht vergessen|at once|deadline falls on)\b`)
	questionObject   = regexp.MustCompile(`(?i)\b(check|confirm|verify|see|know|determine) if\b`)
	exceptionAfter   = regexp.MustCompile(`(?i)^(unless|provided that|assuming|sofern|vorausgesetzt|falls|if|wenn|once|sobald|as long as|in case)\b`)
	reportedSpeech   = regexp.MustCompile(`(?i)\b(wrote|said|schrieb|sagte|quoted|zitat)\s*:\s*(?:[-*•]\s*)?$`)
)

// OriginalMailClause restores the sender's whitespace after a reviewer selected
// a passage from a folded preview. The original still has to pass the clause check.
func OriginalMailClause(authored, passage, kind string) string {
	text, quote := values.CollapseSpace(authored), values.CollapseSpace(passage)
	offset := strings.Index(text, quote)
	if kind != mailRequest && kind != "promise" || quote == "" || offset < 0 || strings.LastIndex(text, quote) != offset {
		return ""
	}

	start, end := -1, 0
	for word := range strings.FieldsSeq(authored) {
		pos := end + strings.Index(authored[end:], word)
		if start < 0 && offset < len(word) {
			start = pos + offset
		}
		if start >= 0 && offset+len(quote) <= len(word) {
			clause := authored[start : pos+offset+len(quote)]
			if completeMailClause(authored, clause, kind) {
				return clause
			}
			return ""
		}
		end = pos + len(word)
		offset -= len(word) + 1
	}
	return ""
}

func completeMailClause(body, clause, kind string) bool {
	if clause == "" || clause != strings.TrimSpace(clause) {
		return false
	}
	check := reminder.ReplaceAllString(clause, "")
	if kind == mailRequest {
		check = questionObject.ReplaceAllString(check, "")
	}
	if qualifiedMailAct.MatchString(check) || conditionalAct.MatchString(check) {
		return false
	}
	before, after, found := strings.Cut(body, clause)
	if !found || strings.Contains(after, clause) || reportedSpeech.MatchString(before) {
		return false
	}
	return standaloneClause(before, clause, after)
}

func standaloneClause(before, clause, after string) bool {
	before = strings.TrimRight(before, " \t")
	start := strings.LastIndexByte(before, '\n') + 1
	switch strings.TrimSpace(before[start:]) {
	case "-", "*", "•":
		before = before[:start]
	}
	// A soft line break can split a condition from the main clause.
	prefix := strings.TrimRight(before, " \t\r\n")
	if len(prefix) < len(before) {
		lead := prefix[strings.LastIndexAny(prefix, ".!?。…")+1:]
		if conditionalAct.MatchString(lead) || qualifiedMailAct.MatchString(lead) {
			return false
		}
	}
	after = strings.TrimLeft(after, " \t")
	const stops = ".!?\r\n。…"
	left, _ := utf8.DecodeLastRuneInString(before)
	end, _ := utf8.DecodeLastRuneInString(clause)
	right, _ := utf8.DecodeRuneInString(after)
	if exceptionAfter.MatchString(strings.TrimLeft(after, stops+" \t")) {
		return false
	}
	return (before == "" || strings.ContainsRune(stops, left)) && (after == "" || strings.ContainsRune(stops, end) || strings.ContainsRune(stops, right))
}

func (p MailAct) supportedBy(e MailEvidence) bool {
	if p.Condition != "unconditional" || p.State != mailOpen ||
		!completeMailClause(e.Authored, p.Clause, p.Kind) || e.Role.Since.IsZero() || e.Role.Since.After(e.At) {
		return false
	}
	switch p.Kind {
	case mailRequest:
		return e.Role.Role == "direct" && p.Actor == mailCounterparty && p.Target == mailOwner
	case "promise":
		return e.Role.Role == "author" && p.Actor == mailOwner && p.Target == mailCounterparty
	}
	return false
}

func (w MailWorkWindow) remaining(p MailAct, at time.Time) string {
	for _, f := range w.Later {
		if f.Digest != w.Digest || f.At.After(w.AsOf) || !f.At.After(at) || (f.Clause != "" && f.Clause != p.Clause) {
			continue
		}
		switch f.State {
		case "fulfilled", "dismissed", "settled", "reassigned", "edited", "completed":
			return "withdrawn"
		default:
			return mailUnknown
		}
	}
	return mailOpen
}

// CanCiteRequest keeps a verified service note distinct from a human sender.
func (e MailEvidence) CanCiteRequest() bool {
	return e.Origin == OriginHuman || e.serviceEvent == serviceComment && e.Origin == mailMachine &&
		e.Delivery.Authenticated && e.Delivery.Original && e.Role.Role == mailDirect &&
		!e.Delivery.List && !e.Delivery.Sent && e.Wrapper == mailAutomation && e.Authored != "" && !e.HasContext
}

// CanVerifyAct allows a standalone request when unread images may be signature logos.
func (e MailEvidence) CanVerifyAct() bool {
	if !e.PartialMail() {
		return e.CanCiteRequest()
	}
	return e.imagesOnly && !e.businessFile && e.DocumentState == mailUnread && e.BodyState == mailComplete &&
		!e.Excerpt && !e.Forwarded && e.Origin == OriginHuman && e.Role.Role == mailDirect &&
		e.Delivery.originalDirectMail() &&
		!fileReference.MatchString(e.Subject) && !fileReference.MatchString(e.Authored)
}

func (d MailDelivery) originalDirectMail() bool {
	return d.Original && d.Authenticated && !d.Sent && !d.Calendar && !d.List && !d.Document && d.Direction == "inbound"
}

var fileReference = regexp.MustCompile(`(?i)\b(attach(?:ed|ment|ments)?|enclosed|screenshots?|images?|photos?|pictures?|anhang|anhängen?|anlagen?|anbei|bild(?:ern?)?|fotos?|(?:beigefügt|angehängt)(?:e[nmrs]?)?)\b|đính kèm|hình ảnh`)

func (w MailWorkWindow) canReview(e MailEvidence) bool {
	return w.OwnerVisible && w.LifecycleKnown && e.Digest != "" && e.Digest == w.Digest &&
		w.Admission.OccurredAt.Equal(e.At) && w.Admission.ContextAssessed && AdmitAutomaticCommitment(w.Admission, w.AsOf, time.UTC, nil) == CommitmentCurrent &&
		e.BodyState == mailComplete && !e.Forwarded && e.CanVerifyAct()
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"regexp"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
)

// ProposalsAllowed protects existing decisions even when an assessment is still fresh.
func (s MailSnapshot) ProposalsAllowed() bool {
	return !s.Admission.UnreadLater && !s.HumanReply && !s.HumanLink && !s.ExistingWork && !s.Settled && !s.SetAside && !s.ReviewedOwed
}

// LocalAssessment keeps the reader's own verdict independent of machine labels.
func (s MailSnapshot) LocalAssessment(asOf time.Time) MailAssessment {
	if s.ReviewedOwed && s.Owed == OwedVerdictAsksUs {
		return MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true}
	}
	e := s.Evidence
	if e.serviceEvent != "" {
		return s.serviceAssessment(asOf)
	}
	if e.workCorrespondence() {
		// A business document says nothing about who owes the next step.
		return MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true, Suggestions: MailSuggestions{Unresolved: 1}}
	}
	if e.BodyState != mailComplete || e.DocumentState != mailNoFiles || e.Forwarded {
		return e.localAssessment()
	}
	if e.Origin == OriginHuman && len(e.Prior) > 0 && !e.ContextCut {
		switch strings.ToLower(strings.TrimRight(e.Authored, ".!")) {
		case "approved", "rejected", "genehmigt", "abgelehnt", "freigegeben", "please reschedule", "bitte verschieben":
			return MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true}
		}
	}
	if e.Wrapper != "" && e.Authored != "" && strings.HasSuffix(e.Authored, "?") {
		return MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true}
	}
	return e.localAssessment()
}

func (s MailSnapshot) serviceAssessment(asOf time.Time) MailAssessment {
	e := s.Evidence
	result := MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true}
	if e.serviceEvent == serviceAssignment && s.Admission.ContextAssessed && s.Admission.OccurredAt.Equal(e.At) && s.canShowMailSuggestions(asOf) {
		result.Suggestions.Requests = 1
	}
	return result
}

// PartialMail prevents decisions that need the parts the reader could not see.
func (e MailEvidence) PartialMail() bool {
	return e.DocumentState == mailUnread || e.Excerpt
}

// These cues ask for a second opinion. They cannot establish an obligation.
var ownerPromise = regexp.MustCompile(`(?i)\b((i (will|shall|am going to)|i['’]ll) (send|prepare|deliver|check|review|reply|confirm|schedule|follow up|call|share|provide)|ich (werde (dir|ihnen|den|die|das)|schicke|melde mich|kümmere mich))\b`)

var ownerRequest = regexp.MustCompile(`(?i)\b((please|(can|could|would) you( please)?)\s+(review|sign|approve|confirm|send|provide|share|check|schedule|choose|return|submit|complete)|bitte (prüfen|bestätigen|senden|schicken|unterschreiben)|könn(en sie|test du)( bitte)?)\s+\S`)

// NeedsActReview reports whether a work label still leaves a possible obligation.
func (e MailEvidence) NeedsActReview() bool {
	if e.Origin != OriginHuman {
		return false
	}
	switch e.Role.Role {
	case mailAuthor:
		return ownerPromise.MatchString(e.Authored)
	case mailDirect:
		return ownerRequest.MatchString(e.Authored)
	}
	return false
}

var businessSubject = regexp.MustCompile(`(?i)(?:^|[^\pL])(invoices?|contracts?|agreements?|proposals?|quotations?|purchase orders?|statements? of work|budgets?|payroll|nda|vertr[aä]ge?|rechnung(en)?|angebote?|bestellung(en)?|hóa đơn|hợp đồng|báo giá)(?:[^\pL]|$)`)

var promotion = regexp.MustCompile(`(?i)unsubscribe|view (this )?in (your )?browser|book (a|your) demo|newsletter|abmelden|hủy đăng ký`)

// Only a positive attention signal. An excerpt, a file or a subject cannot
// establish an obligation, dismiss a message or change its audience.
func (e MailEvidence) workCorrespondence() bool {
	if e.Digest == "" || e.Origin != OriginHuman || e.Forwarded || e.ProviderNotice || e.BodyState != mailComplete ||
		(e.Role.Role != mailDirect && e.Role.Role != mailAuthor) || e.Authored == "" || mailsubject.IsNotice(e.Subject) {
		return false
	}
	if e.DocumentState != mailNoFiles && e.DocumentState != mailUnread {
		return false
	}
	if promotion.MatchString(e.Subject) || promotion.MatchString(e.Authored) {
		return false
	}
	return e.relevantCorrespondence()
}

func (e MailEvidence) relevantCorrespondence() bool {
	topic := businessSubject.MatchString(e.Subject)
	reply := mailsubject.WithoutReplyPrefix(e.Subject) != e.Subject
	if e.businessFile && (topic || reply && e.Role.Role == mailAuthor) {
		return true
	}
	if !topic && !businessSubject.MatchString(e.Authored) {
		return false
	}
	return e.NeedsActReview() || reply && (len(e.Prior) > 0 || e.Role.Role == mailAuthor)
}

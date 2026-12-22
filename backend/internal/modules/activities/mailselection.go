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
	if e.serviceEvent == serviceAssignment || e.serviceEvent == serviceCompletion || e.meetingSummary() {
		return s.serviceAssessment(asOf)
	}
	if e.workCorrespondence() {
		// A business document says nothing about who owes the next step.
		return MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true, Suggestions: MailSuggestions{Unresolved: 1}}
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

// NeedsActReview is for the recorded two-stage grader. A work label
// alone cannot settle an obligation for either party.
func (e MailEvidence) NeedsActReview() bool {
	return e.Origin == OriginHuman && (e.Role.Role == mailDirect || e.Role.Role == mailAuthor) &&
		!e.Forwarded && !e.PartialMail() && e.Authored != ""
}

// An original document sent by the owner in a reply is evidence of delivery.
// A filename or topic alone says nothing about business relevance.
func (e MailEvidence) workCorrespondence() bool {
	return e.businessFile && e.Digest != "" && e.Origin == OriginHuman && e.Role.Role == mailAuthor &&
		e.Delivery.Sent && e.Delivery.Original && !e.Delivery.List && !e.Forwarded && !e.ProviderNotice &&
		e.BodyState == mailComplete && e.DocumentState == mailUnread && e.Authored != "" &&
		mailsubject.WithoutReplyPrefix(e.Subject) != e.Subject
}

var meetingBusiness = regexp.MustCompile(`(?i)\b(?:project status|client approval|client approved|sales team|sales pipeline|product launch|delivery plan|customer requirements|projektstatus|vertriebsteam|kundenanforderungen)\b`)

// A summary records work, but generated next steps cannot assign it to the reader.
func (e MailEvidence) meetingSummary() bool {
	if e.serviceEvent != serviceMeetingNotes || e.BodyState != mailComplete || e.Forwarded {
		return false
	}
	body := strings.ReplaceAll(e.Authored, "\r\n", "\n")
	for _, heading := range [][2]string{{"Quick Notes", "Suggested next steps"}, {"Kurznotizen", "Vorgeschlagene nächste Schritte"}} {
		_, notes, found := strings.Cut(body, "\n"+heading[0]+"\n")
		if !found {
			continue
		}
		summary, _, steps := strings.Cut(notes, "\n"+heading[1]+"\n")
		if steps && meetingBusiness.MatchString(summary) && len(strings.Fields(summary)) >= 12 {
			return true
		}
	}
	return false
}

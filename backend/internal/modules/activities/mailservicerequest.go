// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
)

// Match the service's own instruction before any user-controlled comment.
// Only the assignment is evidence. A linked document never grants access.
const serviceActor = `^[^<>()\r\n]{1,120} \([^()\s@]+@[^()\s@]+\) `

var (
	docAssignment     = regexp.MustCompile(serviceActor + `assigned you an action item in the following\s+document\s`)
	docLink           = regexp.MustCompile(`[( ]https://docs\.google\.com/(presentation|document|spreadsheets)/d/[^ /]+`)
	envelopeRequest   = regexp.MustCompile(`^hello [^,]{1,120}, [^.]{1,180} has sent you a new docusign document to view and sign\. `)
	signingLink       = regexp.MustCompile(` review documents? https://[a-z0-9-]+\.docusign\.net/signing/emailstart\.aspx\?`)
	completedEnvelope = regexp.MustCompile(`\ball parties (?:have )?(?:successfully )?(?:completed|signed|finished)\b`)
	signatureRequest  = regexp.MustCompile(serviceActor + `has requested a signature\s+review and sign:\s+https://app\.hellosign\.com/t/[^ ]+`)
)

type mailServiceEvent string

const (
	serviceAssignment mailServiceEvent = "assignment"
	serviceCompletion mailServiceEvent = "completion"
)

func (sender mailSenderFacts) serviceEvent(s MailSource, envelope storekit.MailEnvelope) mailServiceEvent {
	// A direct role requires a personal import and proof on this mailbox at receipt.
	// The service attests the request, never the trustworthiness of its customer.
	if !sender.intact || !sender.machine || !sender.authenticated || s.Role.Role != "direct" || len(envelope.To) != 1 ||
		envelope.List || envelope.Shared || envelope.VerifiedDelegate ||
		s.Role.Since.IsZero() || s.Role.Since.After(s.At) || s.BodyState != mailComplete || utf8.RuneCountInString(s.Body) > 20000 || len(envelope.From) != 1 ||
		!strings.EqualFold(envelope.From[0], sender.address) || mailsubject.IsForward(s.Subject) ||
		mailsubject.WithoutReplyPrefix(s.Subject) != s.Subject {
		return ""
	}
	_, domain, ok := strings.Cut(strings.ToLower(sender.address), "@")
	if !ok {
		return ""
	}
	_, plain := mailquote.Preamble(s.Body)
	text := strings.ToLower(strings.TrimSpace(plain))
	switch domain {
	case "docs.google.com":
		if docAssignment.MatchString(text) && docLink.MatchString(text) && strings.Count(text, "_assigned to you_") == 1 && !strings.Contains(text, "_marked as resolved_") {
			return serviceAssignment
		}
	case "docusign.net":
		text = strings.Join(strings.Fields(text), " ")
		subject := strings.ToLower(s.Subject)
		if strings.HasPrefix(subject, "complete with docusign:") && envelopeRequest.MatchString(text) && signingLink.MatchString(text) {
			return serviceAssignment
		}
		if strings.HasPrefix(subject, "completed:") && completedEnvelope.MatchString(text) &&
			(s.BusinessFile || strings.Contains(text, ".docusign.net/signing/emailstart.aspx?")) {
			return serviceCompletion
		}
	case "mail.hellosign.com":
		if signatureRequest.MatchString(text) {
			return serviceAssignment
		}
		if strings.Contains(strings.Join(strings.Fields(text), " "), "you have successfully signed") && s.DocumentState == "unread" {
			return serviceCompletion
		}
	}
	return ""
}

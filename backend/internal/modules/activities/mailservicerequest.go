// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/geminiwording"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
)

// Match the service's own instruction before any user-controlled comment.
// Only the assignment is evidence. A linked document never grants access.
const serviceActor = `^[^<>()\r\n]{1,120} \([^()\s@]+@[^()\s@]+\) `

var (
	accessRequest = regexp.MustCompile(`^[^@ <>]+@[^@ <>]+ requests access to an item: .+ https://docs[.]google[.]com/(document|spreadsheets|presentation)/d/[^ ]+ you are the owner of this document[.] to give this user access, click the link above and add them as a collaborator or viewer[.]$`)

	docAssignment     = regexp.MustCompile(serviceActor + `assigned you an action item in the following\s+document\s`)
	docLink           = regexp.MustCompile(`[( ]https://docs\.google\.com/(presentation|document|spreadsheets)/d/[^ /]+`)
	envelopeRequest   = regexp.MustCompile(`^hello [^,]{1,120}, [^.]{1,180} has sent you a new docusign document to view and sign\. `)
	signingLink       = regexp.MustCompile(` review documents? https://[a-z0-9-]+\.docusign\.net/signing/emailstart\.aspx\?`)
	completedEnvelope = regexp.MustCompile(`\ball parties (?:have )?(?:successfully )?(?:completed|signed|finished)\b`)
	signatureRequest  = regexp.MustCompile(serviceActor + `has requested a signature\s+review and sign:\s+https://app\.hellosign\.com/t/[^ ]+`)
)

type mailServiceEvent string

const (
	serviceMeetingNotes mailServiceEvent = "meeting_notes"
	serviceComment      mailServiceEvent = "comment"
	serviceAssignment   mailServiceEvent = "assignment"
	serviceCompletion   mailServiceEvent = "completion"
)

// A direct role requires a personal import and proof on this mailbox at receipt.
// The service attests the request, never the trustworthiness of its customer.
func (sender mailSenderFacts) directServiceMessage(s MailSource, envelope storekit.MailEnvelope) bool {
	return sender.intact && sender.authenticated && s.Role.Role == mailDirect && len(envelope.To) == 1 &&
		!envelope.List && !envelope.Shared && !envelope.VerifiedDelegate && !s.Role.Since.IsZero() &&
		!s.Role.Since.After(s.At) && s.BodyState == mailComplete && utf8.RuneCountInString(s.Body) <= 20000
}

// FromSender states the one sender of a message. It derives the origin and what
// the sender's service attests by the rules the stored read applies.
func (s MailSource) FromSender(address string, machine bool) MailSource {
	sender := mailSenderFacts{machine: machine, authenticated: s.Delivery.Authenticated, intact: s.Delivery.Original, address: address}
	s.Origin = sender.origin(s.Role.Role)
	recipients := []string{s.Seat}
	if s.Role.Role == "multiple" {
		recipients = append(recipients, "colleague")
	}
	envelope := storekit.MailEnvelope{Seat: s.Seat, From: []string{address}, To: recipients, List: s.Delivery.List, VerifiedSender: s.Delivery.Sent}
	s.serviceEvent = sender.serviceEvent(s, envelope)
	return s
}

func (sender mailSenderFacts) serviceEvent(s MailSource, envelope storekit.MailEnvelope) mailServiceEvent {
	if !sender.directServiceMessage(s, envelope) || len(envelope.From) != 1 || !strings.EqualFold(envelope.From[0], sender.address) || mailsubject.IsForward(s.Subject) ||
		mailsubject.WithoutReplyPrefix(s.Subject) != s.Subject {
		return ""
	}
	// A provider notice can carry human meeting text and lack the generic machine stamp.
	if strings.EqualFold(sender.address, geminiwording.NotesSender) && !envelope.VerifiedSender && s.Delivery.Direction == directionInbound {
		if _, ok := geminiwording.ParseNotes(s.Subject); ok {
			return serviceMeetingNotes
		}
	}
	if !sender.machine {
		return ""
	}
	_, domain, ok := strings.Cut(strings.ToLower(sender.address), "@")
	if !ok {
		return ""
	}
	_, plain := mailquote.Preamble(s.Body)
	text := strings.ToLower(strings.TrimSpace(plain))
	drive := strings.EqualFold(sender.address, "drive-shares-dm-noreply@google.com")
	if drive && strings.HasPrefix(strings.ToLower(s.Subject), "share request for ") && accessRequest.MatchString(strings.Join(strings.Fields(text), " ")) {
		return serviceAssignment
	}
	if domain == "docs.google.com" || drive {
		if wrapper, note := splitMailWrapper(text); wrapper != "" && note != "" && !strings.Contains(note, "://") && !s.BusinessFile && s.DocumentState == mailNoFiles {
			return serviceComment
		}
	}
	return s.providerEvent(domain, text)
}

func (s MailSource) envelopeEvent(text string) mailServiceEvent {
	text = strings.Join(strings.Fields(text), " ")
	subject := strings.ToLower(s.Subject)
	if strings.HasPrefix(subject, "complete with docusign:") && envelopeRequest.MatchString(text) && signingLink.MatchString(text) {
		return serviceAssignment
	}
	if strings.HasPrefix(subject, "completed:") && completedEnvelope.MatchString(text) &&
		(s.BusinessFile || strings.Contains(text, ".docusign.net/signing/emailstart.aspx?")) {
		return serviceCompletion
	}
	return ""
}

func (s MailSource) providerEvent(domain, text string) mailServiceEvent {
	switch domain {
	case "vanta.com":
		if strings.HasPrefix(strings.ToLower(s.Subject), "assigned controls need attention") &&
			strings.HasPrefix(text, "the following controls you've been assigned need attention as of ") &&
			strings.Contains(text, "view control (https://app.vanta.com/") &&
			strings.Contains(text, "you are receiving this email because you were assigned as an owner of a control.") {
			return serviceAssignment
		}
	case "docs.google.com":
		if docAssignment.MatchString(text) && docLink.MatchString(text) && strings.Count(text, "_assigned to you_") == 1 && !strings.Contains(text, "_marked as resolved_") {
			return serviceAssignment
		}
	case "docusign.net":
		return s.envelopeEvent(text)
	case "mail.hellosign.com":
		if signatureRequest.MatchString(text) {
			return serviceAssignment
		}
		if strings.Contains(strings.Join(strings.Fields(text), " "), "you have successfully signed") && s.DocumentState == mailUnread {
			return serviceCompletion
		}
	}
	return ""
}

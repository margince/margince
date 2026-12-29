// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package deliveryreason names what stopped a delivery, as a short code a
// screen turns into a sentence. The delivery keeps its reason as operator
// text, and this package reads the code back from that text in one place.
package deliveryreason

import (
	"regexp"
	"strings"
)

// The codes a parked or bounced delivery can carry. A consent refusal carries
// the consent engine's own reason code instead, such as footer_incomplete.
const (
	SentByHand          = "sent_by_hand"
	Bounced             = "bounced"
	ConsentRefused      = "consent_refused"
	SendScopeMissing    = "send_scope_missing"
	ConnectionRejected  = "connection_rejected"
	NoMailbox           = "no_mailbox"
	MailboxCannotSend   = "mailbox_cannot_send"
	SharedMailboxGone   = "shared_mailbox_gone"
	SenderInactive      = "sender_inactive"
	FileUnavailable     = "file_unavailable"
	FilesNotCarried     = "files_not_carried"
	CaptionTooLong      = "caption_too_long"
	LegalRequirements   = "legal_requirements"
	RetriesExhausted    = "retries_exhausted"
	OutcomeUnknown      = "outcome_unknown"
	DeferredTooLong     = "deferred_too_long"
	MailSetupIncomplete = "mail_setup_incomplete"
	ReplyWindowClosed   = "reply_window_closed"
	ChatWithColleague   = "chat_with_colleague"
	RecipientRefused    = "recipient_refused"
	RecipientNotAllowed = "recipient_not_allowed"
	Undelivered         = "undelivered"
	Unknown             = "unknown"
)

// SenderStoppedText is the stored reason of a delivery its sender took back. It
// has no code: such a delivery is not a failure.
const SenderStoppedText = "the sender stopped this message before it left"

// consentRefusal is the sentence consent.refusalReason writes, ending in the
// first refused recipient's reason code.
var consentRefusal = regexp.MustCompile(`recipients are not authorized for this message \(([a-z_]+)\)$`)

// byPhrase maps a phrase of each fixed park reason to its code. The order
// matters only where two phrases could meet in one reason, and none do.
var byPhrase = []struct{ phrase, code string }{
	{"the consent gate refused this delivery", ConsentRefused},
	{"no current authorization decision covers this attempt", ConsentRefused},
	{"was not granted the send scope", SendScopeMissing},
	{"the provider rejected the credential", ConnectionRejected},
	{"nothing is connected for", NoMailbox},
	{"cannot send messages", MailboxCannotSend},
	{"connection cannot transmit messages", MailboxCannotSend},
	{"reply window closed before the reply went out", ReplyWindowClosed},
	{"chat is a colleague's own", ChatWithColleague},
	{"no longer reads the shared mailbox", SharedMailboxGone},
	{"account is no longer active", SenderInactive},
	{"holds a read-only seat", SenderInactive},
	{"no longer available to the sender", FileUnavailable},
	{"was not kept, so there is nothing to send", FileUnavailable},
	{"channel cannot carry files", FilesNotCarried},
	{"channel carries at most", FilesNotCarried},
	{"channel accepts for one file", FilesNotCarried},
	{"channel refused to carry the files", FilesNotCarried},
	{"files as a caption, which holds at most", CaptionTooLong},
	{"does not carry what its jurisdiction requires", LegalRequirements},
	{"will not deliver to this recipient", RecipientRefused},
	{"message only the recipients on its allowed list", RecipientNotAllowed},
	{"later reported it could not deliver it", Undelivered},
	{"the retry ladder is exhausted", RetriesExhausted},
	{"the provider never confirmed whether this message was delivered", OutcomeUnknown},
	{"deferred this delivery for", DeferredTooLong},
	{"authority is configured on this send path", MailSetupIncomplete},
	{"no mail relay configured", MailSetupIncomplete},
	{"integration configured to transmit through", MailSetupIncomplete},
	{"does not understand the authority this delivery goes out under", MailSetupIncomplete},
}

// Code is the code of a parked delivery's stored reason, Unknown for a reason
// none of the park paths writes.
func Code(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == SentByHand {
		return SentByHand
	}
	if match := consentRefusal.FindStringSubmatch(reason); match != nil {
		return match[1]
	}
	for _, known := range byPhrase {
		if strings.Contains(reason, known.phrase) {
			return known.code
		}
	}
	return Unknown
}

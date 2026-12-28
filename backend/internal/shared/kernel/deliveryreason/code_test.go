// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deliveryreason

import "testing"

// Each case is a reason a park path writes today, as it writes it.
func TestCodeNamesWhatStoppedTheDelivery(t *testing.T) {
	t.Parallel()
	for reason, want := range map[string]string{
		"1 of 1 recipients are not authorized for this message (footer_incomplete)":                                            "footer_incomplete",
		"2 of 3 recipients are not authorized for this message (marketing_objection)":                                          "marketing_objection",
		"the consent gate refused this delivery":                                                                               ConsentRefused,
		"this mailbox connection was not granted the send scope; reconnect it to enable sending":                               SendScopeMissing,
		"nothing is connected for gmail to transmit through; connect it to enable sending":                                     NoMailbox,
		`provider "zalo" cannot send messages`:                                                                                 MailboxCannotSend,
		"the sender's account is no longer active; a deactivated user's mailbox may not transmit staged messages":              SenderInactive,
		"this message does not carry what its jurisdiction requires (VN: sender address)":                                      LegalRequirements,
		"the retry ladder is exhausted after 5 attempts":                                                                       RetriesExhausted,
		`policy "pacing" deferred this delivery for 25h0m0s, past the 24h0m0s maximum age`:                                     DeferredTooLong,
		"no seat authority is configured on this send path":                                                                    MailSetupIncomplete,
		"a file attached to this message is no longer available to the sender; it was archived, or their access was withdrawn": FileUnavailable,
		"the provider rejected the credential this delivery transmits through; reconnect it to resume sending":                 ConnectionRejected,
		"the provider never confirmed whether this message was delivered, and it will not be retried: a second attempt could deliver it twice with nothing able to tell. Check the conversation and send again if it did not arrive":                                                OutcomeUnknown,
		"this channel refused to carry the files this message was staged with, and it was not sent: sending the text without them would misrepresent what it contains. Retrying changes nothing — check the files against what this channel accepts, or share them another way":     FilesNotCarried,
		"the zalo channel carries the text of a message with files as a caption, which holds at most 1000 characters, and this message has 1200; it was not sent, because neither shortening it nor sending it as two messages would be what you wrote — shorten it and send again": CaptionTooLong,
		"this whatsapp chat is a colleague's own, so the reply was not sent; write to the customer in their own chat":                                                                                                                                                               ChatWithColleague,
		"the customer's zalo_oa reply window closed before the reply went out; reply again once the customer writes":                                                                                                                                                                ReplyWindowClosed,
		"the messaging provider will not deliver to this recipient. Retrying and reconnecting the channel both change nothing — reach them another way":                                                                                                                             RecipientRefused,
		"the messaging provider lets this sender message only the recipients on its allowed list, and this recipient is not on it. Add them to the list in the provider's settings, or send from a number without one":                                                              RecipientNotAllowed,
		"the messaging provider accepted this message and later reported it could not deliver it. Check the conversation, then send again or reach them another way":                                                                                                                Undelivered,
		"something no park path writes": Unknown,
		"":                              Unknown,
	} {
		if got := Code(reason); got != want {
			t.Errorf("Code(%q) = %q, want %q", reason, got, want)
		}
	}
}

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
		"something no park path writes":                                                                                        Unknown,
		"":                                                                                                                     Unknown,
	} {
		if got := Code(reason); got != want {
			t.Errorf("Code(%q) = %q, want %q", reason, got, want)
		}
	}
}

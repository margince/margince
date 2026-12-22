// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailidentity

import (
	"strings"
	"testing"
)

func TestHasMachineLocalpartReadsOnlyTheLocalPart(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]bool{
		"signing-noreply@example.com":  true,
		"mailer-daemon@example.com":    true,
		"receipts@example.com":         true,
		"Calendar-Notification@x.test": true,
		// A human whose name holds a marker word in the middle.
		"anna.notify.weber@example.com": false,
		// A mail-infrastructure domain with human staff is IsMachineAddress's question.
		"anna@sendgrid.com": false,
		"noreply":           false,
		"@example.com":      false,
	} {
		if got := HasMachineLocalpart(address); got != want {
			t.Errorf("HasMachineLocalpart(%q) = %v, want %v", address, got, want)
		}
	}
}

func TestIsMachineAddressStillRefusesTheInfrastructureDomains(t *testing.T) {
	t.Parallel()
	if !IsMachineAddress("anna@docusign.net") {
		t.Error("an address on a transactional relay domain is no longer a machine address")
	}
	if !IsMachineAddress("noreply@example.com") {
		t.Error("a noreply local part is no longer a machine address")
	}
	if IsMachineAddress("anna@example.com") {
		t.Error("a human's address reads as a machine address")
	}
}

// Bounces do not arrive with a tidy localpart. VERP encodes the original
// recipient into the address and BATV signs the return path. The shapes a real
// mail system emits carry tags a plain equality check never sees.
func TestDeliverySystemSendersAreRecognizedInTheShapesTheyArriveIn(t *testing.T) {
	drops := []string{
		"MAILER-DAEMON@x.com", "m.a.i.l.e.r-daemon@x.com", "post-master@x.com",
		"mailer_daemon@x.com", // `_` too: the T2 registry strips it, so this must
		"bounces-12345@x.com", "bounce+tag@x.com",
		"bounce+tag-42@x.com", "prvs=1234abcd=owner@x.com", "msprvs1=abc=bounces@x.com",
	}
	for _, addr := range drops {
		if !IsDeliverySystemSender(addr) {
			t.Errorf("%s reached the tier gate — there is no correspondent behind the transport system", addr)
		}
	}
	keeps := []string{"no-reply@x.com", "notifications@x.com", "alice@x.com", "bouncer@x.com", "postmaster.team@x.com", "postmaster", ""}
	for _, addr := range keeps {
		if IsDeliverySystemSender(addr) {
			t.Errorf("%s was dropped as delivery-system mail — a real sender is behind it", addr)
		}
	}
}

func TestNotificationAddressesAreSendingSystemsButHumansAtTheBaseDomainAreNot(t *testing.T) {
	t.Parallel()
	token := strings.Repeat("aorgB9", 34)
	for address, want := range map[string]bool{
		"d+" + token + "@docs.google.com":               true,
		"D+" + token + "@DOCS.GOOGLE.COM":               true,
		"d+" + token + "@example.com":                   true,
		"drive-shares-dm-noreply@drive.google.com":      true,
		"someone@calendar.google.com":                   true,
		"anna@google.com":                               false,
		"anna@example.com":                              false,
		"anna+invoices@example.com":                     false,
		"a+" + strings.Repeat("x", 31) + "@example.com": false,
		"ab+" + token + "@example.com":                  false,
	} {
		if got := HasMachineLocalpart(address); got != want {
			t.Errorf("HasMachineLocalpart(%.40q) = %v, want %v", address, got, want)
		}
		if got := IsMachineAddress(address); got != want {
			t.Errorf("IsMachineAddress(%.40q) = %v, want %v", address, got, want)
		}
	}
}

func TestHubSpotBCCHostIsMachine(t *testing.T) {
	t.Parallel()
	for _, technical := range []string{"12345@bcc.eu1.hubspot.com", "4711@bcc.hubspot.com", "Log@BCC.HubSpot.com"} {
		if !HasMachineLocalpart(technical) || !IsMachineAddress(technical) {
			t.Errorf("%s logs mail into a CRM and must not name a human", technical)
		}
	}
	for _, human := range []string{
		"anna@hubspot.com", "1987@gmail.com", "anna+crm@acme.com", "bcc@acme.com",
		"anna@eu1.hubspot.com", "max@bcc.evil-hubspot.com",
	} {
		if HasMachineLocalpart(human) {
			t.Errorf("%s may be a human and must stay valid", human)
		}
	}
}

func TestRecruitingRelaysRequireTheExactHostAndUUIDShape(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]bool{
		"group-11111111-2222-4333-8444-555555555555@hire.lever.co": true,
		"GROUP-AAAAAAAA-BBBB-4CCC-8DDD-EEEEEEEEEEEE@HIRE.LEVER.CO": true,
		"alice@lever.co":            false,
		"alice@hire.lever.co":       false,
		"group-sales@example.com":   false,
		"group-sales@hire.lever.co": false,
		"group-11111111-2222-4333-8444-555555555555@example.com":               false,
		"group-11111111-2222-4333-8444-555555555555@hire.lever.co.example.com": false,
		"group-11111111222243338444555555555555@hire.lever.co":                 false,
		"group-11111111-2222-4333-8444-55555555555z@hire.lever.co":             false,
		"11111111-2222-4333-8444-555555555555@hire.lever.co":                   false,
	} {
		if got := IsMachineAddress(address); got != want {
			t.Errorf("IsMachineAddress(%q) = %v, want %v", address, got, want)
		}
		if got := HasMachineLocalpart(address); got != want {
			t.Errorf("HasMachineLocalpart(%q) = %v, want %v", address, got, want)
		}
		if IsDeliverySystemSender(address) {
			t.Errorf("%s must keep its mail", address)
		}
	}
}

func TestRelayOnlyDomainsAreMachineButTheVendorsOwnDomainIsNot(t *testing.T) {
	t.Parallel()
	for _, relay := range []string{"acme+deal42@pipedrivemail.com", "dse_NA3@docusign.net", "team@eu.pipedrivemail.com"} {
		if !HasMachineLocalpart(relay) || !IsMachineAddress(relay) {
			t.Errorf("%s is a relay and must not name a human", relay)
		}
	}
	for _, human := range []string{"anna@pipedrive.com", "anna@docusign.com", "anna@pipedrivemail.com.example"} {
		if HasMachineLocalpart(human) {
			t.Errorf("%s may be a human and must stay valid", human)
		}
	}
}

func TestInboundNoticeFromABuyerDoesNotClassifyTheirNextReply(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind, direction, subject string
		machine                  bool
	}{
		{"email", "inbound", "Automatic reply: Offer", true},
		{"email", "inbound", "  UNDELIVERABLE: Offer", true},
		{"email", "inbound", "Automatische Antwort: Anfrage", true},
		{"email", "inbound", "Delivery Status Notification (Failure)", true},
		{"email", "inbound", "Undelivered Mail Returned to Sender", true},
		{"email", "inbound", "Mail delivery failed: returning message to sender", true},
		{"email", "inbound", "Abwesenheitsnotiz: Anfrage", true},
		{"email", "inbound", "Out of office: Offer", true},
		{"email", "inbound", "Out of office until Friday", false},
		{"email", "inbound", "Mail delivery failed: please call", false},
		{"email", "inbound", "Re: Out of office: Offer", false},
		{"email", "inbound", "Re: Automatic reply: Offer", false},
		{"email", "inbound", "Fwd: Undeliverable: Offer", false},
		{"email", "inbound", "Offer", false},
		{"email", "outbound", "Automatic reply: Offer", false},
		{"message", "inbound", "Undeliverable: Offer", false},
	} {
		if got := InboundFromSendingSystem(tc.kind, tc.direction, "buyer@example.test", tc.subject); got != tc.machine {
			t.Errorf("%s %s %q classified as machine=%t", tc.direction, tc.kind, tc.subject, got)
		}
	}
}

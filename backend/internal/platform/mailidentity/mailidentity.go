// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package mailidentity normalizes mailbox identities and excludes machine-only discoveries.
package mailidentity

import (
	"net/mail"
	"strings"

	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
)

var transactionalBaseline = map[string]struct{}{
	"sendgrid.net":      {}, // Twilio SendGrid relay
	"sendgrid.com":      {},
	"mailgun.org":       {}, // Mailgun
	"mailgun.info":      {},
	"amazonses.com":     {}, // Amazon SES
	"mandrillapp.com":   {}, // Mailchimp Transactional
	"mcsv.net":          {}, // Mailchimp
	"mcdlv.net":         {},
	"mailchimpapp.net":  {},
	"rsgsv.net":         {}, // Mailchimp campaign
	"postmarkapp.com":   {}, // Postmark
	"sparkpostmail.com": {}, // SparkPost
	"createsend.com":    {}, // Campaign Monitor
	"cmail19.com":       {},
}

// foldLocalpart lowercases a local part and drops the separators that spell
// the same mailbox several ways (mailer-daemon, mailer_daemon, mailer.daemon).
func foldLocalpart(localpart string) string {
	local := correspondence.Fold(localpart)
	return strings.NewReplacer(".", "", "-", "", "_", "").Replace(local)
}

// deliverySystemNames are the folded local parts the message-transport system
// itself writes from.
var deliverySystemNames = map[string]bool{
	"mailerdaemon": true, "postmaster": true, "bounce": true, "bounces": true,
}

// IsMachineLocalpart recognizes address local parts that cannot hold a human reply.
func IsMachineLocalpart(localpart string) bool {
	local := foldLocalpart(localpart)
	if deliverySystemNames[local] {
		return true
	}
	switch local {
	case "noreply", "donotreply", "nreply", "notifications", "notification", "mailer", "newsletter":
		return true
	}
	return false
}

// IsDeliverySystemSender flags mail from the message-transport system itself:
// a bounce, a DSN, a postmaster notice. There is no correspondent behind it, so
// capture drops it and the import write door refuses it as received mail.
//
// Narrower than "looks automated". A no-reply or notifications address is a
// real company writing to the workspace (a signed envelope, an invoice). Such a
// message keeps its place on the timeline. The tier gate suppresses the contact
// and company derivation.
func IsDeliverySystemSender(address string) bool {
	local, _, found := strings.Cut(strings.ToLower(address), "@")
	if !found {
		return false
	}
	// BATV/prvs tags sit before any separator a fold would strip. The scheme
	// signs the return path, which this never sees. A relay that rewrites From
	// with a tag has its mail dropped: a timeline row lost, nothing granted.
	if strings.HasPrefix(local, "prvs=") || strings.HasPrefix(local, "msprvs1=") {
		return true
	}
	// VERP encodes the original recipient into the bounce address
	// (bounces-12345@, bounce+tag@), so the plus tag and trailing digits go first.
	local = foldLocalpart(correspondence.LocalPartBase(local))
	return deliverySystemNames[strings.TrimRight(local, "0123456789")]
}

var machineMarkers = map[string]bool{
	"noreply": true, "noreplies": true, "donotreply": true, "notreply": true,
	"nreply": true, "notification": true, "notifications": true, "notify": true,
	"mailerdaemon": true, "autoreply": true, "automailer": true, "automated": true,
	"receipt": true, "receipts": true,
}

// HasMachineMarker keeps separators and marker positions so personal names such as
// anna.notify.weber are not mistaken for machine senders such as calendar-notification.
func HasMachineMarker(localpart string) bool {
	local := correspondence.Fold(localpart)
	parts := strings.FieldsFunc(local, func(r rune) bool {
		return r == '.' || r == '-' || r == '_' || r == '+'
	})
	if len(parts) == 0 {
		return false
	}
	if machineMarkers[parts[0]] || machineMarkers[parts[len(parts)-1]] {
		return true
	}
	return machineMarkers[strings.Join(parts, "")] ||
		machineMarkers[strings.Join(parts[1:], "")]
}

// notificationHosts are full mail hosts that only a groupware service's
// document, drive and calendar notices come from. They are matched whole, never
// by registrable domain, because a human sender can hold a mailbox at the base domain.
var notificationHosts = map[string]bool{
	"docs.google.com":     true,
	"drive.google.com":    true,
	"calendar.google.com": true,
}

// tokenReplyMinLength is the shortest opaque token after "<letter>+" that
// counts as a reply-routing token. A human sender's own name+tag address is far
// shorter.
const tokenReplyMinLength = 32

// isTokenReplyLocalpart matches the reply address a notification mailer mints:
// one letter, a plus, and a long opaque token (d+<token>).
func isTokenReplyLocalpart(local string) bool {
	return len(local) >= 2+tokenReplyMinLength && local[1] == '+' &&
		(local[0] >= 'a' && local[0] <= 'z' || local[0] >= 'A' && local[0] <= 'Z')
}

// machineShape is the one rule for "this address belongs to a sending
// system". It matches a marker local part, a token reply address or a
// notification host. It also matches a technical destination host, such as a
// CRM's BCC logging address, and any address on a relay-only domain.
func machineShape(address string) bool {
	at := strings.LastIndex(address, "@")
	if at <= 0 || at == len(address)-1 {
		return false
	}
	local, host := address[:at], strings.ToLower(address[at+1:])
	return IsMachineLocalpart(local) || HasMachineMarker(local) ||
		isTokenReplyLocalpart(local) || isRecruitingRelay(local, host) ||
		notificationHosts[host] || technicalDestinationHost(host) ||
		relayOnlyDomains[freemail.Registrable(host)]
}

const signatureRelay = "docusign.net"

// SignatureSender accepts only the signing service, even among mailbox-free relays.
func SignatureSender(address string) bool {
	_, host, ok := strings.Cut(strings.ToLower(address), "@")
	return ok && freemail.Registrable(host) == signatureRelay
}

// relayOnlyDomains are registrable domains that hold no human mailbox at all:
// a CRM's per-deal logging relay and an e-signature envelope sender. The
// vendor's own staff write from another domain, so no human is refused here.
// Infrastructure counts them as well, so they also get no company.
var relayOnlyDomains = map[string]bool{
	"pipedrivemail.com": true,
	"docusign.net":      true,
}

// IsRecruitingRelayAddress identifies a routing address that must stay available
// for review when correcting old contacts, rather than being auto-archived.
func IsRecruitingRelayAddress(address string) bool {
	local, host, found := strings.Cut(strings.ToLower(address), "@")
	return found && isRecruitingRelay(local, host)
}

func isRecruitingRelay(local, host string) bool {
	if host != "hire.lever.co" {
		return false
	}
	token, found := strings.CutPrefix(strings.ToLower(local), "group-")
	if !found || len(token) != 36 {
		return false
	}
	parsed, err := ids.Parse(token)
	return err == nil && parsed.String() == token
}

// technicalDestinationHosts are the registrable domains whose `bcc` host logs
// mail into a CRM. Only that host is technical: a human at the domain itself,
// such as anna@hubspot.com, is not.
var technicalDestinationHosts = map[string]bool{"hubspot.com": true}

// technicalDestinationHost matches a host whose leftmost label is `bcc` under a
// technical destination domain: bcc.hubspot.com and bcc.eu1.hubspot.com, not
// hubspot.com. The local part is never read, so a numeric one decides nothing.
func technicalDestinationHost(host string) bool {
	first, rest, ok := strings.Cut(host, ".")
	if !ok || first != "bcc" {
		return false
	}
	return technicalDestinationHosts[freemail.Registrable(rest)]
}

// HasMachineLocalpart reports whether an address names a sending system rather
// than a human. It reads the local part, a notification host, a technical
// destination host and the relay-only domains. No domain allowlist overrules
// it, because nobody answers at noreply@ or at a relay-only domain.
func HasMachineLocalpart(address string) bool { return machineShape(address) }

// IsMachineAddress reports mail infrastructure and machine-only sender addresses.
func IsMachineAddress(address string) bool {
	if machineShape(address) {
		return true
	}
	at := strings.LastIndex(address, "@")
	if at <= 0 || at == len(address)-1 {
		return false
	}
	base := freemail.Registrable(address[at+1:])
	if base == "" {
		return false
	}
	return Infrastructure(base)
}

// Infrastructure reports a registrable domain reserved for transactional mail.
// A relay-only domain is infrastructure too, so it gets no company question.
func Infrastructure(domain string) bool {
	_, ok := transactionalBaseline[domain]
	return ok || relayOnlyDomains[domain]
}

// BareAddress extracts the address from a provider display label.
func BareAddress(label string) string {
	parsed, err := mail.ParseAddress(strings.TrimSpace(label))
	if err != nil {
		return label
	}
	return parsed.Address
}

// ReaderAddress folds a declared identity without reviving a machine-only discovery.
func ReaderAddress(label, source string) string {
	if DiscoveredMachineAddress(source, label) {
		return ""
	}
	return correspondence.Fold(BareAddress(label))
}

// DiscoveredMachineAddress rejects only machine identities inferred from delivery.
func DiscoveredMachineAddress(source, label string) bool {
	return source == "delivered_to" && IsMachineAddress(BareAddress(label))
}

// InboundFromSendingSystem classifies the message, not the mailbox. An
// absence notice can come from the same address as a buyer's next reply.
func InboundFromSendingSystem(kind, direction, from, subject string) bool {
	return kind == "email" && direction == "inbound" && (IsMachineAddress(from) || mailsubject.IsNotice(subject))
}

// SeatAddressKey is the spelling seat-address checks, their set and their
// locks compare: ReaderAddress, then FoldAddress.
func SeatAddressKey(label, source string) string {
	return FoldAddress(ReaderAddress(label, source))
}

// FoldAddress lowercases an address and normalizes its domain the way
// NormalizeDomain does, so a unicode domain and its punycode form are one
// address. Plus-addressing is kept: `me+news@` is another address.
func FoldAddress(address string) string {
	folded := correspondence.Fold(address)
	at := strings.LastIndex(folded, "@")
	if at < 0 {
		return folded
	}
	domain := NormalizeDomain(folded[at+1:])
	if domain == "" {
		return folded
	}
	return folded[:at+1] + domain
}

// CorrespondenceLockKey is the key every writer of the correspondence fact
// takes, folded through IDNA so two spellings of one domain take one lock.
// It lives here because correspondence is tier 0 and stdlib only, so it
// cannot fold. One function, because two writers composing it differently
// take two locks.
func CorrespondenceLockKey(address string) string {
	return correspondence.LockIdentity(FoldAddress(address))
}

// AddressSpellings returns the folded address with each of
// owndomain.Spellings for its domain. An address with no domain is itself.
func AddressSpellings(address string) []string {
	folded := FoldAddress(address)
	at := strings.LastIndex(folded, "@")
	if at < 0 {
		if folded == "" {
			return nil
		}
		return []string{folded}
	}
	domains := owndomain.Spellings(folded[at+1:])
	if len(domains) == 0 {
		return []string{folded}
	}
	out := make([]string, 0, len(domains))
	for _, domain := range domains {
		out = append(out, folded[:at+1]+domain)
	}
	return out
}

// NormalizeDomain is the one domain fold, owndomain.Fold, so a seat's address
// and an own domain compare in the same form.
func NormalizeDomain(domain string) string { return owndomain.Fold(domain) }

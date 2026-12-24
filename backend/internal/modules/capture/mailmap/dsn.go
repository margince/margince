// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

// Reading a delivery-status notification (RFC 3464) for the one thing the
// product can act on: WHICH sent message bounced, and how finally.
//
// This is a second pass over the raw bytes rather than a branch inside
// Parse: a DSN never becomes a timeline row (SkipReason drops the
// delivery-system sender before capture), so the two readings share nothing
// but the wire format, and the main parse stays free of a shape it would
// carry for every ordinary message.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/textproto"
	"slices"
	"strings"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// dsnPartCap bounds how much of any single report part is read. A real
// delivery-status part is a few hundred bytes; the cap only exists so a
// hostile message cannot buy an unbounded read.
const dsnPartCap = 64 * 1024

// BounceAuthority is what a transport lets the reader believe about who wrote a
// delivery report. The zero value believes nothing.
type BounceAuthority struct {
	// Server is the authserv-id whose topmost Authentication-Results the
	// transport guarantees its own receiving server wrote. Empty for a transport
	// that cannot, because a sender can put any header on a message that no
	// server stamped.
	Server string
	// ReportingDomains are the From domains the mailbox provider's own mail
	// system sends delivery reports from.
	ReportingDomains []string
}

// authorProven reports whether the receiving server authenticated the report's
// From as the provider's own mail system. A domain shared with the failed
// address proves nothing, since a colleague there passes the same check.
func (a BounceAuthority) authorProven(header mail.Header) bool {
	verdict := TopSenderAuthentication(header)
	author := strings.ToLower(verdict.DMARCPassDomain)
	if a.Server == "" || verdict.Server != a.Server || author == "" {
		return false
	}
	return slices.Contains(a.ReportingDomains, author)
}

// ParseBounce reads raw as a delivery-status notification and reports what
// bounced. ok is false for anything that is not a parseable DSN naming an
// original message — including the "delivery has been delayed, no action
// required" notices that are a courtesy, not an outcome. The caller decides
// what to do with a report; this only reads one.
func ParseBounce(raw []byte, authority BounceAuthority) (connector.BounceReport, bool) {
	root, err := message.Read(bytes.NewReader(raw))
	if !usablePart(err) {
		return connector.BounceReport{}, false
	}
	header := mail.Header{Header: root.Header}
	if !isDeliveryReport(header) {
		return connector.BounceReport{}, false
	}
	status, originalID, whole := readReportParts(root)
	if !whole {
		// The unread rest may name another message, so nothing is marked on it.
		return connector.BounceReport{}, false
	}
	if originalID == "" {
		// Some systems put the original id on the report envelope instead of
		// returning the message.
		originalID = strings.Trim(header.Get("In-Reply-To"), "<> \t")
	}
	if originalID == "" || !status.found {
		return connector.BounceReport{}, false
	}
	kind := connector.BounceSoft
	if status.hard {
		kind = connector.BounceHard
	}
	// Every field crossed the wire in a message an attacker shaped, and a
	// byte sequence that is not UTF-8 would fail the database write — which
	// the pull retries forever, one poison report wedging the whole mailbox.
	recipient := strings.ToValidUTF8(status.recipient, "\uFFFD")
	return connector.BounceReport{
		MessageID:    strings.ToValidUTF8(originalID, "\uFFFD"),
		Recipient:    recipient,
		Kind:         kind,
		Reason:       strings.ToValidUTF8(status.reason, "\uFFFD"),
		AuthorProven: authority.authorProven(header),
	}, true
}

// readReportParts reads the delivery status and the returned message's id. Its
// bound counts containers too. Each level of nesting reads through all those
// above it, so an unbounded walk costs the square of what the sender wrote.
// whole is false when the bound ended the walk. A structural fault ends it too,
// and then what was read is all there is.
func readReportParts(root *message.Entity) (status dsnStatus, originalID string, whole bool) {
	examined := 0
	err := root.Walk(func(_ []int, part *message.Entity, err error) error {
		if examined++; examined > maxPartsExamined {
			return errWalkBounded
		}
		if !usablePart(err) {
			return err
		}
		partType, _, err := part.Header.ContentType()
		if err != nil {
			return nil //nolint:nilerr // a part whose type cannot be read is neither of the two
		}
		switch partType {
		case "message/delivery-status":
			status = readDeliveryStatus(part.Body)
		case "message/rfc822", "text/rfc822-headers":
			originalID = originalMessageID(part.Body)
		}
		return nil
	})
	return status, originalID, !errors.Is(err, errWalkBounded)
}

// dsnStatus is what the delivery-status part said about the FIRST recipient
// whose delivery actually failed.
type dsnStatus struct {
	found     bool
	hard      bool
	reason    string
	recipient string
}

// readDeliveryStatus reads the RFC 3464 field groups: one per-message group,
// then one group per recipient. A recipient group with Action: failed is a
// bounce; its Status class answers how final (5.x.x permanent → hard,
// anything else → soft), and Diagnostic-Code is the receiving system's own
// sentence about why.
func readDeliveryStatus(body io.Reader) dsnStatus {
	fields := textproto.NewReader(bufio.NewReader(io.LimitReader(body, dsnPartCap)))
	for {
		group, err := fields.ReadMIMEHeader()
		if len(group) == 0 && err != nil {
			return dsnStatus{}
		}
		action := strings.ToLower(strings.TrimSpace(group.Get("Action")))
		if action != "failed" {
			if err != nil {
				return dsnStatus{}
			}
			continue
		}
		// A failed action must carry a well-formed status class: 5 is a
		// permanent refusal, 4 a temporary one. A report that says failed
		// with no readable class is malformed, and a malformed report must
		// not become a durable fact by defaulting to either kind.
		statusClass, _, _ := strings.Cut(strings.TrimSpace(group.Get("Status")), ".")
		if statusClass != "4" && statusClass != "5" {
			return dsnStatus{}
		}
		recipient := reportedAddress(group.Get("Final-Recipient"))
		if recipient == "" {
			recipient = reportedAddress(group.Get("Original-Recipient"))
		}
		if recipient == "" {
			// A failure that names nobody is a report the store could never
			// verify against the sent row; unnameable is unrecordable.
			return dsnStatus{}
		}
		return dsnStatus{
			found:     true,
			hard:      statusClass == "5",
			reason:    diagnosticReason(group.Get("Diagnostic-Code")),
			recipient: recipient,
		}
	}
}

// diagnosticReason keeps the human half of a Diagnostic-Code, whose defined
// shape is "<type>; <text>" — the type (almost always "smtp") tells an
// operator nothing the text does not. Control characters are dropped: the
// text is attacker-writable and ends up in an operator's terminal and a
// webhook payload, where a stray escape sequence or newline is a lie about
// where the reason ends.
func diagnosticReason(code string) string {
	if _, text, found := strings.Cut(code, ";"); found {
		code = text
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, code))
}

// reportedAddress reads an RFC 3464 address field, whose defined shape is
// "<address-type>; <address>" — rfc822 in every case a mail bounce can name.
func reportedAddress(field string) string {
	if _, addr, found := strings.Cut(field, ";"); found {
		field = addr
	}
	return strings.TrimSpace(field)
}

// originalMessageID reads the returned message's own Message-ID from a
// message/rfc822 or text/rfc822-headers part — both open with header lines,
// which is all this needs.
func originalMessageID(body io.Reader) string {
	fields := textproto.NewReader(bufio.NewReader(io.LimitReader(body, dsnPartCap)))
	header, err := fields.ReadMIMEHeader()
	if err != nil && !errors.Is(err, io.EOF) && len(header) == 0 {
		return ""
	}
	return strings.Trim(header.Get("Message-Id"), "<> \t")
}

// RecordIfBounce hands raw to the sink when it is a delivery report naming a
// message, and does nothing otherwise. A nil sink is a connector wired
// without bounce recording, and keeps the old behaviour — the report is
// dropped. A sink error propagates, because losing a bounce silently is the
// exact invisibility this path exists to end; the pull retries the message
// later.
func RecordIfBounce(ctx context.Context, raw []byte, sink connector.BounceSink, authority BounceAuthority) error {
	if sink == nil {
		return nil
	}
	report, ok := ParseBounce(raw, authority)
	if !ok {
		return recordIfAutoReply(ctx, raw, sink)
	}
	return sink.RecordBounce(ctx, report)
}

// recordIfAutoReply hands an out-of-office reply that names its return day to a
// sink that takes one. The reply stays off the timeline either way.
func recordIfAutoReply(ctx context.Context, raw []byte, sink connector.BounceSink) error {
	reporter, ok := sink.(connector.AutoReplySink)
	if !ok {
		return nil
	}
	report, ok := ParseAutoReply(raw)
	if !ok {
		return nil
	}
	return reporter.RecordAutoReply(ctx, report)
}

// isDeliveryReport answers whether a message IS a delivery-status notification,
// by the shape RFC 3464 defines one by: `multipart/report` carrying
// `report-type=delivery-status`.
//
// THE SENDER IS NOT PART OF THE TEST. RFC 3464 puts no requirement on the From,
// and real reporters use their own domains — a bar on mailer-daemon-shaped
// localparts reads a convention as a rule and misses every reporter that does
// not follow it, which is a bounce the workspace never learns about.
//
// It is not a proof of origin either. The From is attacker-writable whatever it
// says. The store bounds a forged report afterwards with the recipient and
// mailbox-owner match. Only a report whose author BounceAuthority proves may stop
// an address that another recipient shares. The shape decides whether this is a
// report at all.
func isDeliveryReport(header mail.Header) bool {
	contentType, params, err := header.ContentType()
	if err != nil {
		return false
	}
	return contentType == "multipart/report" &&
		strings.EqualFold(params["report-type"], "delivery-status")
}

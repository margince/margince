// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// hardBounceFixture is the RFC 3464 shape the large mail systems send: a
// human-readable part, the machine-readable delivery-status part, and the
// original message's headers.
func hardBounceFixture() []byte {
	return crlf(
		"From: Mail Delivery Subsystem <mailer-daemon@mail.example.com>",
		"To: me@myco.com",
		"Subject: Undelivered Mail Returned to Sender",
		"Message-ID: <report-1@mail.example.com>",
		"Content-Type: multipart/report; report-type=delivery-status; boundary=\"BOUND\"",
		"",
		"--BOUND",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Your message could not be delivered.",
		"--BOUND",
		"Content-Type: message/delivery-status",
		"",
		"Reporting-MTA: dns; mail.example.com",
		"",
		"Final-Recipient: rfc822; gone@customer.example",
		"Action: failed",
		"Status: 5.1.1",
		"Diagnostic-Code: smtp; 550 5.1.1 user unknown",
		"",
		"--BOUND",
		"Content-Type: text/rfc822-headers",
		"",
		"From: me@myco.com",
		"To: gone@customer.example",
		"Message-ID: <sent-42@myco.com>",
		"Subject: The offer",
		"",
		"--BOUND--",
		"",
	)
}

func TestParseBounceReadsAHardBounce(t *testing.T) {
	report, ok := ParseBounce(hardBounceFixture(), BounceAuthority{})
	if !ok {
		t.Fatal("a permanent-failure DSN was not read as a bounce")
	}
	if report.MessageID != "sent-42@myco.com" {
		t.Errorf("MessageID = %q, want the ORIGINAL message's id sent-42@myco.com", report.MessageID)
	}
	if report.Kind != connector.BounceHard {
		t.Errorf("Kind = %q, want hard — 5.1.1 is a permanent refusal", report.Kind)
	}
	if report.Reason != "550 5.1.1 user unknown" {
		t.Errorf("Reason = %q, want the diagnostic text without its smtp; prefix", report.Reason)
	}
	if report.Recipient != "gone@customer.example" {
		t.Errorf("Recipient = %q, want the Final-Recipient address", report.Recipient)
	}
}

func TestParseBounceReadsATemporaryFailureAsSoft(t *testing.T) {
	raw := crlf(
		"From: mailer-daemon@mail.example.com",
		"To: me@myco.com",
		"Subject: Delivery problem",
		"Message-ID: <report-2@mail.example.com>",
		"In-Reply-To: <sent-43@myco.com>",
		"Content-Type: multipart/report; report-type=delivery-status; boundary=\"B2\"",
		"",
		"--B2",
		"Content-Type: message/delivery-status",
		"",
		"Reporting-MTA: dns; mail.example.com",
		"",
		"Final-Recipient: rfc822; away@customer.example",
		"Action: failed",
		"Status: 4.2.2",
		"Diagnostic-Code: smtp; 452 4.2.2 mailbox full",
		"",
		"--B2--",
		"",
	)
	report, ok := ParseBounce(raw, BounceAuthority{})
	if !ok {
		t.Fatal("a temporary-failure DSN was not read as a bounce")
	}
	if report.Kind != connector.BounceSoft {
		t.Errorf("Kind = %q, want soft — 4.2.2 says nothing durable about the address", report.Kind)
	}
	if report.MessageID != "sent-43@myco.com" {
		t.Errorf("MessageID = %q, want the envelope In-Reply-To fallback sent-43@myco.com", report.MessageID)
	}
}

// A delay notice says the mail has NOT failed; recording it as a bounce would
// tell a rep their mail did not arrive while the system is still trying.
func TestParseBounceIgnoresADelayNotice(t *testing.T) {
	raw := crlf(
		"From: mailer-daemon@mail.example.com",
		"To: me@myco.com",
		"Subject: Delivery delayed",
		"Message-ID: <report-3@mail.example.com>",
		"In-Reply-To: <sent-44@myco.com>",
		"Content-Type: multipart/report; report-type=delivery-status; boundary=\"B3\"",
		"",
		"--B3",
		"Content-Type: message/delivery-status",
		"",
		"Reporting-MTA: dns; mail.example.com",
		"",
		"Action: delayed",
		"Status: 4.4.1",
		"",
		"--B3--",
		"",
	)
	if _, ok := ParseBounce(raw, BounceAuthority{}); ok {
		t.Error("a delay notice was read as a bounce")
	}
}

func TestParseBounceIgnoresOrdinaryMail(t *testing.T) {
	if _, ok := ParseBounce(inboundFixture(), BounceAuthority{}); ok {
		t.Error("an ordinary message was read as a bounce")
	}
}

type recordingBounceSink struct {
	reports []connector.BounceReport
	err     error
}

func (r *recordingBounceSink) RecordBounce(_ context.Context, report connector.BounceReport) error {
	r.reports = append(r.reports, report)
	return r.err
}

func TestRecordIfBounceHandsTheReportToTheSink(t *testing.T) {
	sink := &recordingBounceSink{}
	if err := RecordIfBounce(context.Background(), hardBounceFixture(), sink, BounceAuthority{}); err != nil {
		t.Fatalf("RecordIfBounce: %v", err)
	}
	if len(sink.reports) != 1 || sink.reports[0].MessageID != "sent-42@myco.com" {
		t.Errorf("sink got %+v, want the one hard-bounce report", sink.reports)
	}
	if err := RecordIfBounce(context.Background(), inboundFixture(), sink, BounceAuthority{}); err != nil {
		t.Fatalf("RecordIfBounce on ordinary mail: %v", err)
	}
	if len(sink.reports) != 1 {
		t.Error("ordinary mail reached the bounce sink")
	}
}

// A nil sink is a connector wired without bounce recording; the report is
// dropped exactly as before. A sink error propagates — losing a bounce
// silently is the invisibility this path exists to end.
func TestRecordIfBounceNilSinkAndSinkError(t *testing.T) {
	if err := RecordIfBounce(context.Background(), hardBounceFixture(), nil, BounceAuthority{}); err != nil {
		t.Fatalf("nil sink: %v", err)
	}
	refusal := errors.New("comms is unreachable")
	sink := &recordingBounceSink{err: refusal}
	if err := RecordIfBounce(context.Background(), hardBounceFixture(), sink, BounceAuthority{}); !errors.Is(err, refusal) {
		t.Errorf("sink error = %v, want it propagated", err)
	}
}

// bounceFromAnOrdinaryDomainFixture is the same RFC 3464 shape sent by a
// reporter whose From looks like anyone else's — which the RFC permits and real
// systems do, whatever the mailer-daemon convention suggests.
func bounceFromAnOrdinaryDomainFixture() []byte {
	return crlf(
		"From: Delivery Reports <reports@relay.partner.example>",
		"To: me@myco.com",
		"Subject: Delivery Status Notification (Failure)",
		"Message-ID: <report-9@relay.partner.example>",
		"Content-Type: multipart/report; report-type=delivery-status; boundary=\"B9\"",
		"",
		"--B9",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Your message could not be delivered.",
		"--B9",
		"Content-Type: message/delivery-status",
		"",
		"Reporting-MTA: dns; relay.partner.example",
		"",
		"Final-Recipient: rfc822; gone@customer.example",
		"Action: failed",
		"Status: 5.1.1",
		"",
		"--B9",
		"Content-Type: text/rfc822-headers",
		"",
		"From: me@myco.com",
		"To: gone@customer.example",
		"Message-ID: <sent-77@myco.com>",
		"",
		"--B9--",
		"",
	)
}

// A report is read by its SHAPE, not by who signed it. RFC 3464 puts no
// requirement on the From, so a reporter using its own domain was a bounce the
// workspace simply never learned about — the address stayed on the list and the
// next send failed the same way.
func TestParseBounceReadsAReportFromAnOrdinaryDomain(t *testing.T) {
	report, ok := ParseBounce(bounceFromAnOrdinaryDomainFixture(), BounceAuthority{})
	if !ok {
		t.Fatal("a well-formed delivery report was not read as one because of its From — " +
			"the sender convention is not what RFC 3464 defines a report by")
	}
	if report.Recipient != "gone@customer.example" {
		t.Errorf("the report names %q as the failed recipient", report.Recipient)
	}
	if report.Kind != connector.BounceHard {
		t.Errorf("Kind = %q, want hard — 5.1.1 is a permanent refusal", report.Kind)
	}
}

// And it reaches the drop branch, which is the half that carries it to the
// recorder: every connector asks SkipReason first, so a report it does not drop
// is one the bounce path never sees.
func TestADeliveryReportIsDroppedWhoeverSentIt(t *testing.T) {
	msg, err := Parse(bounceFromAnOrdinaryDomainFixture(), "me@myco.com")
	if err != nil {
		t.Fatalf("parsing the report: %v", err)
	}
	reason, drop := msg.SkipReason()
	if !drop {
		t.Fatal("a delivery report from an ordinary domain was captured as correspondence — " +
			"it lands on the timeline as a message from a contact, and never reaches the " +
			"bounce recorder the drop branch feeds")
	}
	if reason != "delivery report" {
		t.Errorf("it was dropped as %q; the shape is what recognised it", reason)
	}
}

// gmailAuthority is what the Gmail connector lets the reader believe.
var gmailAuthority = BounceAuthority{Server: "mx.google.com", ReportingDomains: []string{"googlemail.com"}}

// A report's author is proven only by a server the transport vouches for. The
// author must be the provider's own mail system. Any other author leaves the
// report as a recipient's say-so. So does a transport that names no server, and
// so does a failed DMARC.
func TestParseBounceProvesOnlyAnAuthorWhoCanSpeakForTheFailure(t *testing.T) {
	cases := []struct {
		name      string
		authority BounceAuthority
		results   string
		want      bool
	}{
		{
			"the provider's own mail system", gmailAuthority,
			"Authentication-Results: mx.google.com; dkim=pass header.i=@googlemail.com; dmarc=pass (p=NONE) header.from=googlemail.com", true,
		},
		{
			"the failed address's own domain", gmailAuthority,
			"Authentication-Results: mx.google.com; dmarc=pass header.from=customer.example", false,
		},
		{
			"a domain of anybody else", gmailAuthority,
			"Authentication-Results: mx.google.com; dmarc=pass header.from=attacker.example", false,
		},
		{
			"a failed DMARC for the provider's domain", gmailAuthority,
			"Authentication-Results: mx.google.com; dmarc=fail header.from=googlemail.com", false,
		},
		{
			"a header from another server", gmailAuthority,
			"Authentication-Results: mx.elsewhere.example; dmarc=pass header.from=googlemail.com", false,
		},
		{
			"a transport that vouches for no server",
			BounceAuthority{},
			"Authentication-Results: mx.google.com; dmarc=pass header.from=googlemail.com", false,
		},
		{"no result at all", gmailAuthority, "X-Note: none", false},
	}
	for _, tc := range cases {
		raw := append([]byte(tc.results+"\r\n"), hardBounceFixture()...)
		report, ok := ParseBounce(raw, tc.authority)
		if !ok {
			t.Fatalf("%s: the report was not read", tc.name)
		}
		if report.AuthorProven != tc.want {
			t.Errorf("%s: AuthorProven = %v, want %v", tc.name, report.AuthorProven, tc.want)
		}
	}
}

// The sender chooses the nesting, and each level reads through those above it. A
// report below the bound is therefore not looked for.
func TestParseBounceStopsAtABoundedNesting(t *testing.T) {
	nestedReport := func(levels int) []byte {
		lines := []string{"From: mailer-daemon@mail.example.com", "Content-Type: multipart/report; report-type=delivery-status; boundary=\"B0\"", "", "--B0"}
		for level := 1; level <= levels; level++ {
			lines = append(lines, fmt.Sprintf("Content-Type: multipart/mixed; boundary=\"B%d\"", level), "", fmt.Sprintf("--B%d", level))
		}
		return crlf(append(lines,
			"Content-Type: message/delivery-status", "",
			"Reporting-MTA: dns; mail.example.com", "",
			"Final-Recipient: rfc822; gone@customer.example", "Action: failed", "Status: 5.1.1", "",
			fmt.Sprintf("--B%d", levels),
			"Content-Type: text/rfc822-headers", "", "Message-ID: <sent-42@myco.com>", "",
			fmt.Sprintf("--B%d--", levels), "")...)
	}
	if _, ok := ParseBounce(nestedReport(3), BounceAuthority{}); !ok {
		t.Error("a report a few levels down was not read")
	}
	if _, ok := ParseBounce(nestedReport(maxPartsExamined), BounceAuthority{}); ok {
		t.Error("a report below the bound was read, so nothing bounds the walk")
	}
}

// The returned message names what bounced. When the bound ends the walk before
// it, the envelope's In-Reply-To must not stand in for it.
func TestParseBounceDoesNotGuessTheMessageBehindTheBound(t *testing.T) {
	report := func(fillers int) []byte {
		lines := []string{
			"From: mailer-daemon@mail.example.com", "In-Reply-To: <another-7@myco.com>",
			"Content-Type: multipart/report; report-type=delivery-status; boundary=\"B\"", "",
			"--B", "Content-Type: message/delivery-status", "",
			"Reporting-MTA: dns; mail.example.com", "",
			"Final-Recipient: rfc822; gone@customer.example", "Action: failed", "Status: 5.1.1", "",
		}
		for range fillers {
			lines = append(lines, "--B", "Content-Type: text/plain", "", "x")
		}
		return crlf(append(lines, "--B", "Content-Type: text/rfc822-headers", "",
			"Message-ID: <sent-42@myco.com>", "", "--B--", "")...)
	}
	if got, ok := ParseBounce(report(1), BounceAuthority{}); !ok || got.MessageID != "sent-42@myco.com" {
		t.Errorf("ParseBounce = %+v, %v; want the returned message named", got, ok)
	}
	if got, ok := ParseBounce(report(maxPartsExamined), BounceAuthority{}); ok {
		t.Errorf("a report cut off by the bound was read as a bounce of %q", got.MessageID)
	}
}

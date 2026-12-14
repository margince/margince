// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

var sentOn = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestReturnDateReadsTheDayAnOutOfOfficeSaysTheSenderIsBack(t *testing.T) {
	cases := map[string]struct {
		text string
		want time.Time
	}{
		"english day and month":      {"I am out of the office and back on 5 January 2027.", day(2027, 1, 5)},
		"english month then day":     {"I will be back on January 5th.", day(2027, 1, 5)},
		"german dotted date":         {"Ich bin wieder zurück am 05.01.2027.", day(2027, 1, 5)},
		"german month name":          {"Ab dem 4. Januar bin ich wieder erreichbar.", day(2027, 1, 4)},
		"iso date":                   {"Returning 2027-01-05.", day(2027, 1, 5)},
		"until is the last day away": {"I am away until 18 December.", day(2026, 12, 19)},
		"german bis is the last day": {"Ich bin bis zum 18.12. nicht im Büro.", day(2026, 12, 19)},
		"the later of two dates":     {"Away from 15 December, back on 4 January.", day(2027, 1, 4)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := ReturnDate(c.text, sentOn)
			if !ok || !got.Equal(c.want) {
				t.Fatalf("ReturnDate(%q) = %v, %v, want %v", c.text, got, ok, c.want)
			}
		})
	}
}

func TestReturnDateIgnoresADateThatIsNoReturn(t *testing.T) {
	for name, text := range map[string]string{
		"no cue word":      "Our offices at 5 January Street are closed.",
		"a past day":       "I was back on 1 December 2026.",
		"too far ahead":    "Back on 5 January 2031.",
		"no date at all":   "I am out of the office and will reply soon.",
		"impossible month": "Back on 5.13.2027.",
	} {
		t.Run(name, func(t *testing.T) {
			if got, ok := ReturnDate(text, sentOn); ok {
				t.Fatalf("ReturnDate(%q) = %v, want none", text, got)
			}
		})
	}
}

type autoSink struct {
	bounces []connector.BounceReport
	replies []connector.AutoReplyReport
}

func (s *autoSink) RecordBounce(_ context.Context, r connector.BounceReport) error {
	s.bounces = append(s.bounces, r)
	return nil
}

func (s *autoSink) RecordAutoReply(_ context.Context, r connector.AutoReplyReport) error {
	s.replies = append(s.replies, r)
	return nil
}

func autoReplyMail(headers ...string) []byte {
	lines := append([]string{
		"From: mira@buyer.example", "To: me@myco.com", "Subject: Out of office",
		"Date: Mon, 14 Dec 2026 09:00:00 +0000", "Message-ID: <ooo1@buyer.example>", "Content-Type: text/plain",
		"In-Reply-To: <sent1@myco.com>",
	}, headers...)
	return crlf(append(lines, "", "I am away and back on 4 January 2027.", "")...)
}

func TestAnOutOfOfficeReplyIsReportedWithItsReturnDay(t *testing.T) {
	sink := &autoSink{}
	if err := RecordIfBounce(context.Background(), autoReplyMail("Auto-Submitted: auto-replied"), sink, BounceAuthority{}); err != nil {
		t.Fatal(err)
	}
	if len(sink.bounces) != 0 || len(sink.replies) != 1 {
		t.Fatalf("bounces %d replies %d, want 0 and 1", len(sink.bounces), len(sink.replies))
	}
	if got := sink.replies[0]; got.From != "mira@buyer.example" || !got.ReturnsOn.Equal(day(2027, 1, 4)) ||
		len(got.Answers) != 1 || got.Answers[0] != "sent1@myco.com" {
		t.Fatalf("report = %+v", got)
	}
}

func TestOrdinaryMailAndASinkWithoutAutoRepliesReportNothing(t *testing.T) {
	sink := &autoSink{}
	if err := RecordIfBounce(context.Background(), autoReplyMail(), sink, BounceAuthority{}); err != nil {
		t.Fatal(err)
	}
	if len(sink.replies) != 0 {
		t.Fatalf("a mail with no auto-reply header was reported: %+v", sink.replies)
	}
	var bounceOnly connector.BounceSink = bounceOnlySink{}
	if err := RecordIfBounce(context.Background(), autoReplyMail("Auto-Submitted: auto-replied"), bounceOnly, BounceAuthority{}); err != nil {
		t.Fatal(err)
	}
}

type bounceOnlySink struct{}

func (bounceOnlySink) RecordBounce(context.Context, connector.BounceReport) error { return nil }

func TestAForgedOrUnauthenticatedAutoReplyIsNotReported(t *testing.T) {
	cases := map[string][]byte{
		"answers nothing we sent": crlf(
			"From: mira@buyer.example", "To: me@myco.com", "Subject: Out of office",
			"Date: Mon, 14 Dec 2026 09:00:00 +0000", "Message-ID: <ooo2@buyer.example>", "Content-Type: text/plain",
			"Auto-Submitted: auto-replied", "", "Back on 4 January 2027.", ""),
		"dmarc failed":                    autoReplyMail("Auto-Submitted: auto-replied", "Authentication-Results: mx.myco.com; dmarc=fail header.from=buyer.example"),
		"dmarc passed for another domain": autoReplyMail("Auto-Submitted: auto-replied", "Authentication-Results: mx.myco.com; dmarc=pass header.from=other.example"),
		"too far ahead": crlf(
			"From: mira@buyer.example", "To: me@myco.com", "Subject: Out of office",
			"Date: Mon, 14 Dec 2026 09:00:00 +0000", "Message-ID: <ooo3@buyer.example>", "Content-Type: text/plain",
			"In-Reply-To: <sent1@myco.com>", "Auto-Submitted: auto-replied", "", "Back on 4 March 2027.", ""),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			sink := &autoSink{}
			if err := RecordIfBounce(context.Background(), raw, sink, BounceAuthority{}); err != nil {
				t.Fatal(err)
			}
			if len(sink.replies) != 0 {
				t.Fatalf("%s was reported: %+v", name, sink.replies)
			}
		})
	}
	sink := &autoSink{}
	good := autoReplyMail("Auto-Submitted: auto-replied", "Authentication-Results: mx.myco.com; dmarc=pass header.from=buyer.example")
	if err := RecordIfBounce(context.Background(), good, sink, BounceAuthority{}); err != nil || len(sink.replies) != 1 {
		t.Fatalf("an authenticated reply answering our mail: %v, %d reports", err, len(sink.replies))
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestOnlyDeliveryOrSubmissionDecidesWhenMailArrived(t *testing.T) {
	old, recent := time.Date(2019, 3, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		m    *wmsg
		want time.Time
	}{
		"only a modification time":   {&wmsg{subject: "s", plain: "x", modified: recent}, time.Time{}},
		"delivery wins":              {&wmsg{subject: "s", plain: "x", delivered: old, modified: recent}, old},
		"submission is the evidence": {&wmsg{subject: "s", plain: "x", submitted: old, modified: recent}, old},
	} {
		got, err := walkAll(t, []*wmsg{tc.m}, wopts{}, Limits{})
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %d messages, err %v", name, len(got), err)
		}
		if !got[0].ReceivedAt.Equal(tc.want) {
			t.Errorf("%s: ReceivedAt = %v, want %v", name, got[0].ReceivedAt, tc.want)
		}
	}
	got, _ := walkAll(t, []*wmsg{{subject: "s", plain: "x", modified: recent}}, wopts{}, Limits{})
	if !bytes.Contains(got[0].MIME, []byte("Date: Mon, 05 Jan 2026")) {
		t.Errorf("the modification time may still fill the Date header:\n%s", got[0].MIME)
	}
}

func TestAnEmptyTransportMessageIDGivesWayToTheStoredOne(t *testing.T) {
	m := &wmsg{subject: "s", plain: "x", id: "<pst-id@example.test>", transport: "From: a@example.test\r\nMessage-ID: <>\r\nSubject: s\r\n"}
	got, err := walkOne(t, m, Limits{})
	if err != nil || !bytes.Contains(got, []byte("Message-ID: <pst-id@example.test>")) {
		t.Errorf("err %v, message:\n%s", err, got)
	}
	m.transport = "From: a@example.test\r\nMessage-ID: <kept@example.test>\r\n"
	got, _ = walkOne(t, m, Limits{})
	if !bytes.Contains(got, []byte("Message-ID: <kept@example.test>")) || bytes.Contains(got, []byte("pst-id@")) {
		t.Errorf("a usable transport id must be kept:\n%s", got)
	}
}

func TestAnAttachmentTypeFromItsExtensionHasNoParameters(t *testing.T) {
	got, err := walkOne(t, &wmsg{subject: "s", plain: "x", atts: []watt{{"note.txt", "", 1, []byte("hello")}}}, Limits{})
	if err != nil || !bytes.Contains(got, []byte("Content-Type: text/plain; name=note.txt")) {
		t.Errorf("err %v, message:\n%s", err, got)
	}
	if attachmentType(attachment{name: "blob.zzzunknown"}) != "application/octet-stream" {
		t.Error("an unknown extension keeps the generic type")
	}
}

func TestAHeapAttachmentKeepsItsExactBytes(t *testing.T) {
	got, err := walkOne(t, &wmsg{subject: "s", plain: "x", atts: []watt{{"a.bin", "application/octet-stream", 1, []byte{1, 2, 3, 4, 5}}}}, Limits{})
	if err != nil || !bytes.Contains(got, []byte("AQIDBAU=\r\n")) {
		t.Errorf("err %v, message:\n%s", err, got)
	}
}

// The same attachment is too large for the message whether its bytes sit in
// the heap or in a subnode, and both become a note.
func TestAnOversizedAttachmentBecomesANoteInTheHeapAndInASubnode(t *testing.T) {
	for name, o := range map[string]wopts{"heap": {}, "subnode": {bigValue: 100}} {
		m := &wmsg{subject: "s", plain: "x", atts: []watt{{"big.bin", "application/octet-stream", 1, make([]byte, 1000)}}}
		got, err := walkAll(t, []*wmsg{m}, o, Limits{MaxMessageBytes: 10000})
		if err != nil || len(got) != 1 || !bytes.Contains(got[0].MIME, []byte("attachment not imported: big.bin")) {
			t.Errorf("%s: %d messages, err %v", name, len(got), err)
		}
	}
}

func TestNotesAreChargedTheirWholePart(t *testing.T) {
	if noteSize("") != 0 || noteSize("abc") < 3*3+100 {
		t.Errorf("a note costs its quoted-printable text and part headers: %d, %d", noteSize(""), noteSize("abc"))
	}
	var atts []watt
	for range 10 {
		atts = append(atts, watt{name: strings.Repeat("n", 20), method: 5})
	}
	got, err := walkOne(t, &wmsg{subject: "s", plain: "x", atts: atts}, Limits{MaxMessageBytes: 20000})
	if err != nil || len(got) > 20000 || bytes.Count(got, []byte("attachment not imported")) != 10 {
		t.Errorf("ten notes should fit: len %d, err %v", len(got), err)
	}
}

func TestTheMemoryBudgetCapsASubnodeBody(t *testing.T) {
	_, err := walkOne(t, &wmsg{subject: "s", plain: strings.Repeat("a", 100_000)}, Limits{MaxMessageBytes: 1 << 20, MemoryBudget: 64 << 10})
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("a 200 KB body under a 64 KiB budget: err = %v", err)
	}
}

// The bytes C3 A9 are two characters in Windows-1252 and one in UTF-8. The
// message declares Windows-1252, so that is how they read.
func TestADeclaredCodePageWinsOverUTF8Validity(t *testing.T) {
	if got := bodyOf(t, &wmsg{subject: "s", plain: "\xc3\xa9", latin1: true}, Limits{}); got != "Ã©" {
		t.Errorf("body = %q", got)
	}
	if got := decode8([]byte("é"), 0); got != "é" {
		t.Errorf("with no code page, valid UTF-8 stays UTF-8: %q", got)
	}
}

// A contents table of exactly MaxMessages rows still has index entries above
// its leaves, and those must not count as messages.
func TestATableAtTheMessageLimitIsNotRefusedForItsIndex(t *testing.T) {
	var msgs []*wmsg
	for range 8 {
		msgs = append(msgs, &wmsg{subject: "s", plain: "x"})
	}
	small := wopts{crypt: cryptPermut, pageFan: 3, bthFan: 2, subFan: 2, treeFan: 2, heapPage: 400, bigValue: 200}
	got, err := walkAll(t, msgs, small, Limits{MaxMessages: 8})
	if err != nil || len(got) != 8 {
		t.Errorf("%d messages, err %v", len(got), err)
	}
	if _, err := walkAll(t, msgs, small, Limits{MaxMessages: 7}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("one row over the limit: err = %v", err)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
)

func walkAll(t *testing.T, msgs []*wmsg, o wopts, lim Limits) ([]Message, error) {
	t.Helper()
	top := &wfolder{name: "Top", kids: []*wfolder{{name: "Inbox", msgs: msgs}}}
	data := buildPST(top, o)
	r, err := Open(bytes.NewReader(data), int64(len(data)), lim)
	if err != nil {
		t.Fatal(err)
	}
	var got []Message
	err = r.Walk(context.Background(), nil, func(msg Message) error { got = append(got, msg); return nil })
	return got, err
}

// walkOne walks a folder that holds m and then a sound message. It returns what
// m came out as, and requires that the walk went on to the second message.
func walkOne(t *testing.T, m *wmsg, lim Limits) ([]byte, error) {
	t.Helper()
	got, err := walkAll(t, []*wmsg{m, {subject: "next", plain: "y"}}, wopts{}, lim)
	if err != nil || len(got) != 2 || got[1].Damaged != nil {
		t.Fatalf("the walk must pass both messages: %d messages, err %v", len(got), err)
	}
	return got[0].MIME, got[0].Damaged
}

// bodyOf walks a message with a plain body and no attachments, requires that
// one message came out, and returns its decoded body.
func bodyOf(t *testing.T, m *wmsg, lim Limits) string {
	t.Helper()
	got, err := walkAll(t, []*wmsg{m}, wopts{}, lim)
	if err != nil || len(got) != 1 {
		t.Fatalf("want one message and no error, got %d messages, err %v", len(got), err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(got[0].MIME))
	if err != nil {
		t.Fatalf("reading the message: %v", err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if err != nil {
		t.Fatalf("decoding the body: %v", err)
	}
	return strings.ReplaceAll(string(body), "\r\n", "\n")
}

func TestRecipientAndAttachmentCountsAreCapped(t *testing.T) {
	var rcpts []wrcpt
	for i := 0; i <= maxRecipients; i++ {
		rcpts = append(rcpts, wrcpt{name: "n", smtp: fmt.Sprintf("u%d@example.test", i), kind: 1})
	}
	if _, err := walkOne(t, &wmsg{subject: "many", plain: "x", rcpts: rcpts}, Limits{}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("recipients: err = %v", err)
	}
	var atts []watt
	for i := 0; i <= maxAttachments; i++ {
		atts = append(atts, watt{name: "a", method: 5})
	}
	if _, err := walkOne(t, &wmsg{subject: "many", plain: "x", atts: atts}, Limits{}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("attachments: err = %v", err)
	}
}

func TestSmallFieldsShareOneMessageBudget(t *testing.T) {
	var rcpts []wrcpt
	for i := range 200 {
		rcpts = append(rcpts, wrcpt{name: strings.Repeat("n", 100), smtp: fmt.Sprintf("u%d@example.test", i), kind: 1})
	}
	if _, err := walkOne(t, &wmsg{subject: "s", plain: "x", rcpts: rcpts}, Limits{MaxMessageBytes: 8000}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("recipient names past the budget: err = %v", err)
	}
	var atts []watt
	for range 100 {
		atts = append(atts, watt{name: strings.Repeat("f", 200), method: 5})
	}
	if _, err := walkOne(t, &wmsg{subject: "s", plain: "x", atts: atts}, Limits{MaxMessageBytes: 8000}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("attachment names past the budget: err = %v", err)
	}
}

func TestLatin1BodyIsBoundedByDecodedSize(t *testing.T) {
	const limit = 20000
	big := strings.Repeat("\xe9", 15000) // decodes to 30000 bytes of UTF-8
	if _, err := walkOne(t, &wmsg{subject: "s", plain: big, latin1: true}, Limits{MaxMessageBytes: limit}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversized Latin-1 body: err = %v", err)
	}
	if got := bodyOf(t, &wmsg{subject: "s", plain: strings.Repeat("\xe9", 2000), latin1: true}, Limits{MaxMessageBytes: limit}); got != strings.Repeat("é", 2000) {
		t.Errorf("fitting Latin-1 body came back as %d bytes", len(got))
	}
}

// UTF-16 spends two bytes on each ASCII character. A body that fits the
// message limit once decoded must not be refused for its raw size.
func TestUTF16BodyThatFitsDecodedIsAccepted(t *testing.T) {
	if got := bodyOf(t, &wmsg{subject: "s", plain: strings.Repeat("a", 6000)}, Limits{MaxMessageBytes: 20000}); got != strings.Repeat("a", 6000) {
		t.Errorf("6000-character body under a 20000-byte limit came back as %d bytes", len(got))
	}
}

// The base64 lines add two bytes per 76 characters, which an allowance of
// four thirds alone does not cover. The attachment must become a note and
// not stop the walk with ErrTooLarge.
func TestAttachmentAllowanceCountsMIMEWrapping(t *testing.T) {
	const limit = 1_000_000
	got, err := walkOne(t, &wmsg{subject: "s", plain: "x", atts: []watt{{"big.bin", "application/octet-stream", 1, make([]byte, 740_000)}}}, Limits{MaxMessageBytes: limit})
	if err != nil {
		t.Fatalf("an attachment that does not fit must become a note: %v", err)
	}
	if !bytes.Contains(got, []byte("attachment not imported: big.bin")) || len(got) > limit {
		t.Errorf("want a note and a message within the limit, got %d bytes", len(got))
	}
}

// A caller that wants no more messages must not pay for, or be refused by,
// the one after its last.
func TestWalkFromLimitStopsBeforeDecodingTheNextMessage(t *testing.T) {
	big := &wmsg{subject: "big", plain: strings.Repeat("x", 5000)}
	root := &wfolder{name: "Top", kids: []*wfolder{{name: "Inbox", class: "IPF.Note", msgs: []*wmsg{{subject: "s", plain: "x"}, big}}}}
	r := openFile(t, buildPST(root, wopts{}), Limits{MaxMessageBytes: 2000})
	folders, _ := r.Folders()
	var inbox uint64
	for _, f := range folders {
		if f.Path == "Inbox" {
			inbox = f.ID
		}
	}
	n := 0
	count := func(Message) error { n++; return nil }
	if err := r.WalkFrom(context.Background(), inbox, 0, 1, count); err != nil || n != 1 {
		t.Fatalf("limit 1: %d messages, err %v", n, err)
	}
	var wanted error
	note := func(m Message) error { wanted = m.Damaged; return nil }
	if err := r.WalkFrom(context.Background(), inbox, 1, 1, note); err != nil || !errors.Is(wanted, ErrTooLarge) {
		t.Errorf("the oversized message must come out as failed when it is wanted: %v, err %v", wanted, err)
	}
}

// Each "ESC ( B a" is four raw bytes and one decoded byte, so the raw read must
// allow more than the decoded limit.
func TestEscapeHeavyISO2022TextIsJudgedOnItsDecodedSize(t *testing.T) {
	raw := strings.Repeat("\x1b(Ba", 5000)
	m := &wmsg{subject: "s", plain: raw, cpid: 50220, latin1: true}
	got := bodyOf(t, m, Limits{MaxMessageBytes: 12 << 10})
	if !strings.Contains(got, strings.Repeat("a", 5000)) {
		t.Errorf("body was not decoded: %.40q", got)
	}
}

func TestFolderNamesAndPathsAreBounded(t *testing.T) {
	long := strings.Repeat("n", maxFolderText)
	folders := func(name string, kids int) ([]Folder, error) {
		inner := &wfolder{name: name}
		for range kids {
			inner.kids = append(inner.kids, &wfolder{name: "k"})
		}
		for range 9 {
			inner = &wfolder{name: name, kids: []*wfolder{inner}}
		}
		return openFile(t, buildPST(&wfolder{name: "Top", kids: []*wfolder{inner}}, wopts{}), Limits{}).Folders()
	}
	if got, err := folders(long, 1); err != nil || len(got) != 11 {
		t.Errorf("names at the limit: %d folders, err %v", len(got), err)
	}
	if _, err := folders(long+"n", 0); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a name over the limit: err = %v, want ErrTooLarge", err)
	}
	if _, err := folders(long, maxPathBytes/(10*maxFolderText)+1); !errors.Is(err, ErrTooLarge) {
		t.Errorf("paths over the limit together: err = %v, want ErrTooLarge", err)
	}
}

// Text outside ASCII takes three bytes for one in the built message. The
// attachment that no longer fits beside it becomes a note.
func TestABodyIsChargedAtItsEncodedSize(t *testing.T) {
	const limit = 1_000_000
	m := &wmsg{subject: "s", plain: strings.Repeat("é", 100_000), atts: []watt{{"scan.bin", "application/octet-stream", 1, make([]byte, 500_000)}}}
	got, err := walkOne(t, m, Limits{MaxMessageBytes: limit})
	if err != nil || len(got) > limit || !bytes.Contains(got, []byte("attachment not imported: scan.bin")) {
		t.Errorf("want the text and a note within %d bytes, got %d bytes, err %v", limit, len(got), err)
	}
}

func TestTextSizeCoversTheEncodedPart(t *testing.T) {
	for _, s := range []string{strings.Repeat("a", 5000), strings.Repeat("é", 5000), strings.Repeat("a\n", 5000), strings.Repeat("\r\n", 5000), strings.Repeat("= \t\n", 5000), strings.Repeat("ab=", 5000)} {
		part, err := textEntity("plain", s)
		if err != nil {
			t.Fatal(err)
		}
		if charged := textSize(s); charged < int64(len(part)) || charged > 3*int64(len(part)) {
			t.Errorf("%.6q: charged %d for a part of %d bytes", s, charged, len(part))
		}
	}
}

func TestOversizedStoredHeadersAreReplaced(t *testing.T) {
	stored := func(padding int) *wmsg {
		return &wmsg{
			subject: "s", plain: "x", senderEmail: "ann@example.test", sender: "Ann",
			transport: "From: relay@example.test\r\nX-Pad: " + strings.Repeat("p", padding) + "\r\n\r\n",
		}
	}
	for want, m := range map[string]*wmsg{"From: relay@example.test": stored(1000), "<ann@example.test>": stored(maxHeaderText)} {
		got, err := walkOne(t, m, Limits{})
		if err != nil || !bytes.Contains(got, []byte(want)) || len(got) > 10_000 {
			t.Errorf("want %q in a small message, got %d bytes, err %v", want, len(got), err)
		}
	}
}

func TestAnOversizedAttachmentTypeIsNotParsed(t *testing.T) {
	for want, ctype := range map[string]string{
		"Content-Type: text/csv; name=a.bin":                 "text/csv; charset=utf-8",
		"Content-Type: application/octet-stream; name=a.bin": "text/csv" + strings.Repeat(";a*=x", maxAttachmentText/4),
	} {
		got, err := walkOne(t, &wmsg{subject: "s", plain: "x", atts: []watt{{"a.bin", ctype, 1, []byte("1,2")}}}, Limits{})
		if err != nil || !bytes.Contains(got, []byte(want)) {
			t.Errorf("want %q, err %v, got\n%.600s", want, err, got)
		}
	}
}

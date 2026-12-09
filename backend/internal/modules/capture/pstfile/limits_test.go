// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func walkOne(t *testing.T, m *wmsg, lim Limits) ([]byte, error) {
	t.Helper()
	top := &wfolder{name: "Top", kids: []*wfolder{{name: "Inbox", msgs: []*wmsg{m}}}}
	data := buildPST(top, wopts{})
	r, err := Open(bytes.NewReader(data), int64(len(data)), lim)
	if err != nil {
		t.Fatal(err)
	}
	var got []byte
	err = r.Walk(context.Background(), nil, func(msg Message) error { got = msg.MIME; return nil })
	return got, err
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
	for i := 0; i < 200; i++ {
		rcpts = append(rcpts, wrcpt{name: strings.Repeat("n", 100), smtp: fmt.Sprintf("u%d@example.test", i), kind: 1})
	}
	if _, err := walkOne(t, &wmsg{subject: "s", plain: "x", rcpts: rcpts}, Limits{MaxMessageBytes: 8000}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("recipient names past the budget: err = %v", err)
	}
	var atts []watt
	for i := 0; i < 100; i++ {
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
	got, err := walkOne(t, &wmsg{subject: "s", plain: strings.Repeat("\xe9", 2000), latin1: true}, Limits{MaxMessageBytes: limit})
	if err != nil || len(got) > limit {
		t.Errorf("fitting Latin-1 body: len=%d err=%v", len(got), err)
	}
}

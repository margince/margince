// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"bytes"
	"context"
	"net/mail"
	"os"
	"testing"
)

// TestRealFile reads a real mailbox named by PSTFILE_REAL. The repository
// never carries one, so the test only runs when a maintainer points it at a
// local file.
func TestRealFile(t *testing.T) {
	path := os.Getenv("PSTFILE_REAL")
	if path == "" {
		t.Skip("PSTFILE_REAL is not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Log(err)
		}
	})
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(f, st.Size(), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	folders, err := r.Folders()
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, fo := range folders {
		t.Logf("folder %q: %d messages", fo.Path, fo.Messages)
		want += fo.Messages
	}
	got, withBody, attachments := 0, 0, 0
	err = r.Walk(context.Background(), nil, func(m Message) error {
		msg, err := mail.ReadMessage(bytes.NewReader(m.MIME))
		if err != nil {
			return err
		}
		got++
		if msg.Header.Get("Message-Id") != "" && bytes.Contains(m.MIME, []byte("Content-Type")) {
			withBody++
		}
		if bytes.Contains(m.MIME, []byte("Content-Disposition: attachment")) {
			attachments++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d folders, %d messages, %d with message id and body, %d with attachments", len(folders), got, withBody, attachments)
	if got != want {
		t.Errorf("walked %d messages, folders promise %d", got, want)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"strings"
	"testing"
	"time"
)

func TestHeaderBlockFallsBackToSynthesis(t *testing.T) {
	when := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	cases := map[string]struct {
		stored string
		want   []string
		absent []string
	}{
		"broken date is replaced": {
			"From: a@example.test\r\nDate: sometime in 2001\r\nX-Keep: 1\r\n\r\n",
			[]string{"X-Keep: 1", "Date: Mon, 06 May 2024 07:08:09 +0000"},
			[]string{"2001"},
		},
		"no colon is not a header block": {
			"this is not a header block\r\n",
			[]string{"From: \"Ann\" <ann@example.test>", "Date: Mon, 06 May 2024 07:08:09 +0000"},
			[]string{"not a header"},
		},
		"more fields than a message has": {
			"From: a@example.test\r\n" + strings.Repeat("X-A:\r\n", maxHeaderFields) + "\r\n",
			[]string{"From: \"Ann\" <ann@example.test>"},
			[]string{"X-A"},
		},
		"folded header stays whole": {
			"From: a@example.test\r\nReceived: from x\r\n by y\r\nContent-Type: text/plain\r\n\r\n",
			[]string{"Received: from x\r\n by y"},
			[]string{"Content-Type"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := &parts{headers: c.stored, from: addr{"Ann", "ann@example.test"}, date: when, subject: "s"}
			got := strings.Join(m.headerBlock(), "\n")
			for _, w := range c.want {
				if !strings.Contains(strings.ReplaceAll(got, "\r\n", "\n"), strings.ReplaceAll(w, "\r\n", "\n")) {
					t.Errorf("missing %q in\n%s", w, got)
				}
			}
			for _, a := range c.absent {
				if strings.Contains(got, a) {
					t.Errorf("unexpected %q in\n%s", a, got)
				}
			}
		})
	}
}

func TestMessagesWithoutAnIDGetIDsFromTheirWholeContent(t *testing.T) {
	a := &parts{subject: "s", plain: "same", html: "<p>A</p>"}
	b := &parts{subject: "s", plain: "same", html: "<p>B</p>"}
	if a.ensureMessageID() == b.ensureMessageID() {
		t.Error("two messages that differ only in their HTML must not share an id")
	}
	c := &parts{subject: "s", plain: "same", html: "<p>A</p>"}
	if a.ensureMessageID() != c.ensureMessageID() {
		t.Error("the same content must give the same id")
	}
	// Moving a boundary between two fields must change the hash.
	if (&parts{subject: "ab", plain: "c"}).ensureMessageID() == (&parts{subject: "a", plain: "bc"}).ensureMessageID() {
		t.Error("field boundaries must be part of the hash")
	}
}

func TestLongFoldedHeaderIsJoinedOnce(t *testing.T) {
	raw := "From: a@example.test\r\nReceived: x" + strings.Repeat("\r\n y", 20000) + "\r\n\r\n"
	got, ok := soundHeaders(raw)
	if !ok || len(got) != 2 || strings.Count(got[1].text, "\r\n") != 20000 {
		t.Fatalf("folded header lost lines: ok=%v headers=%d", ok, len(got))
	}
}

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

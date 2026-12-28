// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
)

func TestSentAddressNeedsOneUnambiguousProviderFiledOwner(t *testing.T) {
	const owner = "writer@example.org"
	for _, tc := range []struct {
		from string
		sent bool
		want string
	}{
		{owner, true, owner},
		{owner, false, ""},
		{"alias@example.org", true, "alias@example.org"},
		{owner + ", other@example.org", true, ""},
		{owner + "\r\nFrom: other@example.org", true, ""},
		{owner + "\r\nSender: other@example.org", true, ""},
		{owner + "\r\nResent-From: other@example.org", true, ""},
		{owner + "\r\nList-Id: <team.example.org>", true, ""},
		{owner + "\r\nAuto-Submitted: auto-generated", true, ""},
	} {
		raw := []byte("From: " + tc.from + "\r\nTo: guest@example.net\r\nSubject: Review\r\n\r\nHello")
		msg, err := Parse(raw, owner)
		if err != nil {
			t.Fatal(err)
		}
		fields, ok := msg.AttestSentByOwner(tc.sent).ToRecord("gmail", raw).Fields.(capture.ActivityFields)
		if !ok {
			t.Fatal("missing activity")
		}
		var got string
		if fields.Envelope != nil {
			got = fields.Envelope.AttestedFrom
		}
		if got != tc.want {
			t.Errorf("from %q sent %t: got %q, want %q", tc.from, tc.sent, got, tc.want)
		}
	}
}

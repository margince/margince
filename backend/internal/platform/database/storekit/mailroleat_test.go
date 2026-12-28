// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"testing"
	"time"
)

func TestHistoricalMailRoles(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour)
	label := "former@example.test"
	holder := mailSeatIdentity{seat: "one", label: label, source: provedMailboxSource, provedMailbox: true, mailbox: "box", validFrom: &start}
	sender := MailEnvelope{Seat: "one", Connection: "box", At: now, From: []string{label}, VerifiedSender: true}
	check := func(name, want string, e MailEnvelope, records ...mailSeatIdentity) {
		t.Helper()
		if got := resolveMailRole(records, e); got.Role != want {
			t.Errorf("%s: got %+v want %s", name, got, want)
		}
	}
	check("provider proof at that time", "author", sender, holder)
	other := holder
	other.seat = "two"
	check("two holders", "unknown", sender, holder, other)
	other.validFrom = &now
	previous := sender
	previous.At = start
	previous.Seat = "two"
	check("reassigned after arrival", "unknown", previous, other)
	sender.VerifiedSender = false
	check("forged sender", "unknown", sender, holder)
	sender.From = nil
	sender.Copies = []string{label}
	check("copied", "copy", sender, holder)
	sender.To = sender.Copies
	check("direct", "direct", sender, holder)
	sender.Shared = true
	check("shared", "shared", sender, holder)
	sender.Shared = false
	sender.Connection = "forwarder"
	check("other mailbox", "unknown", sender, holder)
	holder.provedMailbox = false
	holder.source = "discovered"
	check("unverified forwarding", "unknown", sender, holder)
	holder.source = "user"
	check("declared only", "declared", sender, holder)
}

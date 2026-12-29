// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// An unknown target must never reach the database, so a nil transaction suffices.
func TestAnUnscopableTargetIsNeverNamedInTheMorning(t *testing.T) {
	t.Parallel()

	unscopable := notices.Target{Type: "activity", ID: ids.NewV7()}
	// The case only stands for something while the scope really has no answer
	// for this type. If activities become row-scoped, this test has to move to
	// a type that is not, rather than quietly proving the ordinary path twice.
	if auth.RowScoped(unscopable.Type) {
		t.Fatalf("%q is row-scoped now, so this case no longer stands for a type VisibleSubset cannot answer about",
			unscopable.Type)
	}

	nameable, err := nameableTargets(context.Background(), nil, []notices.Notice{{
		ID:      ids.NewV7(),
		Kind:    notices.KindApprovalPending,
		Subject: "A proposal is waiting for your decision",
		Target:  unscopable,
	}})
	if err != nil {
		t.Fatalf("reading what the morning may name: %v", err)
	}
	if nameable[unscopable] {
		t.Error("a target the row scope cannot answer about came back nameable, so the message " +
			"would quote a record nothing had checked the reader may open")
	}
	if len(nameable) != 0 {
		t.Errorf("the answer names %d target(s), and no probe could have run without a transaction: %+v",
			len(nameable), nameable)
	}
}

func TestDigestBookingOpensOnlyTheReadableMeeting(t *testing.T) {
	guest := notices.Target{Type: "contact", ID: ids.NewV7()}
	meeting := notices.Target{Type: "activity", ID: ids.NewV7()}
	for _, destination := range []notices.Target{meeting, {}} {
		line := digestItem{text: "Intro", target: guest, destination: destination, booking: true}
		lines := digestLines{total: 1, quotable: []digestItem{line}}
		for _, lang := range mailcopy.Languages() {
			words := mailcopy.For(string(lang))
			body := digestMail(lines, "https://example.org", words).Text
			if strings.Contains(body, guest.ID.String()) || strings.Contains(body, "/#/book/meeting-"+meeting.ID.String()) != destination.Named() || strings.Contains(body, words.MeetingOpen) != destination.Named() {
				t.Errorf("%s: %s", lang, body)
			}
		}
	}
}

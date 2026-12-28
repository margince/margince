// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package promiseaction

import (
	"slices"
	"testing"
)

func TestPromisePreservesGuestsMissingFromTheSummary(t *testing.T) {
	got := Guests("Send a calendar invite to Riley Reed", "I will invite Riley Reed and Sam Lee to a demo.")
	if !slices.Equal(got, []string{"Riley Reed", "Sam Lee"}) {
		t.Fatal(got)
	}
}

func TestOnlyTheDocumentPromiseAsksForContact(t *testing.T) {
	for summary, want := range map[string]string{"Send the documents": "reach_out", "Raise a request inside another chat": "do", "Pass on good wishes to somebody": "do"} {
		if got := Work(summary); string(*got) != want {
			t.Errorf("%s: %s", summary, *got)
		}
	}
}

func TestInvitesDistinguishAnUnnamedRecipientFromAnUnresolvedName(t *testing.T) {
	for _, body := range []string{"Send a calendar invite", "Send an invitation for Thursday", "Invite the team", "Send an invite for the demo"} {
		if got := Guests(body, ""); got != nil {
			t.Errorf("%q has guests %v", body, got)
		}
	}
	if got := Guests("Send Riley Reed an invite", ""); !slices.Equal(got, []string{"Riley Reed"}) {
		t.Fatal(got)
	}
	if got := Guests("Invite Riley", ""); !slices.Equal(got, []string{""}) {
		t.Fatal("a partial name is not an unnamed invitation")
	}
}

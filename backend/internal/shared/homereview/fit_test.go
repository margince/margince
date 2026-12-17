// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A message filed on two deals keeps, in its one copy, the room of the place
// that allows it most, whichever deal comes first.
func TestAMessageOnTwoDealsKeepsItsWidestRoom(t *testing.T) {
	long := strings.Repeat("The buyer asks for both quotes by Friday. ", 8)
	shared := Entry{Record: "shared-mail", Head: "RECEIVED 2026-06-16, email by Ana", Text: long}
	rows := []Fact{
		{ID: "deal:1", Kind: "deal", Entries: []Entry{{Record: "newer", Head: "SENT", Text: "Hello."}, shared}},
		{ID: "deal:2", Kind: "deal", Entries: []Entry{shared}},
	}
	out := withRoom(rows, room{open: 3000, newest: 300, rest: 60})
	if kept := utf8.RuneCountInString(out[0].Entries[1].Text); kept <= 60 || out[1].Entries[0].Text != "[text is above]" {
		t.Fatalf("the copy kept %d runes, want the newest room of the second deal", kept)
	}
}

func TestAnUnassignedEnquiryOwedAReplyOutlastsQuietWork(t *testing.T) {
	owed := Fact{ID: "lead", Kind: leadKind, Owner: UnassignedOwner, Due: "2026-06-17T12:00:00+02:00", BuyerEvidence: []string{"Can you send a price?"}}
	for _, quiet := range []Fact{
		{ID: "sent", Kind: sentKind, Owner: "me"},
		{ID: "colleague", Kind: dealKind, Owner: "colleague 0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00"},
		{ID: "unasked", Kind: leadKind, Owner: UnassignedOwner},
	} {
		if calmRank(owed, false) >= calmRank(quiet, false) {
			t.Errorf("an unassigned enquiry owed a reply is cut no later than %s", quiet.ID)
		}
	}
}

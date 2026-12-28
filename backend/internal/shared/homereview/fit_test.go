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
	out := withRoom(rows, room{open: 3000, newest: 300, rest: 60}, besideWork(rows))
	if kept := utf8.RuneCountInString(out[0].Entries[1].Text); kept <= 60 || out[1].Entries[0].Text != "[text is above]" {
		t.Fatalf("the copy kept %d runes, want the newest room of the second deal", kept)
	}
}

func TestOldLeadNotesLeaveRoomForOtherLeadsAndOpenMail(t *testing.T) {
	t.Parallel()
	note := strings.Repeat("Background. ", 150)
	past := Fact{ID: "lead:old", Kind: leadKind, HistoryOnly: true, Entries: []Entry{{Text: note, Keep: true}}}
	open := Fact{ID: "lead:live", Kind: leadKind, Entries: []Entry{{Text: note, Open: true}}}
	rows := []Fact{past, open}
	out := withRoom(rows, rooms[0], besideWork(rows))
	if len(out[0].Entries[0].Text) >= len(note) || out[1].Entries[0].Text != note || past.Entries[0].Text != note {
		t.Fatal("only the prompt copy of the old note should be shortened")
	}
}

func TestArchiveLeavesLiveRequestsAndRelatedWorkIntact(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("Negotiation notes. ", 55) + "Can you send the offer?"
	shared := Fact{ID: "shared", Kind: dealKind, ReaderRole: "account_owner", Entries: []Entry{
		{Text: long, Keep: true, Archived: true}, {Text: long, Archived: true}, {Text: long, Archived: true, Open: true},
	}}
	linked := shared
	linked.ID = "linked"
	if light := withRoom([]Fact{shared}, rooms[0], nil); light[0].Entries[1].Text != long {
		t.Fatal("shortened a message that fits")
	}
	out := withRoom([]Fact{shared, linked}, rooms[1], map[string]bool{"linked": true})
	if out[0].Entries[0].Text != long || out[0].Entries[2].Text != long || out[1].Entries[1].Text != long {
		t.Fatal("only the unrelated old entry should shrink")
	}
	own := shared
	own.ReaderRole = "deal_owner"
	mine := withRoom([]Fact{own}, rooms[1], nil)
	if team, personal := len(out[0].Entries[1].Text), len(mine[0].Entries[1].Text); team == 0 || team >= personal || personal >= len(long) {
		t.Fatalf("old background on team and personal deals kept %d and %d bytes", team, personal)
	}
}

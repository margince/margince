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

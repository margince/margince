// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"slices"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// EvidenceLimit is the most fact text one review sends, in bytes. The rest of a
// turn's limit holds the goal and a retry. A record read with no room left is
// answered as omitted, because a missing deal costs more than a missing detail.
const EvidenceLimit = 78 << 10

// room is how many runes one entry's text keeps: a mail still to answer, the
// newest entries, then the rest.
type room struct{ open, newest, rest int }

// rooms go from a light day to a full one. Older entries shrink first, because
// the state of a deal stands in its newest ones. A request can stand in the
// middle of a mail still to answer, so that one shrinks last. The newest entries
// keep 400 runes: below that a message lost too many of the facts a review needs.
var rooms = []room{
	{3000, 800, 800}, {3000, 800, 400}, {3000, 800, 250}, {2000, 600, 200}, {1500, 500, 150}, {1000, 400, 120}, {800, 400, 80},
}

// newestKept is how far down a history received words and notes count as new.
const newestKept = 3

// fit shortens the history until the evidence fits, then drops the calmest
// facts, so a full day is reviewed in part instead of refused whole. An
// obligation is never dropped.
func (r *Review) fit(rows []Fact) []Fact {
	for _, space := range rooms {
		if sized := withRoom(rows, space); evidenceBytes(sized) <= EvidenceLimit {
			return sized
		}
	}
	kept := slices.Clone(rows)
	for {
		// Cut again after each drop: a dropped fact may have held the text
		// another copy pointed to.
		sized := withRoom(kept, rooms[len(rooms)-1])
		at := calmest(kept)
		if at < 0 || evidenceBytes(sized) <= EvidenceLimit {
			return sized
		}
		r.drop(kept[at].ID)
		kept = slices.Delete(kept, at, at+1)
	}
}

func evidenceBytes(rows []Fact) int {
	size := 0
	for _, f := range rows {
		size += factBytes(f)
	}
	return size
}

// factBytes is a fact's share of the evidence: its text, plus the keys around it
// and the short labels its record ids are sent as.
func factBytes(f Fact) int {
	size := 160 + jsonLen(f.Kind) + jsonLen(f.Summary) + jsonLen(f.Owner) + jsonLen(f.Recipient) + jsonLen(f.Due) + jsonLen(f.WaitingUntil)
	if f.AsksNothing {
		size += len(`,"asks_nothing":true`)
	}
	for _, words := range f.BuyerEvidence {
		size += jsonLen(words) + 3
	}
	for _, e := range f.Entries {
		size += 45 + jsonLen(e.Head) + jsonLen(e.Text)
	}
	return size
}

// jsonLen is how many bytes encoding/json writes for s, quotes left out. A
// quote or line break takes two, and an HTML character or other control six.
func jsonLen(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r == '"' || r == '\\' || r == '\n' || r == '\r' || r == '\t':
			n += 2
		case r < 0x20 || r == '<' || r == '>' || r == '&' || r == '\u2028' || r == '\u2029' || r == utf8.RuneError:
			n += 6
		default:
			n += utf8.RuneLen(r)
		}
	}
	return n
}

// withRoom cuts each entry's text to space and gives a message its text once:
// in its own fact, or else where it first stands.
func withRoom(rows []Fact, space room) []Fact {
	own, shown := map[string]bool{}, map[string]bool{}
	for _, f := range rows {
		for _, e := range f.Entries {
			own[e.Record] = own[e.Record] || (e.Record != "" && e.Record == f.Record)
		}
	}
	out := slices.Clone(rows)
	for i := range out {
		out[i].Entries = slices.Clone(out[i].Entries)
		for j := range out[i].Entries {
			e := &out[i].Entries[j]
			limit := space.rest
			switch {
			case e.Open:
				limit = space.open
			case e.Keep && j < newestKept, j == 0 && out[i].Kind != leadKind:
				limit = space.newest
			}
			e.Keep, e.Open = false, false
			switch {
			case own[e.Record] && e.Record != out[i].Record:
				e.Text = "[text is in its own fact]"
				continue
			case e.Record != "" && shown[e.Record]:
				e.Text = "[text is above]"
			case e.Text != "":
				e.Text = textcut.HeadTail(e.Text, limit)
			}
			shown[e.Record] = true
		}
	}
	return out
}

// calmest is the fact a full day gives up first. That is work a colleague
// holds, then a quiet lead, then a sent follow-up, then the reader's own quiet
// work, the latest listed first. A lead with a date waits for us, so it is not
// quiet. It answers -1 when only obligations are left.
func calmest(rows []Fact) int {
	at, rank := -1, 0
	for i, f := range slices.Backward(rows) {
		if n := calmRank(f); n > rank {
			at, rank = i, n
		}
	}
	return at
}

func calmRank(f Fact) int {
	switch {
	case f.Obligation:
		return 0
	case f.Owner != "me":
		return 4
	case f.Kind == leadKind && f.Due == "":
		return 3
	case f.Kind == sentKind:
		return 2
	}
	return 1
}

// drop leaves a fact out of this review and says the review is partial.
func (r *Review) drop(id string) {
	r.input.Partial = true
	delete(r.leadEvidence, id)
	r.input.Facts = slices.DeleteFunc(r.input.Facts, func(f Fact) bool { return f.ID == id })
}

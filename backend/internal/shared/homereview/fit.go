// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"slices"

	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// EvidenceLimit is the most fact text one review sends, in bytes. The rest of a
// turn's limit holds the goal and room for the record reads.
const EvidenceLimit = 64 << 10

// room is how many runes one entry's text keeps: what others wrote and the
// notes, then the rest.
type room struct{ kept, rest int }

// rooms go from a light day to a full one. Our own words shrink first, because
// the request and the decision stand in what others wrote. Below 400 runes a
// message lost too many of the facts a review needs.
var rooms = []room{{800, 800}, {800, 400}, {600, 400}, {400, 400}, {400, 300}}

// fit shortens the history until the evidence fits, then drops the calmest
// facts, so a full day is reviewed in part instead of refused whole. An
// obligation is never dropped.
func (r *Review) fit(rows []Fact) []Fact {
	var sized []Fact
	size := 0
	for _, space := range rooms {
		sized, size = withRoom(rows, space), 0
		for _, f := range sized {
			size += factBytes(f)
		}
		if size <= EvidenceLimit {
			return sized
		}
	}
	kept := slices.Clone(rows)
	for size > EvidenceLimit {
		at := calmest(sized)
		if at < 0 {
			break
		}
		size -= factBytes(sized[at])
		r.drop(sized[at].ID)
		sized = slices.Delete(sized, at, at+1)
		kept = slices.Delete(kept, at, at+1)
	}
	// Cut again from the kept facts: a dropped fact may have held the text a
	// later copy pointed back to.
	return withRoom(kept, rooms[len(rooms)-1])
}

// factBytes is a fact's share of the evidence: its text plus the keys around it.
func factBytes(f Fact) int {
	size := 160 + len(f.ID) + len(f.Kind) + len(f.Record) + len(f.Summary) + len(f.Owner) + len(f.Recipient) +
		len(f.SourceActivity) + len(f.Thread) + len(f.Due) + len(f.WaitingUntil)
	for _, words := range f.BuyerEvidence {
		size += len(words) + 3
	}
	for _, e := range f.Entries {
		size += 40 + len(e.Record) + len(e.Head) + len(e.Text)
	}
	return size
}

// withRoom cuts each entry's text to space and gives a message filed on two
// records its text once.
func withRoom(rows []Fact, space room) []Fact {
	shown := map[string]bool{}
	out := slices.Clone(rows)
	for i := range out {
		out[i].Entries = slices.Clone(out[i].Entries)
		for j := range out[i].Entries {
			e := &out[i].Entries[j]
			limit := space.rest
			if e.Keep {
				limit = space.kept
			}
			e.Keep = false
			switch {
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
// holds, then a lead, then a sent follow-up, then the reader's own quiet work,
// the latest listed first. It answers -1 when only obligations are left.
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
	case f.Kind == leadKind:
		return 3
	case f.Kind == "sent":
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

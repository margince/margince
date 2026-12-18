// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// EvidenceLimit is the most fact text one review sends, in bytes. The rest of a
// turn's limit holds the goal and a retry. A record read with no room left is
// answered as omitted, because a missing deal costs more than a missing detail.
const EvidenceLimit = 76 << 10

// room is how many runes one entry's text keeps: what may hold work for the
// reader, the newest entries, then the rest.
type room struct{ open, newest, rest int }

// rooms go from a light day to a full one. Older entries shrink first, because
// the state of a deal stands in its newest ones. A mail still to answer and a
// recap keep their text: the request can stand anywhere in it.
var rooms = []room{
	{3000, 3000, 3000}, {3000, 1600, 1600}, {3000, 800, 800}, {3000, 800, 400}, {3000, 600, 250}, {3000, 400, 120}, {3000, 400, 80}, {3000, 300, 60},
}

// lastRooms are for a day of long open mails, once nothing calm is left to drop.
var lastRooms = []room{{2000, 300, 60}, {1000, 240, 60}, {400, 120, 60}}

// termsRunes is what a recent entry of ours keeps beside an obligation: it may
// hold the offer or the promise that work is about.
const termsRunes = 240

// newestKept is how far down a history received words and notes count as new.
const newestKept = 3

func (r *Review) selectFacts(in Input, now time.Time) ([]Fact, error) {
	rows := make([]Fact, 0, len(in.Facts))
	prior := in.leadAdvice(now)
	briefs := r.priorBriefs()
	var shared map[string]bool
	if r.dealEvidence != nil {
		shared = sharedSources(in.Facts)
	}
	r.input.Facts = make([]Fact, 0, len(in.Facts))
	leadSlots := 24
	for _, f := range in.Facts {
		if _, ok := r.facts[f.ID]; ok || f.ID == "" {
			return nil, errors.New("each source needs its own identifier")
		}
		if err := f.checkDates(); err != nil {
			return nil, err
		}
		r.facts[f.ID] = f
		if f.Kind == dealKind && r.reuseDeal(f, briefs, shared) || f.Kind == leadKind && r.reuseLead(f, prior) {
			r.input.Facts = append(r.input.Facts, f)
			continue
		}
		if f.Kind == leadKind {
			// Keep real obligations and dated leads visible even during a large
			// import, as fit does.
			if !f.Obligation && f.Due == "" {
				if leadSlots == 0 {
					r.input.Partial = true
					delete(r.leadEvidence, f.ID)
					continue
				}
				leadSlots--
			}
		}
		r.input.Facts = append(r.input.Facts, f)
		rows = append(rows, f)
	}
	return rows, nil
}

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
		if evidenceBytes(sized) <= EvidenceLimit {
			return sized
		}
		if at < 0 {
			return tightest(kept)
		}
		r.drop(kept[at].ID)
		kept = slices.Delete(kept, at, at+1)
	}
}

func tightest(rows []Fact) []Fact {
	var sized []Fact
	for _, space := range lastRooms {
		if sized = withRoom(rows, space); evidenceBytes(sized) <= EvidenceLimit {
			break
		}
	}
	return sized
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
	own, shown, beside := map[string]bool{}, map[string]bool{}, besideWork(rows)
	widest := map[string]int{}
	for _, f := range rows {
		for j, e := range f.Entries {
			own[e.Record] = own[e.Record] || (e.Record != "" && e.Record == f.Record)
			widest[e.Record] = max(widest[e.Record], entryRoom(f, j, space, beside))
		}
	}
	out := slices.Clone(rows)
	for i := range out {
		out[i].Entries = slices.Clone(out[i].Entries)
		for j := range out[i].Entries {
			e := &out[i].Entries[j]
			limit := entryRoom(out[i], j, space, beside)
			if e.Record != "" {
				// The one copy kept gets the room of its widest place.
				limit = widest[e.Record]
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

// entryRoom is how much text the entry at j of f may keep.
func entryRoom(f Fact, j int, space room, beside map[string]bool) int {
	e := f.Entries[j]
	switch {
	case e.Open:
		return space.open
	case e.Keep && j < newestKept, j == 0 && f.Kind != leadKind:
		return space.newest
	case beside[f.ID] && j < newestKept:
		return max(space.rest, termsRunes)
	}
	return space.rest
}

// besideWork names the facts that share a record or thread with an obligation.
// Without them the reader is told to do work whose terms nobody can see.
func besideWork(rows []Fact) map[string]bool {
	work := map[string]bool{}
	for _, f := range rows {
		if !f.Obligation {
			continue
		}
		work[f.Record], work[f.Thread] = true, true
		for _, e := range f.Entries {
			work[e.Record] = true
		}
	}
	delete(work, "")
	beside := map[string]bool{}
	for _, f := range rows {
		beside[f.ID] = work[f.Record] || work[f.Thread] ||
			slices.ContainsFunc(f.Entries, func(e Entry) bool { return work[e.Record] })
	}
	return beside
}

// calmest is the fact a full day gives up first. That is work a colleague
// holds, then a quiet lead, then a sent follow-up, then the reader's own quiet
// work, the latest listed first. A lead with a date waits for us, and one who
// wrote to us may, so neither is quiet. What belongs to an obligation goes after
// all of these. It answers -1 when only obligations are left.
func calmest(rows []Fact) int {
	at, rank, beside := -1, 0, besideWork(rows)
	for i, f := range slices.Backward(rows) {
		if n := calmRank(f, beside[f.ID]); n > rank {
			at, rank = i, n
		}
	}
	return at
}

func calmRank(f Fact, beside bool) int {
	switch {
	case f.Obligation:
		return 0
	case beside:
		return 1
	case f.Owner != "me":
		return 5
	case f.Kind == leadKind && f.Due == "" && len(f.BuyerEvidence) == 0:
		return 4
	case f.Kind == sentKind:
		return 3
	}
	return 2
}

// drop leaves a fact out of this review and says the review is partial.
func (r *Review) drop(id string) {
	r.input.Partial = true
	delete(r.leadEvidence, id)
	r.input.Facts = slices.DeleteFunc(r.input.Facts, func(f Fact) bool { return f.ID == id })
}

func (f Fact) checkDates() error {
	if f.WaitingUntil != "" {
		if _, err := time.Parse(time.DateOnly, f.WaitingUntil); err != nil {
			return errors.New("invalid pause date")
		}
	}
	if f.Due != "" {
		if _, err := time.Parse(time.RFC3339, f.Due); err != nil {
			if _, dateErr := time.Parse(time.DateOnly, f.Due); dateErr != nil {
				return errors.New("invalid obligation deadline")
			}
		}
	}
	return nil
}

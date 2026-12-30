// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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

// Retain ordering only. Prior prose can describe sources the reader lost.
func (r *Review) previous() []string {
	p := r.input.Prior
	if p == nil || p.Reader != r.input.Reader || p.Day != r.input.Day || p.Partial {
		return nil
	}
	var order []string
	for _, d := range p.Decisions {
		if ref, ok := r.ids.RefOf(d.ID); ok {
			order = append(order, ref)
		}
	}
	return order
}

func (r *Review) priorAdvice() map[string]*Decision {
	if !r.input.priorEligible(r.now) {
		return nil
	}
	p := r.input.Prior
	prior := make(map[string]*Decision, len(p.Decisions))
	for i, d := range p.Decisions {
		if !d.PriorityOnly {
			prior[d.ID] = &p.Decisions[i]
		}
	}
	return prior
}

// A deal brief can depend on the entire prompt. Leads have individual proofs.
func (r *Review) reuse(f Fact, d *Decision) bool {
	if f.Kind == leadKind {
		return r.reuseLead(f, d)
	}
	if d == nil || !r.reusableBrief(f, *d) {
		return false
	}
	r.reused = append(r.reused, *d)
	return true
}

func (r *Review) selectFacts(in Input) ([]Fact, error) {
	r.dependencies = in.linkedEvidence()
	r.dealEvidence = in.dealProofs(r.dependencies)
	prior := r.priorAdvice()
	r.input.Facts = slices.Clone(in.Facts)
	r.reused = make([]Decision, 0, min(len(prior), len(in.Facts)))
	var quiet []string
	for _, f := range in.Facts {
		if _, ok := r.facts[f.ID]; ok || f.ID == "" {
			return nil, errors.New("each source needs its own identifier")
		}
		if err := f.checkDates(); err != nil {
			return nil, err
		}
		r.facts[f.ID] = f
		if r.reuse(f, prior[f.ID]) {
			continue
		}
		if f.Kind == leadKind && !f.Obligation && f.Due == "" {
			quiet = append(quiet, f.ID)
		}
	}
	if r.historyOnlyUpdate(prior, quiet) {
		r.fillingHistory = true
		r.reused = in.Prior.Decisions
		r.dealEvidence = nil
	}
	reused := make(map[string]bool, len(r.reused))
	for _, d := range r.reused {
		reused[d.ID] = true
	}
	r.limitLeads(quiet)
	// Only materialise the admitted prompt, even when every prior fact changed.
	rows := make([]Fact, 0, len(r.input.Facts)-len(r.reused))
	for _, f := range r.input.Facts {
		if !reused[f.ID] {
			rows = append(rows, f)
		}
	}
	return rows, nil
}

// An unchanged day can finish an import without re-ranking work. Only past
// notes may remain: they cannot create priorities or change another decision.
func (r *Review) historyOnlyUpdate(prior map[string]*Decision, quiet []string) bool {
	in, p := r.input, r.input.Prior
	if in.Partial || p == nil || !p.Partial || len(p.Unassessed) > 0 || !p.Next.After(r.now) || !in.CanDisplay(r.now, nil) {
		return false
	}
	if len(quiet) == 0 || len(prior)+len(quiet) != len(in.Facts) {
		return false
	}
	for _, id := range quiet {
		if !r.facts[id].HistoryOnly || prior[id] != nil {
			return false
		}
	}
	for _, d := range p.Decisions {
		if _, ok := r.facts[d.ID]; !ok || d.Action == unknownAction {
			return false
		}
	}
	return len(prior) == len(p.Decisions)
}

// Keep priority and incoming order for most slots. Rotate four slots through
// the full stable roster so edits and reuse cannot keep resetting the queue.
func (r *Review) limitLeads(quiet []string) {
	const batch = 24
	// Let short histories share a review with live work. The evidence fitter
	// sheds old notes first if they would crowd out a buyer's request.
	if len(quiet) <= batch {
		return
	}
	r.input.Partial = true
	pending := make(map[string]bool, len(quiet))
	for _, id := range quiet {
		pending[id] = true
	}
	left := batch
	take := func(id string) {
		if left > 0 && pending[id] {
			delete(pending, id)
			left--
		}
	}
	current := 0
	for _, id := range quiet {
		if !r.facts[id].HistoryOnly {
			current++
		}
	}
	reserved := 0
	if p := r.input.Prior; r.input.priorEligible(r.now) {
		for _, d := range p.Decisions {
			if d.priority() {
				take(d.ID)
			}
		}
		if p.Partial {
			reserved = batch - min(current, batch-4)
			r.leadOffset = max(0, p.LeadOffset)
		}
	}
	for _, id := range quiet {
		if left <= reserved {
			break
		}
		if !r.facts[id].HistoryOnly {
			take(id)
		}
	}
	for _, id := range quiet {
		if left <= reserved {
			break
		}
		take(id)
	}
	if left > 0 {
		r.rotateLeads(pending, left)
	}
	for id := range pending {
		delete(r.leadEvidence, id)
	}
	r.input.Facts = slices.DeleteFunc(r.input.Facts, func(f Fact) bool { return pending[f.ID] })
}

func (r *Review) rotateLeads(pending map[string]bool, slots int) {
	roster := slices.Sorted(maps.Keys(r.leadEvidence))
	for range roster {
		i := r.leadOffset % len(roster)
		r.leadOffset = i + 1
		if id := roster[i]; pending[id] {
			delete(pending, id)
			slots--
			if slots == 0 {
				return
			}
		}
	}
}

// Budget six bytes per alias without issuing labels for dropped records.
func (f Fact) labelSavings() int {
	saved := max(0, len(f.ID)-6)
	for _, doc := range f.Documents {
		saved += len(doc.Version.String()) - 6 + max(0, len(doc.Replaces)-6)
	}
	for _, id := range f.sources() {
		if _, err := ids.Parse(id); err == nil {
			saved += len(id) - 6
		}
	}
	return saved
}

// Cut again after a drop so another copy gets the text of a dropped message.
func (r *Review) fit(rows []Fact) ([]Fact, error) {
	for i, row := range rows {
		rows[i].Documents = row.ShownDocuments()
		rows[i].DocumentsOmitted = row.DocumentsOmitted || len(rows[i].Documents) < len(row.Documents)
	}
	limit := EvidenceLimit
	// Bound the link index before allocating labels. A fact label is no
	// longer than the six bytes already allowed for its record alias.
	index := linkedWork(rows)
	limit -= len(`"LinkedWork":{},`)
	for _, links := range index {
		limit -= 12 + 9*len(links)
	}
	for _, f := range rows {
		limit += f.labelSavings()
	}
	beside := besideWork(rows)
	var sized []Fact
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	for i, space := range slices.Concat(rooms, lastRooms) {
		for {
			sized = withRoom(rows, space, beside)
			body.Reset()
			if err := encoder.Encode(sized); err != nil || body.Len() <= limit {
				return sized, err
			}
			at := calmest(rows, beside)
			if at < 0 {
				break
			}
			dropHistory := i == 2 && rows[at].HistoryOnly && len(rows) > 1
			if i != len(rooms)-1 && !dropHistory {
				break
			}
			limit -= rows[at].labelSavings()
			r.drop(rows[at].ID)
			rows = slices.Delete(rows, at, at+1)
		}
	}
	return sized, nil
}

// withRoom cuts each entry's text to space and gives a message its text once:
// in its own fact, or else where it first stands.
func withRoom(rows []Fact, space room, beside map[string]bool) []Fact {
	own, shown := map[string]bool{}, map[string]bool{}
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
	case f.HistoryOnly:
		return min(space.rest, 320)
	case e.Keep && j < newestKept:
		return space.newest
	case e.Archived && space != rooms[0] && !beside[f.ID] && !f.Obligation && f.Due == "" && f.ReaderRole != "" && f.WaitingUntil == "":
		if f.ReaderRole == "account_owner" {
			if j == 0 {
				return min(space.newest, 360)
			}
			return min(space.rest, 120)
		}
		if j < newestKept {
			return min(space.newest, 800)
		}
		return min(space.rest, termsRunes)
	case j == 0 && f.Kind != leadKind:
		return space.newest
	case beside[f.ID] && j < newestKept:
		return max(space.rest, termsRunes)
	}
	return space.rest
}

func (f Fact) sources() []string {
	keys := []string{f.Record, f.Thread, f.SourceActivity}
	for _, e := range f.Entries {
		keys = append(keys, e.Record)
	}
	return keys
}

// Preserve terms behind obligations even if the task only links the message.
func besideWork(rows []Fact) map[string]bool {
	work := map[string]bool{}
	for _, f := range rows {
		if f.Obligation {
			for _, id := range f.sources() {
				work[id] = true
			}
		}
	}
	delete(work, "")
	beside := map[string]bool{}
	for _, f := range rows {
		beside[f.ID] = slices.ContainsFunc(f.sources(), func(id string) bool { return work[id] })
	}
	return beside
}

// calmest is the fact a full day gives up first. That is work a colleague
// holds, then a quiet lead, then a sent follow-up, then the reader's own quiet
// work, the latest listed first. A lead with a date waits for us, and one who
// wrote to us may, so neither is quiet. What belongs to an obligation goes after
// all of these. It answers -1 when only obligations are left.
func calmest(rows []Fact, beside map[string]bool) int {
	at, rank := -1, 0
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
	case f.HistoryOnly:
		return 6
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

// Tell the reviewer where a record's work appears, without deciding whether
// the same buyer is asking for two different things. Only use admitted labels.
func linkedWork(rows []Fact) map[string][]string {
	byRecord := map[string][]string{}
	for _, f := range rows {
		if f.Kind == dealKind || f.Kind == leadKind {
			continue
		}
		for _, key := range []string{f.Record, f.SourceActivity} {
			if key != "" {
				byRecord[key] = append(byRecord[key], f.ID)
			}
		}
	}
	links := map[string][]string{}
	for _, f := range rows {
		if f.Kind != dealKind && f.Kind != leadKind {
			continue
		}
		for _, key := range f.sources() {
			for _, id := range byRecord[key] {
				if !slices.Contains(links[f.ID], id) {
					links[f.ID] = append(links[f.ID], id)
				}
			}
		}
	}
	return links
}

// ShownDocuments selects what one review can cite from a long document history.
func (f Fact) ShownDocuments() []DealDocument {
	const documentsPerDeal = 8
	if len(f.Documents) <= documentsPerDeal {
		return f.Documents
	}
	return currentDocuments(f.Documents, documentsPerDeal)
}

// Keep the reader's newest-first order within each group. A signed predecessor
// must not crowd out an unsigned replacement.
func currentDocuments(documents []DealDocument, limit int) []DealDocument {
	superseded := make(map[string]bool)
	for _, doc := range documents {
		if doc.Replaces != "" {
			superseded[doc.Replaces] = true
		}
	}
	kept := make([]DealDocument, 0, limit)
	for _, old := range []bool{false, true} {
		for _, signed := range []bool{false, true} {
			for _, doc := range documents {
				if superseded[doc.Version.String()] == old && (doc.SignedOn != "") == signed {
					kept = append(kept, doc)
					if len(kept) == limit {
						return kept
					}
				}
			}
		}
	}
	return kept
}

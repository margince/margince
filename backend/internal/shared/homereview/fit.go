// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import "slices"

// EvidenceLimit is the most fact text one review sends, in bytes. The rest of a
// turn's limit holds the goal and room for the record reads.
const EvidenceLimit = 64 << 10

// fit drops the calmest facts until the evidence fits, so a full day is
// reviewed in part instead of refused whole. An obligation is never dropped.
func (r *Review) fit(rows []Fact) []Fact {
	size := 0
	for _, f := range rows {
		size += factBytes(f)
	}
	for size > EvidenceLimit {
		at := calmest(rows)
		if at < 0 {
			break
		}
		size -= factBytes(rows[at])
		r.drop(rows[at].ID)
		rows = slices.Delete(rows, at, at+1)
	}
	return rows
}

// factBytes is a fact's share of the evidence: its text plus the keys around it.
func factBytes(f Fact) int {
	size := 160 + len(f.ID) + len(f.Kind) + len(f.Record) + len(f.Summary) + len(f.Owner) + len(f.Recipient) +
		len(f.SourceActivity) + len(f.Thread) + len(f.Due) + len(f.WaitingUntil)
	for _, words := range f.BuyerEvidence {
		size += len(words) + 3
	}
	return size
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

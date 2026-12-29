// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package partslim

import "bytes"

const (
	// probeLen is how much of the wanted bytes is looked for first.
	probeLen = 60
	// searchFactor is how many times the text's length one search may compare.
	// Matches cost once the text at most, so the rest is for near matches.
	searchFactor = 4
)

// occurrences returns where wanted stands in text, without overlaps, up to the
// first `most` of them.
//
// bytes.Index compares again at every near match. settled is false when those
// cost more than the bound, and then nothing is known about wanted.
func occurrences(text, wanted []byte, most int) (found []int, settled bool) {
	if len(wanted) == 0 {
		return nil, true
	}
	probe := wanted[:min(probeLen, len(wanted))]
	left := searchFactor * len(text)
	for from := 0; len(found) < most && len(text)-from >= len(wanted); {
		hit := bytes.Index(text[from:len(text)-len(wanted)+len(probe)], probe)
		if hit < 0 {
			return found, true
		}
		at := from + hit
		same, cost := equalWithin(text[at:at+len(wanted)], wanted, left)
		left -= cost
		if left <= 0 {
			return nil, false
		}
		from = at + 1
		if same {
			found = append(found, at)
			from = at + len(wanted)
		}
	}
	return found, true
}

// equalWithin compares two slices of one length and says how many bytes that
// took. It stops once the cost passes limit. Each step doubles, so an early
// difference costs little and a long match takes few steps.
func equalWithin(a, b []byte, limit int) (same bool, cost int) {
	for cost < len(a) && cost <= limit {
		start, end := cost, min(2*cost+probeLen, len(a))
		cost = end
		if !bytes.Equal(a[start:end], b[start:end]) {
			return false, cost
		}
	}
	return cost <= limit, cost
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/promptref"
)

// dayLabels names a review's facts, records or threads, giving each the label
// an earlier review the same day gave it. A new one takes the number after the
// highest kept label. Only what this request showed resolves back, so a reply
// cannot cite a fact it never saw.
type dayLabels struct {
	refs  *promptref.Refs
	shown map[string]bool
}

// gapID holds a kept number no fact shows today. No record id starts with NUL.
func gapID(n int) string { return "\x00" + strconv.Itoa(n) }

func keepLabels(prefix string, kept map[string]string) *dayLabels {
	byNumber := map[int]string{}
	for id, ref := range kept {
		n, err := strconv.Atoi(strings.TrimPrefix(ref, prefix))
		if strings.HasPrefix(ref, prefix) && err == nil && n > 0 && (byNumber[n] == "" || id < byNumber[n]) {
			byNumber[n] = id
		}
	}
	l := &dayLabels{refs: promptref.New(prefix), shown: map[string]bool{}}
	numbers := slices.Sorted(maps.Keys(byNumber))
	for n := 1; len(numbers) > 0 && n <= numbers[len(numbers)-1]; n++ {
		if id, ok := byNumber[n]; ok {
			l.refs.For(id)
		} else {
			l.refs.For(gapID(n))
		}
	}
	return l
}

// For names id in this request.
func (l *dayLabels) For(id string) string {
	l.shown[id] = true
	return l.refs.For(id)
}

// mintIn names every record id text carries, in the order text shows them.
func (l *dayLabels) mintIn(text string) {
	for _, table := range promptref.Mint(text, nil, map[string]string{"": "x"}) {
		for _, ref := range table.All() {
			if id, ok := table.ID(ref); ok {
				l.For(id)
			}
		}
	}
}

// ID resolves a label this request showed.
func (l *dayLabels) ID(ref string) (string, bool) {
	id, ok := l.refs.ID(ref)
	return id, ok && l.shown[id]
}

// RefOf is the label of an id this request showed.
func (l *dayLabels) RefOf(id string) (string, bool) {
	ref, ok := l.refs.RefOf(id)
	return ref, ok && l.shown[id]
}

// kept maps the day's ids to their labels, for the next review to keep.
func (l *dayLabels) kept() map[string]string {
	out := map[string]string{}
	for _, ref := range l.refs.All() {
		if id, ok := l.refs.ID(ref); ok && !strings.HasPrefix(id, "\x00") {
			out[id] = ref
		}
	}
	return out
}

// Reuse today's labels for this reader. Restart numbering daily to keep them short.
func (in Input) keptLabels() Labels {
	if p := in.Prior; p != nil && p.Reader == in.Reader && p.Day == in.Day {
		return p.Labels
	}
	if len(in.verifiedLeadReads) > 0 {
		return Labels{Records: in.Prior.Labels.Records}
	}
	return Labels{}
}

// AdmitReplay can verify a retained record outside the new prompt only while
// the current portfolio still names it. New model requests cannot do this.
func (r *Review) AdmitReplay(ref string) bool {
	if _, ok := r.Record(ref); ok {
		return true
	}
	if r.records == nil || r.input.Prior == nil {
		return false
	}
	id, ok := r.records.refs.ID(ref)
	if !ok || r.input.Prior.Labels.Records[id] != ref {
		return false
	}
	for _, fact := range r.facts {
		if fact.Record == id || slices.ContainsFunc(fact.Entries, func(e Entry) bool { return e.Record == id }) {
			r.records.For(id)
			return true
		}
	}
	return false
}

// Documents cannot be opened or cited as activity records.
func documentLabels(rows []Fact) *promptref.Refs {
	versions := promptref.New("d")
	for _, row := range rows {
		for _, doc := range row.Documents {
			versions.For(doc.Version.String())
			if doc.Replaces != "" {
				versions.For(doc.Replaces)
			}
		}
	}
	return versions
}

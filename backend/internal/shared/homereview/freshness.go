// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"time"
)

func (r *Review) withinAdviceAge(d Decision) bool {
	day, err := time.Parse(time.DateOnly, d.JudgedDay)
	return err == nil && d.JudgedDay <= r.input.Day && r.input.Day < day.AddDate(0, 0, 7).Format(time.DateOnly)
}

func (d Decision) relative() bool {
	return relativeTime.MatchString(d.Why + " " + d.Happened + " " + d.NextStep)
}

// Bind each shared source to its complete neighbourhood. Hashing a group
// once bounds the work even when many leads name one contact.
func (in Input) linkedEvidence() map[string][]string {
	bySource := map[string][]string{}
	keys := map[string][]string{}
	for _, f := range in.Facts {
		refs := slices.Clone(in.Dependencies[f.ID])
		slices.Sort(refs)
		digest := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%#v/%q/%q", f, refs, in.QuietDeals[f.ID])))
		for _, key := range append(f.sources(), refs...) {
			if key != "" {
				keys[f.ID] = append(keys[f.ID], key)
				bySource[key] = append(bySource[key], digest)
			}
		}
	}
	groups := map[string]string{}
	for key, group := range bySource {
		slices.Sort(group)
		groups[key] = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q", key, slices.Compact(group))))
	}
	out := map[string][]string{}
	for id, sources := range keys {
		for _, key := range sources {
			out[id] = append(out[id], groups[key])
		}
		slices.Sort(out[id])
	}
	return out
}

// The prompt can show a shared message once, even after the deal that
// cites it. A shortened copy cannot stand in for the full message.
func (r *Review) checkDealEvidence(rows []Fact) {
	if len(r.dealEvidence) == 0 {
		return
	}
	type message struct{ record, text string }
	shown := map[message]bool{}
	for _, row := range rows {
		for _, entry := range row.Entries {
			if entry.Record != "" {
				shown[message{entry.Record, entry.Text}] = true
			}
		}
	}
	for _, row := range rows {
		full := r.facts[row.ID]
		if len(row.Entries) != len(full.Entries) || len(row.Documents) != len(full.Documents) {
			delete(r.dealEvidence, row.ID)
			continue
		}
		for i, entry := range full.Entries {
			if entry.Text != row.Entries[i].Text && !shown[message{entry.Record, entry.Text}] {
				delete(r.dealEvidence, row.ID)
			}
		}
	}
}

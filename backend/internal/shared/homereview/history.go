// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

// Position is the one-based decision index within its own revision. No
// record reference survives a change of access or links two readers.
type priorityMark struct {
	Position int    `json:"position"`
	State    string `json:"state"`
	First    bool   `json:"first,omitempty"`
}

// PriorityHistory goes into the existing publication audit. An omitted
// record may have left the reader's scope. Omission never proves completion.
func (out Result) PriorityHistory(prior *Result) map[string]any {
	states := make(map[string]Decision, len(out.Decisions))
	var ranked, removed []priorityMark
	for i, d := range out.Decisions {
		states[d.ID] = d
		if d.priority() {
			ranked = append(ranked, priorityMark{i + 1, d.Action, d.ID == out.First})
		}
	}
	for _, id := range out.Unassessed {
		states[id] = Decision{Action: "unassessed"}
	}
	if prior != nil && prior.Reader == out.Reader && prior.Revision != out.Revision {
		for i, d := range prior.Decisions {
			if !d.priority() || states[d.ID].priority() {
				continue
			}
			state := states[d.ID].Action
			if state == "" {
				state = "outside_review"
			}
			removed = append(removed, priorityMark{i + 1, state, false})
		}
	}
	return map[string]any{"priorities": ranked, "retired": removed}
}

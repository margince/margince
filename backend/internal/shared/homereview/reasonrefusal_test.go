// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"strings"
	"testing"
)

// The refusal goes back to the writer as its only correction hint, so it names
// the fault the reason has.
func TestARefusedReasonNamesItsOwnFault(t *testing.T) {
	t.Parallel()
	const record = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00"
	task := Fact{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the confirmation", Record: record}
	for why, want := range map[string]string{
		"":    "give a reason",
		"   ": "give a reason",
		"Send the confirmation for " + record + ".": "without identifiers",
	} {
		_, err := taskReview(t, Input{Facts: []Fact{task}}).Accept(taskAnswer(why))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("why %q: got %v, want a refusal saying %q", why, err, want)
		}
		if strings.TrimSpace(why) == "" && err != nil && strings.Contains(err.Error(), "identifiers") {
			t.Errorf("an empty reason is refused as one holding identifiers: %v", err)
		}
	}
}

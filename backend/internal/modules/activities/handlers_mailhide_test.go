// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import "testing"

func TestMailPageNamesTheNextKeyOnlyWhenFull(t *testing.T) {
	threads := []MailThread{{ThreadKey: "a"}, {ThreadKey: "b", Protected: true, ProtectedReason: MailProtectedFiled}}
	full := mailPage(threads, "d", 2)
	if full.NextAfter == nil || *full.NextAfter != "b" {
		t.Errorf("full page next = %v, want b", full.NextAfter)
	}
	if mailPage(threads, "d", 3).NextAfter != nil {
		t.Error("a short page names a next key")
	}
	if full.Threads[1].ProtectedReason == nil || !full.Threads[1].Protected {
		t.Error("the protection of a thread was dropped")
	}
}

func TestMailHideOutcomeAnswersNoNullSkippedList(t *testing.T) {
	out := mailHideOutcomeContract(MailHideOutcome{Changed: []MailThread{{ThreadKey: "a"}}})
	if out.Skipped == nil || len(out.Changed) != 1 {
		t.Errorf("outcome = %+v", out)
	}
}

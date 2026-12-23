// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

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

func TestListGateAddsHiddenMailOnlyWhenAsked(t *testing.T) {
	ctx := teamScopedCtx()
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	if got, err := orHiddenMail(ctx, ListActivitiesInput{}, "gate", arg); err != nil || got != "gate" {
		t.Fatalf("a plain list changed its gate: %q, %v", got, err)
	}
	got, err := orHiddenMail(ctx, ListActivitiesInput{IncludeHidden: true}, "gate", arg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"(gate OR (", "a.hidden_at IS NOT NULL", "a.hidden_by = $", "capture_import"} {
		if !strings.Contains(got, want) {
			t.Errorf("hidden arm lacks %q: %s", want, got)
		}
	}
	if _, err := orHiddenMail(context.Background(), ListActivitiesInput{IncludeHidden: true}, "gate", arg); err == nil {
		t.Error("a caller with no seat was served hidden mail")
	}
}

func TestHiddenMailIsAskedByAHumanOnly(t *testing.T) {
	yes, no := true, false
	if !hiddenMailAsked(teamScopedCtx(), &yes) {
		t.Error("a human's request was ignored")
	}
	if hiddenMailAsked(teamScopedCtx(), &no) || hiddenMailAsked(teamScopedCtx(), nil) {
		t.Error("hidden mail was asked for without a request")
	}
	agent := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalAgent})
	if hiddenMailAsked(agent, &yes) || hiddenMailAsked(context.Background(), &yes) {
		t.Error("a caller that is not a human was served hidden mail")
	}
}

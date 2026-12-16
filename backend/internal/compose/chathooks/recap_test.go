// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chathooks

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
	"github.com/margince/margince/backend/internal/compose/chatsync"
	"github.com/margince/margince/backend/pkg/extension"
)

type (
	factsHook = func(context.Context, extension.RecapView, extension.RecapFacts) (extension.RecapFacts, error)
	noteHook  = func(context.Context, extension.RecapView, extension.RecapNote) (extension.RecapNote, error)
)

func recapUnit(name string, in factsHook, out noteHook) extension.Extension {
	return extension.Extension{Name: extension.Name(name), ChatHooks: extension.ChatHooks{RecapInput: in, RecapOutput: out, Reasons: []string{"declared"}}}
}

func addFacts(reason string, lines ...string) factsHook {
	return func(context.Context, extension.RecapView, extension.RecapFacts) (extension.RecapFacts, error) {
		return extension.RecapFacts{Add: lines, Reason: reason}, nil
	}
}

func retitle(title, reason string) noteHook {
	return func(_ context.Context, _ extension.RecapView, n extension.RecapNote) (extension.RecapNote, error) {
		n.Title, n.Reason = title, reason
		return n, nil
	}
}

var subject = chatsync.RecapSubject{Provider: "slack", Channel: "deals", Record: "deal Acme"}

func TestARecapFactIsAddedUnderADeclaredReason(t *testing.T) {
	got := NewRecap(serve(recapUnit("a", addFacts("declared", "Renewal due in May"), nil))).Facts(context.Background(), subject)
	if !slices.Equal(got, []string{"Renewal due in May"}) {
		t.Fatalf("facts = %v", got)
	}
}

func TestRecapFactsOutsideTheBoundsOrReasonsAreIgnored(t *testing.T) {
	tooMany := slices.Repeat([]string{"x"}, extension.RecapFactLines+1)
	for name, hook := range map[string]factsHook{
		"undeclared": addFacts("made_up", "x"),
		"too many":   addFacts("declared", tooMany...),
		"too long":   addFacts("declared", strings.Repeat("x", extension.RecapFactCharacters+1)),
		"blank":      addFacts("declared", "  "),
		"no lines":   addFacts("declared"),
	} {
		if got := NewRecap(serve(recapUnit("a", hook, nil))).Facts(context.Background(), subject); len(got) != 0 {
			t.Errorf("%s: facts = %v", name, got)
		}
	}
}

func TestAFailingRecapFactHookEndsTheChainAndKeepsEarlierFacts(t *testing.T) {
	fail := func(context.Context, extension.RecapView, extension.RecapFacts) (extension.RecapFacts, error) {
		return extension.RecapFacts{}, errors.New("boom")
	}
	hooks := NewRecap(serve(recapUnit("a", addFacts("declared", "first"), nil), recapUnit("b", fail, nil), recapUnit("c", addFacts("declared", "third"), nil)))
	if got := hooks.Facts(context.Background(), subject); !slices.Equal(got, []string{"first"}) {
		t.Fatalf("facts = %v", got)
	}
}

func TestARecapNoteIsReplacedUnderADeclaredReason(t *testing.T) {
	reply := chatsummary.Reply{Relevant: true, Title: "Old", Summary: "S", Decisions: []string{"d"}}
	got := NewRecap(serve(recapUnit("a", nil, retitle("New", "declared")))).Note(context.Background(), subject, reply)
	if got.Title != "New" || got.Summary != "S" || !slices.Equal(got.Decisions, []string{"d"}) {
		t.Fatalf("reply = %+v", got)
	}
}

func TestARecapNoteOutsideTheBoundsOrReasonsIsKept(t *testing.T) {
	reply := chatsummary.Reply{Relevant: true, Title: "Old", Summary: "S"}
	blankSummary := func(_ context.Context, _ extension.RecapView, n extension.RecapNote) (extension.RecapNote, error) {
		n.Summary, n.Reason = " ", "declared"
		return n, nil
	}
	longList := func(_ context.Context, _ extension.RecapView, n extension.RecapNote) (extension.RecapNote, error) {
		n.Decisions, n.Reason = slices.Repeat([]string{"x"}, extension.RecapListItems+1), "declared"
		return n, nil
	}
	longItem := func(_ context.Context, _ extension.RecapView, n extension.RecapNote) (extension.RecapNote, error) {
		n.OpenQuestions, n.Reason = []string{strings.Repeat("x", extension.RecapItemCharacters+1)}, "declared"
		return n, nil
	}
	for name, hook := range map[string]noteHook{
		"undeclared":    retitle("New", "made_up"),
		"long title":    retitle(strings.Repeat("x", extension.RecapTitleCharacters+1), "declared"),
		"blank title":   retitle(" ", "declared"),
		"blank summary": blankSummary,
		"long list":     longList,
		"long item":     longItem,
	} {
		if got := NewRecap(serve(recapUnit("a", nil, hook))).Note(context.Background(), subject, reply); got.Title != "Old" || got.Summary != "S" || len(got.Decisions) != 0 || len(got.OpenQuestions) != 0 {
			t.Errorf("%s: reply = %+v", name, got)
		}
	}
}

func TestAnUnchangedOrFailingRecapNoteDecidesNothing(t *testing.T) {
	keep := func(_ context.Context, _ extension.RecapView, n extension.RecapNote) (extension.RecapNote, error) {
		return n, nil
	}
	fail := func(context.Context, extension.RecapView, extension.RecapNote) (extension.RecapNote, error) {
		return extension.RecapNote{}, errors.New("boom")
	}
	reply := chatsummary.Reply{Relevant: true, Title: "Old", Summary: "S"}
	for name, hook := range map[string]noteHook{"keep": keep, "fail": fail} {
		if got := NewRecap(serve(recapUnit("a", nil, hook))).Note(context.Background(), subject, reply); got.Title != "Old" {
			t.Errorf("%s: reply = %+v", name, got)
		}
	}
}

func TestRecapHooksRunInUnitNameOrder(t *testing.T) {
	reply := chatsummary.Reply{Relevant: true, Title: "Old", Summary: "S"}
	got := NewRecap(serve(recapUnit("b", nil, retitle("From b", "declared")), recapUnit("a", nil, retitle("From a", "declared")))).Note(context.Background(), subject, reply)
	if got.Title != "From b" {
		t.Fatalf("title = %q, want the later unit's answer last", got.Title)
	}
}

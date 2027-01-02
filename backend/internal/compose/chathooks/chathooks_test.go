// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chathooks

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/pkg/extension"
)

type chatHook = func(context.Context, extension.ChatView, extension.ChatCounterparty) (extension.ChatCounterparty, error)

func unit(hook chatHook) extension.Extension {
	return extension.Extension{Name: "u", ChatHooks: extension.ChatHooks{Counterparty: hook, Reasons: []string{"declared"}}}
}

func serve(units ...extension.Extension) func() []extension.Extension {
	return func() []extension.Extension { return units }
}

func linkOnly(reason string) chatHook {
	return func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		w.LinkOnly, w.Reason = true, reason
		return w, nil
	}
}

func TestNoHookIsInactive(t *testing.T) {
	if New(serve(extension.Extension{Name: "u"})).Active() {
		t.Fatal("a unit without a chat hook must leave the hook inactive")
	}
}

func TestADeclaredReasonNarrowsTheCounterparty(t *testing.T) {
	out, changes := New(serve(unit(linkOnly("declared")))).Counterparty(context.Background(), capture.ChatView{Sender: "Ann"}, capture.ChatCounterparty{DisplayName: "Ann"})
	if !out.LinkOnly || out.DisplayName != "Ann" || len(changes) != 1 || changes[0].Result != capture.HookChanged || !changes[0].Declared {
		t.Fatalf("out = %+v, changes = %+v", out, changes)
	}
}

func TestAnUndeclaredOrMissingReasonIsIgnored(t *testing.T) {
	for _, reason := range []string{"", "made_up"} {
		out, changes := New(serve(unit(linkOnly(reason)))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{})
		if out.LinkOnly || len(changes) != 1 || changes[0].Result != capture.HookIgnored {
			t.Errorf("reason %q: out = %+v, changes = %+v", reason, out, changes)
		}
	}
}

func TestAFailingOrSlowHookDecidesNothing(t *testing.T) {
	failing := func(context.Context, extension.ChatView, extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		return extension.ChatCounterparty{}, errors.New("boom")
	}
	panicking := func(context.Context, extension.ChatView, extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		panic("boom")
	}
	slow := func(ctx context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		<-ctx.Done()
		w.LinkOnly, w.Reason = true, "declared"
		return w, nil
	}
	for name, hook := range map[string]chatHook{"error": failing, "panic": panicking, "slow": slow} {
		out, changes := New(serve(unit(hook))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{DisplayName: "Ann"})
		if out.LinkOnly || out.DisplayName != "Ann" || len(changes) != 1 || changes[0].Result != capture.HookFailed {
			t.Errorf("%s: out = %+v, changes = %+v", name, out, changes)
		}
	}
}

func TestChatHooksValidateRequiresAReason(t *testing.T) {
	if err := (extension.ChatHooks{Counterparty: linkOnly("x")}).Validate(); err == nil {
		t.Fatal("a hook with no declared reason must fail")
	}
	if err := (extension.ChatHooks{Reasons: []string{"Bad Key"}}).Validate(); err == nil {
		t.Fatal("a reason outside the key grammar must fail")
	}
}

func TestAHookThatRenamesTheContactIsAccepted(t *testing.T) {
	rename := func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		w.DisplayName, w.Reason = "Ann Berg", "declared"
		return w, nil
	}
	out, changes := New(serve(unit(rename))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{DisplayName: "Ann"})
	if out.DisplayName != "Ann Berg" || len(changes) != 1 || changes[0].Result != capture.HookChanged {
		t.Fatalf("out = %+v, changes = %+v", out, changes)
	}
}

func TestAnUnchangedAnswerRecordsNoChange(t *testing.T) {
	keep := func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		return w, nil
	}
	out, changes := New(serve(unit(keep))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{DisplayName: "Ann"})
	if out.DisplayName != "Ann" || len(changes) != 0 {
		t.Fatalf("out = %+v, changes = %+v", out, changes)
	}
}

func TestAnActiveHookIsReportedActive(t *testing.T) {
	if !New(serve(unit(linkOnly("declared")))).Active() {
		t.Fatal("a unit with a chat hook must report the hook active")
	}
}

func TestAHoldAnswerWithADeclaredReasonHoldsAndLinksOnly(t *testing.T) {
	hold := func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		w.Hold, w.Reason = true, "declared"
		return w, nil
	}
	out, changes := New(serve(unit(hold))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{DisplayName: "Ann"})
	if !out.Hold || !out.LinkOnly || len(changes) != 1 || changes[0].Result != capture.HookChanged || changes[0].Effect != capture.EffectHeld {
		t.Fatalf("out = %+v, changes = %+v", out, changes)
	}
	out, changes = New(serve(unit(hold))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{Hold: true})
	if !out.Hold || len(changes) != 0 {
		t.Errorf("an already held message records no change: out = %+v, changes = %+v", out, changes)
	}
}

func TestAHoldAnswerWithoutADeclaredReasonIsIgnored(t *testing.T) {
	hold := func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		w.Hold, w.Reason = true, "made_up"
		return w, nil
	}
	out, changes := New(serve(unit(hold))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{})
	if out.Hold || out.LinkOnly || len(changes) != 1 || changes[0].Result != capture.HookIgnored {
		t.Fatalf("out = %+v, changes = %+v", out, changes)
	}
}

func TestLabelsAreAddedWithoutRepeatsUpToTheLimit(t *testing.T) {
	label := func(ids ...string) chatHook {
		return func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
			w.LabelIDs, w.Reason = labelSlots(ids), "declared"
			return w, nil
		}
	}
	first := unit(label("a", "b"))
	first.Name = "one"
	later := unit(label("b", "c", "d", "e", "f", "g"))
	later.Name = "two"
	out, changes := New(serve(first, later)).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{})
	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(out.LabelIDs, want) || len(changes) != 2 || changes[0].Effect != capture.EffectLabeled {
		t.Fatalf("out = %+v, changes = %+v", out, changes)
	}
	if !slices.Equal(changes[0].LabelIDs, []string{"a", "b"}) || !slices.Equal(changes[1].LabelIDs, []string{"c", "d", "e"}) {
		t.Errorf("each change must name only the labels its own unit added: %+v", changes)
	}
}

func TestALabelsOnlyAnswerThatRepeatsTheNameIsNoRename(t *testing.T) {
	label := func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		w.LabelIDs, w.Reason = labelSlots([]string{"a"}), "declared"
		return w, nil
	}
	out, changes := New(serve(unit(label))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{DisplayName: "Ann"})
	if out.DisplayName != "Ann" || len(changes) != 1 || changes[0].Effect != capture.EffectLabeled {
		t.Fatalf("out = %+v, changes = %+v, want the name kept and one labeled change", out, changes)
	}
}

func TestOneLabelInTwoSpellingsIsCreditedToTheFirstUnit(t *testing.T) {
	const id = "0199c0de-aaaa-7bbb-8ccc-ddddeeeeffff"
	label := func(name, spelled string) extension.Extension {
		u := unit(func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
			w.LabelIDs, w.Reason = labelSlots([]string{spelled}), "declared"
			return w, nil
		})
		u.Name = extension.Name(name)
		return u
	}
	out, changes := New(serve(label("one", id), label("two", strings.ToUpper(id)))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{})
	if !slices.Equal(out.LabelIDs, []string{id}) || len(changes) != 1 || changes[0].Unit != "one" {
		t.Fatalf("out = %+v, changes = %+v, want the label once, credited to the first unit", out, changes)
	}
}

func TestLabelsWithoutADeclaredReasonAreIgnored(t *testing.T) {
	hook := func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		w.LabelIDs = labelSlots([]string{"a"})
		return w, nil
	}
	out, changes := New(serve(unit(hook))).Counterparty(context.Background(), capture.ChatView{}, capture.ChatCounterparty{})
	if len(out.LabelIDs) != 0 || len(changes) != 1 || changes[0].Result != capture.HookIgnored {
		t.Fatalf("out = %+v, changes = %+v", out, changes)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chathooks

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/pkg/extension"
)

func birthUnit(hook chatHook) extension.Extension {
	return extension.Extension{Name: "u", ChatHooks: extension.ChatHooks{BirthHold: hook, Reasons: []string{"declared"}}}
}

func answer(edit func(*extension.ChatCounterparty)) chatHook {
	return func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		w.Hold, w.Reason = true, "declared"
		edit(&w)
		return w, nil
	}
}

func TestABirthHoldWithADeclaredReasonHolds(t *testing.T) {
	hooks := New(serve(birthUnit(answer(func(*extension.ChatCounterparty) {}))))
	if !hooks.BirthActive() {
		t.Fatal("a unit with a birth hook must be active")
	}
	hold, changes := hooks.BirthHold(context.Background(), capture.ChatView{Sender: "Ann"})
	if !hold || len(changes) != 1 || changes[0].Result != capture.HookChanged || changes[0].Effect != capture.EffectHeld || !changes[0].Declared {
		t.Fatalf("hold = %v, changes = %+v", hold, changes)
	}
}

func TestABirthHookThatAsksForMoreThanAHoldIsIgnored(t *testing.T) {
	asks := map[string]func(*extension.ChatCounterparty){
		"link only": func(w *extension.ChatCounterparty) { w.LinkOnly = true },
		"rename":    func(w *extension.ChatCounterparty) { w.DisplayName = "Someone else" },
		"label":     func(w *extension.ChatCounterparty) { w.LabelIDs[0] = "00000000-0000-0000-0000-000000000001" },
		"no reason": func(w *extension.ChatCounterparty) { w.Reason = "made_up" },
	}
	for name, edit := range asks {
		hold, changes := New(serve(birthUnit(answer(edit)))).BirthHold(context.Background(), capture.ChatView{Sender: "Ann"})
		if hold || len(changes) != 1 || changes[0].Result != capture.HookIgnored {
			t.Errorf("%s: hold = %v, changes = %+v", name, hold, changes)
		}
	}
}

func TestAnAnswerThatDoesNotHoldDecidesNothing(t *testing.T) {
	hold, changes := New(serve(birthUnit(answer(func(w *extension.ChatCounterparty) { w.Hold = false })))).BirthHold(context.Background(), capture.ChatView{})
	if hold || len(changes) != 0 {
		t.Fatalf("hold = %v, changes = %+v", hold, changes)
	}
}

func TestAFailingOrSlowBirthHookHoldsNothing(t *testing.T) {
	hooks := map[string]chatHook{
		"error": func(context.Context, extension.ChatView, extension.ChatCounterparty) (extension.ChatCounterparty, error) {
			return extension.ChatCounterparty{}, errors.New("boom")
		},
		"panic": func(context.Context, extension.ChatView, extension.ChatCounterparty) (extension.ChatCounterparty, error) {
			panic("boom")
		},
		"slow": func(ctx context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
			<-ctx.Done()
			w.Hold, w.Reason = true, "declared"
			return w, nil
		},
	}
	for name, hook := range hooks {
		hold, changes := New(serve(birthUnit(hook))).BirthHold(context.Background(), capture.ChatView{})
		if hold || len(changes) != 1 || changes[0].Result != capture.HookFailed {
			t.Errorf("%s: hold = %v, changes = %+v", name, hold, changes)
		}
	}
}

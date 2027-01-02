// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension"
)

func chatRequest() EnsureChannelRequest {
	return EnsureChannelRequest{
		Identity:    connector.ChannelIdentity{Provider: "telegram", ChannelUserID: "7"},
		DisplayName: "Ann",
	}
}

func answering(out ChatCounterparty, changes []HookChange, seen *ChatView) ChatHooks {
	return ChatHooks{
		Active: func() bool { return true },
		Counterparty: func(_ context.Context, v ChatView, _ ChatCounterparty) (ChatCounterparty, []HookChange) {
			*seen = v
			return out, changes
		},
	}
}

func adjust(h ChatHooks) EnsureChannelRequest {
	s := (&Sink{}).WithChatHooks(h)
	rec := connector.NormalizedRecord{ThreadKey: "telegram:scope:room"}
	got, _, _ := s.adjustChatCounterparty(context.Background(), rec, ids.NewV7(), chatRequest())
	return got
}

func TestNoActiveChatHookLeavesTheRequestAlone(t *testing.T) {
	var seen ChatView
	for name, h := range map[string]ChatHooks{
		"none":     {},
		"inactive": {Active: func() bool { return false }, Counterparty: answering(ChatCounterparty{}, nil, &seen).Counterparty},
	} {
		if got := adjust(h); !reflect.DeepEqual(got, chatRequest()) {
			t.Errorf("%s: request = %+v", name, got)
		}
	}
}

func TestAChangedAnswerNarrowsTheRequestAndSeesNoTextWithoutFields(t *testing.T) {
	var seen ChatView
	changed := []HookChange{{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged}}
	got := adjust(answering(ChatCounterparty{DisplayName: " Ann B ", LinkOnly: true}, changed, &seen))
	if !got.LinkOnly || got.DisplayName != "Ann B" {
		t.Errorf("request = %+v, want link-only and the trimmed name", got)
	}
	if seen.Provider != "telegram" || seen.Channel != "telegram:scope:room" || seen.Sender != "Ann" || seen.Text != "" {
		t.Errorf("view = %+v", seen)
	}
}

func TestAnEmptyNameKeepsCoresName(t *testing.T) {
	var seen ChatView
	changed := []HookChange{{Unit: "u", Result: HookChanged, Declared: true}}
	if got := adjust(answering(ChatCounterparty{LinkOnly: true}, changed, &seen)); got.DisplayName != "Ann" || !got.LinkOnly {
		t.Errorf("request = %+v", got)
	}
}

func TestIgnoredAndFailedAnswersChangeNothing(t *testing.T) {
	var seen ChatView
	for name, changes := range map[string][]HookChange{
		"ignored": {{Unit: "u", Result: HookIgnored}},
		"failed":  {{Unit: "u", Result: HookFailed}},
		"empty":   nil,
	} {
		if got := adjust(answering(ChatCounterparty{LinkOnly: true, DisplayName: "X"}, changes, &seen)); !reflect.DeepEqual(got, chatRequest()) {
			t.Errorf("%s: request = %+v", name, got)
		}
	}
}

func TestAnAcceptedChangeSurvivesALaterFailure(t *testing.T) {
	var seen ChatView
	changes := []HookChange{{Unit: "a", Result: HookChanged, Declared: true}, {Unit: "b", Result: HookFailed}}
	if got := adjust(answering(ChatCounterparty{LinkOnly: true}, changes, &seen)); !got.LinkOnly {
		t.Errorf("request = %+v, want the earlier unit's link-only kept", got)
	}
}

func TestAConfidentialMarkerKeepsTheTextFromAHook(t *testing.T) {
	rec := connector.NormalizedRecord{Fields: ActivityFields{Subject: "[Vertraulich] terms", Body: "secret"}}
	if got := (&Sink{}).openChatText(context.Background(), rec, ids.NewV7(), connector.ChannelIdentity{}); got != "" {
		t.Errorf("text = %q, want none", got)
	}
}

func TestAHoldAnswerForcesLinkOnlyAndReportsTheHold(t *testing.T) {
	var seen ChatView
	changed := []HookChange{{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged}}
	s := (&Sink{}).WithChatHooks(answering(ChatCounterparty{Hold: true}, changed, &seen))
	got, hold, _ := s.adjustChatCounterparty(context.Background(), connector.NormalizedRecord{}, ids.NewV7(), chatRequest())
	if !hold || !got.LinkOnly {
		t.Errorf("hold = %v, request = %+v, want a held, link-only request", hold, got)
	}
	ignored := []HookChange{{Unit: "u", Result: HookIgnored}}
	s = (&Sink{}).WithChatHooks(answering(ChatCounterparty{Hold: true}, ignored, &seen))
	if _, hold, _ := s.adjustChatCounterparty(context.Background(), connector.NormalizedRecord{}, ids.NewV7(), chatRequest()); hold {
		t.Error("an ignored answer must not hold the message")
	}
}

func TestChatFilingNamesTheSelectedUnitsAnswerAndKeepsOnlyADeclaredReason(t *testing.T) {
	change := func(effect string) HookChange {
		return HookChange{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged, Effect: effect}
	}
	for name, tc := range map[string]struct {
		changes []HookChange
		want    string
		reason  string
	}{
		"rename":    {[]HookChange{change(EffectRenamed)}, EffectRenamed, "vip"},
		"link only": {[]HookChange{change(EffectLinkOnly)}, EffectLinkOnly, "vip"},
		"hold":      {[]HookChange{change(EffectHeld)}, EffectHeld, "vip"},
		"failed":    {[]HookChange{{Unit: "u", Result: HookFailed}, change(EffectHeld)}, string(HookFailed), ""},
		"ignored":   {[]HookChange{{Unit: "u", Reason: "quotes it", Result: HookIgnored}}, string(HookIgnored), ""},
		// A later unit's rename is not credited with an earlier unit's hold.
		"later rename": {[]HookChange{change(EffectHeld), {Unit: "b", Reason: "vip", Declared: true, Result: HookChanged, Effect: EffectRenamed}}, EffectRenamed, "vip"},
	} {
		got := chatFilingOf(tc.changes, chatApplied{named: true, held: true})
		if got == nil || got.Result != tc.want || got.Reason != tc.reason || got.Hook != "counterparty" {
			t.Errorf("%s: filing = %+v, want result %q reason %q", name, got, tc.want, tc.reason)
		}
	}
	if chatFilingOf(nil, chatApplied{}) != nil {
		t.Error("no answer must record no filing")
	}
}

func TestChatFilingShowsARenameOrHoldThatDidNotTakeEffectAsIgnored(t *testing.T) {
	change := func(effect string) []HookChange {
		return []HookChange{{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged, Effect: effect}}
	}
	for name, tc := range map[string]struct {
		effect  string
		applied chatApplied
		want    string
	}{
		"rename kept":    {EffectRenamed, chatApplied{named: true}, EffectRenamed},
		"rename dropped": {EffectRenamed, chatApplied{held: true}, string(HookIgnored)},
		"hold kept":      {EffectHeld, chatApplied{held: true}, EffectHeld},
		"hold dropped":   {EffectHeld, chatApplied{named: true}, string(HookIgnored)},
		"link only":      {EffectLinkOnly, chatApplied{}, EffectLinkOnly},
	} {
		got := chatFilingOf(change(tc.effect), tc.applied)
		if got == nil || got.Result != tc.want || got.Reason != "vip" {
			t.Errorf("%s: filing = %+v, want result %q", name, got, tc.want)
		}
	}
}

func TestHookLabelsAreParsedCappedAndBadIdsDropped(t *testing.T) {
	var seen ChatView
	raw := []string{"not-an-id"}
	for range extension.ChatLabelLimit + 2 {
		raw = append(raw, ids.NewV7().String())
	}
	changed := []HookChange{{Unit: "u", Result: HookChanged, Declared: true}}
	got := adjust(answering(ChatCounterparty{LabelIDs: raw}, changed, &seen))
	if len(got.LabelIDs) != extension.ChatLabelLimit || slices.Contains(idStrings(got.LabelIDs), "not-an-id") {
		t.Errorf("labels = %v, want %d valid ids", got.LabelIDs, extension.ChatLabelLimit)
	}
}

func TestLabelsOfAnIgnoredAnswerAreNotFiled(t *testing.T) {
	var seen ChatView
	changes := []HookChange{{Unit: "u", Result: HookIgnored}}
	if got := adjust(answering(ChatCounterparty{LabelIDs: []string{ids.NewV7().String()}}, changes, &seen)); len(got.LabelIDs) != 0 {
		t.Errorf("labels = %v, want none", got.LabelIDs)
	}
}

func TestALabelsOnlyAnswerIsRecordedOnlyWhenFiled(t *testing.T) {
	label := ids.NewV7()
	changed := []HookChange{{Unit: "u", Reason: "vip", Declared: true, Result: HookChanged, Effect: EffectLabeled, LabelIDs: []string{label.String()}}}
	if got := chatFilingOf(changed, chatApplied{}); got != nil {
		t.Errorf("filing = %+v, want none", got)
	}
	if got := chatFilingOf(changed, chatApplied{labels: []ids.UUID{label}}); got == nil || got.Result != EffectLabeled || got.Reason != "vip" {
		t.Errorf("filing = %+v, want labeled", got)
	}
	failed := slices.Concat(changed, []HookChange{{Unit: "b", Result: HookFailed}})
	if got := chatFilingOf(failed, chatApplied{}); got == nil || got.Result != string(HookFailed) {
		t.Errorf("filing = %+v, want the failure", got)
	}
}

func TestAUnitWhoseLabelWasRefusedIsNotCreditedWithAnotherUnitsLabel(t *testing.T) {
	filed := ids.NewV7()
	labeled := func(unit string, label ids.UUID) HookChange {
		return HookChange{Unit: unit, Reason: "vip", Declared: true, Result: HookChanged, Effect: EffectLabeled, LabelIDs: []string{label.String()}}
	}
	changes := []HookChange{labeled("filed", filed), labeled("refused", ids.NewV7())}
	got := chatFilingOf(changes, chatApplied{labels: []ids.UUID{filed}})
	if got == nil || got.Actor != "filed" || got.Result != EffectLabeled {
		t.Errorf("filing = %+v, want the unit whose label was filed", got)
	}
}

func TestAHeldAnswerFilesNoLabels(t *testing.T) {
	var seen ChatView
	changed := []HookChange{{Unit: "u", Result: HookChanged, Declared: true}}
	got := adjust(answering(ChatCounterparty{Hold: true, LabelIDs: []string{ids.NewV7().String()}}, changed, &seen))
	if len(got.LabelIDs) != 0 || !got.LinkOnly {
		t.Errorf("request = %+v, want a link-only request with no labels", got)
	}
}

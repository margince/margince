// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func keepChat(_ context.Context, _ ChatView, who ChatCounterparty) (ChatCounterparty, error) {
	return who, nil
}

func TestChatHooksValidateRefusesABadReasonList(t *testing.T) {
	tooMany := make([]string, chatReasonLimit+1)
	for i := range tooMany {
		tooMany[i] = "reason_" + strings.Repeat("a", i)
	}
	for name, h := range map[string]ChatHooks{
		"no reason":   {Counterparty: keepChat},
		"too many":    {Counterparty: keepChat, Reasons: tooMany},
		"bad grammar": {Counterparty: keepChat, Reasons: []string{"Not A Key"}},
		"duplicate":   {Counterparty: keepChat, Reasons: []string{"vip", "vip"}},
	} {
		if err := h.Validate(); err == nil {
			t.Errorf("%s: Validate accepted the declaration", name)
		}
	}
}

func TestChatHooksValidateAcceptsADeclaredHookAndAnEmptyOne(t *testing.T) {
	if err := (ChatHooks{Counterparty: keepChat, Reasons: []string{"vip"}}).Validate(); err != nil {
		t.Errorf("a declared hook: %v", err)
	}
	if err := (ChatHooks{}).Validate(); err != nil {
		t.Errorf("no hook: %v", err)
	}
}

func TestChatViewReadsNameTheFourParts(t *testing.T) {
	if got := ChatViewReads(); !slices.Equal(got, []string{"provider", "channel", "sender", "text"}) {
		t.Errorf("reads = %v", got)
	}
}

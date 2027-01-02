// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

type recordingEnsurer struct{ got EnsureChannelRequest }

func (r *recordingEnsurer) EnsureChannelCounterparty(_ context.Context, req EnsureChannelRequest) (EnsureOutcome, error) {
	r.got = req
	return EnsureOutcome{}, nil
}

// A message held at birth from an unknown sender is filed link-only, so it
// creates no contact, and it files no label even when a later hook asks for one.
func TestABirthHeldMessageIsFiledLinkOnlyWithoutLabels(t *testing.T) {
	t.Parallel()
	ensurer := &recordingEnsurer{}
	s := (&Sink{channelEnsurer: ensurer}).WithChatHooks(ChatHooks{
		Active: func() bool { return true },
		Counterparty: func(_ context.Context, _ ChatView, who ChatCounterparty) (ChatCounterparty, []HookChange) {
			who.LabelIDs = []string{ids.NewV7().String()}
			return who, []HookChange{{Unit: "u", Hook: "counterparty", Result: HookChanged, Declared: true}}
		},
	})
	rec := connector.NormalizedRecord{Counterparty: connector.Counterparty{ChannelIdentity: connector.ChannelIdentity{Provider: "telegram", ChannelUserID: "1"}}}
	s.ensureChannelCounterparty(context.Background(), rec, datasource.EntityRef{ID: ids.NewV7()}, counterpartyDecision{channel: true, create: true, linkOnly: true, held: true})
	if !ensurer.got.LinkOnly || len(ensurer.got.LabelIDs) != 0 {
		t.Fatalf("request = %+v, want link-only and no labels", ensurer.got)
	}
}

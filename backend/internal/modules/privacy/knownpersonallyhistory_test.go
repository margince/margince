// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func humanCtx(member ids.UUID) context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: principal.HumanIDPrefix + member.String(), UserID: member,
	})
}

func markRow(setter ids.UUID) recordAuditRow {
	image := map[string]any{storekit.AuditKeyMarkSet: storekit.KnownPersonallyKind, storekit.AuditKeyMemberNote: "we met at university"}
	return recordAuditRow{actorType: "human", actorID: principal.HumanIDPrefix + setter.String(), action: "update", after: image}
}

func TestAColleagueSeesNoMarkReasonInTheHistory(t *testing.T) {
	t.Parallel()
	setter, colleague := ids.NewV7(), ids.NewV7()
	row := markRow(setter)

	own := recordHistoryEntry(ownWordsOnly(humanCtx(setter), row), nil, nil)
	if own.After[storekit.AuditKeyMemberNote] != "we met at university" {
		t.Errorf("the member lost their own reason: %v", own.After)
	}
	other := recordHistoryEntry(ownWordsOnly(humanCtx(colleague), row), nil, nil)
	if _, shown := other.After[storekit.AuditKeyMemberNote]; shown {
		t.Errorf("a colleague sees the reason: %v", other.After)
	}
	if other.After[storekit.AuditKeyMarkSet] != storekit.KnownPersonallyKind {
		t.Error("the fact that a mark was set must stay visible")
	}
	if row.after[storekit.AuditKeyMemberNote] == nil {
		t.Error("the row was changed for the next reader")
	}
}

func TestTheMembersAgentSeesTheirReasonAndAnotherMembersAgentDoesNot(t *testing.T) {
	t.Parallel()
	setter, colleague := ids.NewV7(), ids.NewV7()
	agentFor := func(member ids.UUID) context.Context {
		return principal.WithActor(context.Background(), principal.Principal{
			Type: principal.PrincipalAgent, ID: "agent:a", UserID: member, OnBehalfOf: member, PassportID: ids.NewV7(),
		})
	}
	row := markRow(setter)
	if got := ownWordsOnly(agentFor(setter), row).after; got[storekit.AuditKeyMemberNote] == nil {
		t.Error("the member's own agent lost the reason")
	}
	if got := ownWordsOnly(agentFor(colleague), row).after; got[storekit.AuditKeyMemberNote] != nil {
		t.Error("another member's agent sees the reason")
	}
}

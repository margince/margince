// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTheCardIsWrittenUnderTheLaneRuleEveryReadShares(t *testing.T) {
	user, passport := ids.NewV7(), ids.NewV7()
	enrich := principal.NewScopeSet(principal.ScopeRead, principal.ScopeEnrich)
	read := principal.NewScopeSet(principal.ScopeRead)
	for name, tc := range map[string]struct {
		actor principal.Principal
		want  bool
	}{
		"a user": {principal.Principal{Type: principal.PrincipalHuman, UserID: user}, true},
		"their agent holding enrich": {principal.Principal{
			Type: principal.PrincipalAgent, UserID: user, PassportID: passport, OnBehalfOf: user, Scopes: enrich,
		}, true},
		"their agent without enrich": {principal.Principal{
			Type: principal.PrincipalAgent, UserID: user, PassportID: passport, OnBehalfOf: user, Scopes: read,
		}, false},
		"automatic work holding enrich": {principal.Principal{
			Type: principal.PrincipalAgent, ID: "agent:enrich", UserID: user, Scopes: enrich,
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := mayWriteTheCard(principal.WithActor(context.Background(), tc.actor)); got != tc.want {
				t.Fatalf("mayWriteTheCard = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestReaderWithoutAnIdentityCannotBypassMovePreferences(t *testing.T) {
	for _, actor := range []principal.Principal{
		{Type: principal.PrincipalHuman},
		{Type: principal.PrincipalAgent, PassportID: ids.NewV7(), OnBehalfOf: ids.NewV7()},
	} {
		ctx := principal.WithActor(t.Context(), actor)
		if _, suppressed, err := MovePreferencesTx(ctx, nil, []ids.UUID{ids.NewV7()}); err == nil || !suppressed {
			t.Fatalf("missing user on %s: suppressed %t, err %v", actor.Type, suppressed, err)
		}
	}
}

func TestBackgroundWorkHasNoReaderPreferences(t *testing.T) {
	ctx := principal.SystemActing(t.Context(), "system:deal-standing")
	marks, answered, err := MovePreferencesTx(ctx, nil, []ids.UUID{ids.NewV7()})
	if err != nil || answered || len(marks) > 0 {
		t.Fatalf("system preferences = %v, answered %t, err %v", marks, answered, err)
	}
}

func TestReviewReplacesCommercialMovesAndKeepsConcreteObligations(t *testing.T) {
	for _, c := range []struct {
		action, operand string
		commercial      bool
	}{
		{ActionDraftEmail, "", true},
		{ActionDraftEmail, argActivityID, false},
		{ActionDraftEmail, argRequestActivityID, false},
		{ActionCreateTask, "", true},
		{ActionCreateTask, argRequestActivityID, false},
		{ActionOpenMeetingBrief, argActivityID, false},
		{ActionBringInManager, "", true},
		{ActionOpenTask, argActivityID, false},
		{ActionNone, "", false},
	} {
		args := map[string]any{c.operand: ids.NewV7().String()}
		if CommercialMove(c.action, &args) != c.commercial {
			t.Errorf("action %s with %q: want commercial=%t", c.action, c.operand, c.commercial)
		}
	}
}

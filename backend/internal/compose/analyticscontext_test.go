// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func forecastGrant(grant principal.ObjectGrant) map[string]principal.ObjectGrant {
	return map[string]principal.ObjectGrant{"forecast": grant}
}

func TestMarkAssertableNeedsTheForecastGrants(t *testing.T) {
	cases := []struct {
		name  string
		seat  principal.SeatType
		grant map[string]principal.ObjectGrant
		want  bool
	}{
		{"read and create", principal.SeatFull, forecastGrant(principal.ObjectGrant{Read: true, Create: true}), true},
		{"no forecast read", principal.SeatFull, forecastGrant(principal.ObjectGrant{Create: true}), false},
		{"no forecast create", principal.SeatFull, forecastGrant(principal.ObjectGrant{Read: true}), false},
		{"read seat with both grants", principal.SeatRead, forecastGrant(principal.ObjectGrant{Read: true, Create: true}), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actor := actorWithScope(principal.RowScopeOwn)
			actor.SeatType = tc.seat
			actor.Permissions.Objects = tc.grant
			ctx := principal.WithActor(context.Background(), actor)
			scope := commonapi.AnalyticsScope{
				Kind: commonapi.AnalyticsScopeKindOwner, Id: ptrUUID(actor.UserID),
			}
			markAssertable(ctx, actor, &scope)
			if scope.Assertable == nil || scope.Measurable == nil || *scope.Assertable != tc.want || !*scope.Measurable {
				t.Fatalf("assertable, measurable = %v, %v; want %v, true", scope.Assertable, scope.Measurable, tc.want)
			}
		})
	}
}

func TestMarkAssertableFollowsTheWriteRoutesRule(t *testing.T) {
	self := actorWithScope(principal.RowScopeOwn)
	mine, foreign := self.UserID, ids.NewV7()
	scope := func(kind commonapi.AnalyticsScopeKind, id *ids.UUID) commonapi.AnalyticsScope {
		out := commonapi.AnalyticsScope{Kind: kind}
		if id != nil {
			out.Id = ptrUUID(*id)
		}
		return out
	}
	cases := []struct {
		name  string
		actor principal.Principal
		scope commonapi.AnalyticsScope
		want  bool
	}{
		{"all-scope seat, workspace", actorWithScope(principal.RowScopeAll), scope(commonapi.AnalyticsScopeKindWorkspace, nil), true},
		{"all-scope seat, any team", actorWithScope(principal.RowScopeAll), scope(commonapi.AnalyticsScopeKindTeam, &foreign), true},
		{"team seat, workspace", actorWithScope(principal.RowScopeTeam, mine), scope(commonapi.AnalyticsScopeKindWorkspace, nil), false},
		{"team seat, own team", actorWithScope(principal.RowScopeTeam, mine), scope(commonapi.AnalyticsScopeKindTeam, &mine), true},
		{"team seat, unrelated team", actorWithScope(principal.RowScopeTeam, mine), scope(commonapi.AnalyticsScopeKindTeam, &foreign), false},
		{"team seat, managed teams", actorWithScope(principal.RowScopeTeam, mine), scope(commonapi.AnalyticsScopeKindManagedTeams, nil), false},
		{"own seat, a team", actorWithScope(principal.RowScopeOwn), scope(commonapi.AnalyticsScopeKindTeam, &mine), false},
		{"own seat, themselves", self, scope(commonapi.AnalyticsScopeKindOwner, &mine), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.actor.SeatType = principal.SeatFull
			tc.actor.Permissions.Objects = forecastGrant(principal.ObjectGrant{Read: true, Create: true})
			ctx := principal.WithActor(context.Background(), tc.actor)
			markAssertable(ctx, tc.actor, &tc.scope)
			if measurable := tc.want || tc.scope.Kind == commonapi.AnalyticsScopeKindManagedTeams; tc.scope.Assertable == nil || tc.scope.Measurable == nil || *tc.scope.Assertable != tc.want || *tc.scope.Measurable != measurable {
				t.Fatalf("assertable, measurable = %v, %v; want %v, %v", tc.scope.Assertable, tc.scope.Measurable, tc.want, measurable)
			}
		})
	}
}

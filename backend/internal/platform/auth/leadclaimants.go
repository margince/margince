// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

var memberRoles atomic.Pointer[MemberPrincipals]

// UseMemberRoles binds how a read learns what other members' roles allow. It
// takes no lock, so no write may rest on its answer.
func UseMemberRoles(load MemberPrincipals) { memberRoles.Store(&load) }

// MayClaimLeads says the member's own role lets them take a website lead and
// read the post it came with. A form's team, its notices and the hours of the
// response clock all go by it.
func MayClaimLeads(ctx context.Context, member principal.Principal) bool {
	seat := principal.WithActor(ctx, member)
	return Allows(seat, "lead", principal.ActionUpdate) && Allows(seat, "activity", principal.ActionRead)
}

// LeadClaimants keeps the live members who may claim a lead. Without a loader
// (UseMemberRoles) it keeps them all.
func LeadClaimants(ctx context.Context, tx pgx.Tx, members []ids.UUID) ([]ids.UUID, error) {
	load := memberRoles.Load()
	if load == nil {
		return members, nil
	}
	seats, err := (*load)(ctx, tx, members)
	if err != nil {
		return nil, fmt.Errorf("ask which colleagues may claim a lead: %w", err)
	}
	return slices.DeleteFunc(slices.Clone(members), func(id ids.UUID) bool {
		member, live := seats[id]
		return !live || !MayClaimLeads(ctx, member)
	}), nil
}

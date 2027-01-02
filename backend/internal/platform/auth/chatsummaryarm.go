// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"context"
	"fmt"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// RecapHeldReason is the audience_reason of a recap an extension hook held. The
// note's audience is `selected` with no member, and every gate below refuses it
// to every person, its author and the owner of its record included.
const RecapHeldReason = "recap_held"

// RecapHeldSQL is true for a recap that is held, whoever asks.
func RecapHeldSQL(alias string) string {
	return "(" + alias + ".audience_reason IS NOT DISTINCT FROM '" + RecapHeldReason + "')"
}

// A company link cannot widen a deal or project recap’s audience. Company-only
// recaps use the company grant and row scope instead. OFFSET 0 keeps each link
// test on the recap's own links when links look empty to the planner.
func chatSummaryArm(p principal.Principal, alias string, arg func(any) int) string {
	if p.Type == principal.PrincipalSystem {
		return "TRUE"
	}
	granted := func(table string) bool {
		return (table == tableDeal || table == tableProject) &&
			Check{Object: table, Actions: []principal.Action{principal.ActionRead}}.HeldBy(p)
	}
	return fmt.Sprintf(`(NOT %[5]s AND (%[1]s.kind <> 'note' OR coalesce(%[1]s.source_system, '') <> '%[2]s'
	   OR EXISTS (SELECT 1 FROM activity_link chat_link WHERE chat_link.activity_id = %[1]s.id AND %[3]s OFFSET 0)
       OR (NOT EXISTS (SELECT 1 FROM activity_link origin_link WHERE origin_link.activity_id=%[1]s.id AND origin_link.entity_type IN ('deal','project') OFFSET 0)
           AND EXISTS (SELECT 1 FROM activity_link company_link WHERE company_link.activity_id=%[1]s.id AND %[4]s OFFSET 0))))`,
		alias, provenance.ChatSummarySource, linkTargetVisible(p, "chat_link", arg, granted),
		linkTargetVisible(p, "company_link", arg, func(table string) bool {
			return table == tableCompany && Check{Object: tableCompany, Actions: []principal.Action{principal.ActionRead}}.HeldBy(p)
		}), RecapHeldSQL(alias))
}

// ActivityChatSummaryArm is chatSummaryArm for the caller, for a reader that
// composes the audience arm without the discover gate, such as the audit trail.
func ActivityChatSummaryArm(ctx context.Context, alias string, arg func(any) int) (string, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return "", err
	}
	return chatSummaryArm(p, alias, arg), nil
}

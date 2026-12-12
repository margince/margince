// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailresend

import (
	"context"
	"fmt"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const ineligibleSQL = "FALSE"

// HandSent admits the human author of a live mail whose waiting copy was stopped.
// Callers also owe the activity’s content and write gates.
func HandSent(ctx context.Context, delivery, activity string, arg func(any) int) Rule {
	r := Rule{Delivery: delivery, Activity: activity, owner: "NULL::uuid", eligible: ineligibleSQL, join: "JOIN activity " + activity + " ON " + activity + ".id=" + delivery + ".activity_id"}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() || !auth.Allows(ctx, "activity", principal.ActionUpdate) {
		return r
	}
	r.eligible = fmt.Sprintf(`%[1]s.user_id=$%[3]d AND %[1]s.sender_kind='user' AND %[1]s.channel_user_id IS NULL
 AND %[1]s.status='parked' AND %[1]s.reason='sent_by_hand' AND %[1]s.sent_by_hand_activity_id IS NOT NULL
 AND %[1]s.handover_at IS NULL AND %[1]s.inflight_at IS NULL
 AND %[2]s.archived_at IS NULL AND %[2]s.restricted_at IS NULL
 AND %[2]s.captured_by NOT LIKE 'agent:%%'`, delivery, activity, arg(actor.UserID))
	return r
}

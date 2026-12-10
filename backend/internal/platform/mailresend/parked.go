// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailresend

import (
	"context"
	"fmt"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Parked binds the rule for the second shape that may be sent again: the
// caller's own message that the send checks stopped before it left. No
// address refused it, so no contact owns it and OwnerSQL is NULL.
//
// Only a signed-in human may send one again, so any other caller is offered
// nothing rather than refused. A restricted activity is not sent again.
func Parked(ctx context.Context, delivery, activity string, arg func(any) int) Rule {
	r := Rule{
		Delivery: delivery, Activity: activity, owner: "NULL::uuid", eligible: "FALSE",
		join: "JOIN activity " + activity + " ON " + activity + ".id = " + delivery + ".activity_id",
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() || actor.Type != principal.PrincipalHuman {
		return r
	}
	// parked_at marks a send that was given up on. An erasure or a processing
	// restriction parks without it, and that message must stay unsent.
	r.eligible = delivery + `.user_id = ` + fmt.Sprintf("$%d", arg(actor.UserID)) + `
   AND ` + delivery + `.sender_kind = 'user'
   AND ` + delivery + `.channel_user_id IS NULL
   AND ` + delivery + `.status = 'parked'
   AND ` + delivery + `.parked_at IS NOT NULL
   AND ` + delivery + `.sent_at IS NULL
   AND ` + delivery + `.authored_body_len IS NOT NULL
   AND ` + delivery + `.resent_from IS NULL
   AND ` + activity + `.captured_by NOT LIKE 'agent:%'
   AND ` + activity + `.restricted_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM comms_outbound r WHERE r.resent_from = ` + delivery + `.id)`
	return r
}

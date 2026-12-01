// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"fmt"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func businessChatWorkGate(p principal.Principal, alias string, arg func(any) int) string {
	reader := "true"
	if p.Type != principal.PrincipalSystem {
		reader = SeatReadsSharedMailboxSQL("reply_seat", fmt.Sprintf("$%d::uuid", arg(p.UserID)))
	}
	return fmt.Sprintf(`(coalesce(%[1]s.source_system, '') <> '%[2]s' OR EXISTS (
		SELECT 1 FROM channel_connection reply_link
		WHERE reply_link.id = (SELECT reply_task.business_chat_link_id FROM activity reply_task WHERE reply_task.id = %[1]s.id)
		  AND reply_link.ownership = 'workspace'
		  AND reply_link.status IN ('connected', 'reauth_required') AND reply_link.archived_at IS NULL
		  AND EXISTS (SELECT 1 FROM activity reply_source
		   WHERE reply_source.id = %[1]s.source_activity_id
		     AND reply_source.business_chat_link_id = reply_link.id
		     AND reply_source.created_at >= coalesce(reply_link.approved_at, reply_link.created_at)
		     AND reply_source.business_chat_customer_keys IS NOT NULL
		     AND reply_source.archived_at IS NULL AND reply_source.restricted_at IS NULL)
		  AND EXISTS (SELECT 1 FROM capture_connection reply_seat
		   WHERE reply_seat.id = reply_link.seat_id AND %[3]s)))`, alias, provenance.BusinessReplyTaskSource, reader)
}

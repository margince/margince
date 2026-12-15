// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package threadverdict

import (
	"fmt"

	"github.com/margince/margince/backend/internal/shared/kernel/relationshipmark"
)

// The decisions a seat records about a sender address. Capture re-exports them.
const (
	OverrideBusiness = "business"
	OverrideKeepOut  = "keep_out"
	OverridePersonal = "personal"
)

// BusinessSenderSQL is true for a contact the reader's own sender verdict did
// not call anything but a business counterparty. Capture's PrivateSenderClause
// and the stand-in predicate both render it.
//
// alias names the row carrying contact_id, and readerPos the expression holding
// the reader's own id. The owner's own override outranks the classifier's kind.
func BusinessSenderSQL(alias, readerPos string) string {
	return fmt.Sprintf(`(NOT EXISTS (
		SELECT 1 FROM contact_email pe
		  LEFT JOIN capture_pending_counterparty cp
		         ON cp.email = pe.email AND cp.owner_id = %[2]s
		  LEFT JOIN capture_sender_override so
		         ON so.address = pe.email AND so.user_id = %[2]s
		 WHERE pe.contact_id = %[1]s.contact_id
		   AND pe.archived_at IS NULL
		   AND (so.decision IN ('%[4]s', '%[6]s')
		     OR (so.decision IS DISTINCT FROM '%[3]s'
		         AND cp.kind IN ('personal', 'advisor', 'newsletter', 'transactional', 'spam'))))
	  AND NOT EXISTS (SELECT 1 FROM contact mk
	                   WHERE mk.id = %[1]s.contact_id AND NOT (%[5]s)))`,
		alias, readerPos, OverrideBusiness, OverrideKeepOut, relationshipmark.NotMarkedSQL("mk"), OverridePersonal)
}

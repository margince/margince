// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package threadverdict

import (
	"fmt"
	"strings"
)

// PendingMaxAttempts bounds the verdict retries on a pending sender question.
const PendingMaxAttempts = 2

// ThreadMaxAttempts bounds the tries on a pending thread: the two quick ones,
// then one each after a day, three days and seven days. A thread that spends
// them is retired to unsure, and a stand-in may read it from then on.
const ThreadMaxAttempts = 5

// StandInReadableKinds are the kinds of thread a departed member's stand-in may
// open. A kind missing from this list stays closed, so a kind added to the
// classifier waits for someone to decide it.
//
// Held by: TestEveryConfidentialityKindIsDecidedForTheStandIn
// (backend/internal/compose/confidentialityverdictkinds_test.go)
func StandInReadableKinds() []string {
	return []string{"ordinary", "legal", "financial_corporate", "security_incident", "explicitly_confidential"}
}

// StandInClosedKinds are the kinds that stay closed to a stand-in because they
// concern the member's own life or the company's staff.
func StandInClosedKinds() []string {
	return []string{KindPersonal, "personnel"}
}

// StandInMayOpenSQL is true when the departed member's import row imp, on
// activity act, is mail a stand-in may open. It holds every exclusion in one
// place. Owner-private and counterparty-held threads are closed, and so are
// kinds outside StandInReadableKinds and mail filed under no record. So is mail
// an always-held mailbox kept that no check judged, and a thread whose check
// has not answered yet. Mail under a sender judgement is closed too: the
// no_record hold, and a linked contact the member's own verdict calls private.
// The kind comes from the ledger, because a message that
// inherited its answer carries no kind on its import row. Chat is not covered.
func StandInMayOpenSQL(act, imp string) string {
	ledger := fmt.Sprintf(`FROM capture_thread_verdict standin_verdict
 WHERE standin_verdict.user_id = %[2]s.user_id AND standin_verdict.thread_key = %[1]s.thread_key`, act, imp)
	return fmt.Sprintf(`(%[1]s.kind = 'email' AND EXISTS (SELECT 1 FROM activity_link standin_link WHERE standin_link.activity_id = %[1]s.id)
 AND %[1]s.audience_reason IS DISTINCT FROM '%[13]s'
 AND NOT EXISTS (SELECT 1 FROM activity_link sender_link WHERE sender_link.activity_id = %[1]s.id
   AND sender_link.contact_id IS NOT NULL AND NOT %[14]s)
 AND %[2]s.verdict_status IS DISTINCT FROM '%[3]s'
 AND %[2]s.verdict_reason IS DISTINCT FROM '%[4]s'
 AND NOT ('%[4]s' = ANY (coalesce(%[2]s.verdict_reasons, '{}')))
 AND NOT EXISTS (SELECT 1 %[5]s AND (standin_verdict.status = '%[3]s'
   OR (standin_verdict.kind IS NOT NULL AND standin_verdict.kind NOT IN (%[6]s))
   OR (standin_verdict.status = '%[7]s' AND standin_verdict.attempts < %[8]d)))
 AND (%[2]s.verdict_status IS DISTINCT FROM '%[7]s' OR EXISTS (SELECT 1 %[5]s))
 AND (%[2]s.posture_at_import IS DISTINCT FROM 'held' OR EXISTS (SELECT 1 %[5]s
   AND standin_verdict.status IN ('%[9]s', '%[10]s', '%[11]s', '%[12]s'))))`,
		act, imp, HeldByOwner, counterpartyReason, ledger, quotedList(StandInReadableKinds()),
		Pending, ThreadMaxAttempts, Cleared, Held, Unsure, SharedByOwner,
		NoRecordReason, BusinessSenderSQL("sender_link", imp+".user_id"))
}

// NoRecordReason is the audience reason of a message held because something
// judged its sender. A link that arrives later does not lift it, so a stand-in
// never reads a message that carries it.
const NoRecordReason = "no_record"

// counterpartyReason is the import reason of a hold the mailbox owner placed on
// one correspondent (Private correspondence).
const counterpartyReason = "counterparty"

func quotedList(values []string) string {
	return "'" + strings.Join(values, "', '") + "'"
}

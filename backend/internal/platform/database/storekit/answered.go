// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"fmt"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// answerArm is one kind of evidence that a message was answered: the rows it
// reads, and the column that says when the answer happened.
type answerArm struct {
	from string
	at   string
	id   string
}

// An answer follows its source in event time (occurredday.AnswersSQL); capture order never breaks a tie.
// Private off-thread evidence cannot clear another reader's work.
func answerArms(inbound, until string) []answerArm {
	return append(ourReplyArms(inbound, until),
		offThreadAnswerArms(inbound, until)...)
}

// answerLater is a row that is live, late enough to answer the inbound row,
// and no later than until.
func answerLater(row, inbound, until string) string {
	return fmt.Sprintf(`%[1]s.archived_at IS NULL
	    AND %[3]s
	    AND %[2]s
	`, row, occurredday.AnswersSQL(row, inbound), occurredday.BegunSQL(row, until))
}

// Off-thread mail must be attested and name the sender; Bcc never proves delivery.
// Sender-first lateral probes preserve bounded index plans.
// Predicates must retain idx_activity_answer_mail_subject and idx_activity_answer_touch conditions.
func offThreadAnswerArms(inbound, until string) []answerArm {
	later := func(row string) string { return answerLater(row, inbound, until) }
	everyoneReads := func(row string) string {
		return row + `.restricted_at IS NULL AND ` + row + `.hidden_at IS NULL` + auth.AudienceWorkspaceOnly(row)
	}
	sameSubject := NormalisedSubjectSQL(inbound+".subject") + ` <> ''
	    AND ` + NormalisedSubjectSQL("answer_mail.subject") + ` = ` + NormalisedSubjectSQL(inbound+".subject")
	// The subject is matched inside the address probe, where
	// idx_activity_answer_mail_subject takes it as a key column. A probe's rows
	// then need only the rest of ourMail, as Postgres plans every copy.
	ourMailIndexed := `answer_mail.kind = ` + inbound + `.kind
	       AND answer_mail.direction = 'outbound'
	       AND answer_mail.counterparty_outbound_attested
	       AND ` + everyoneReads("answer_mail") + `
	       AND ` + later("answer_mail") + `
	       AND ` + sameSubject
	ourMailBeyondIndexed := `answer_mail.channel_provider IS NOT DISTINCT FROM ` + inbound + `.channel_provider
	    AND ` + DeliveredSQL("answer_mail")
	ourMail := ourMailIndexed + `
	    AND ` + ourMailBeyondIndexed
	asker := `answer_asker.activity_id = ` + inbound + `.id AND answer_asker.role = 'from'`
	senderAddresses := `CROSS JOIN LATERAL (
	    SELECT lower(btrim(answer_asker.address)) AS address
	    UNION
	    SELECT lower(btrim(answer_known.email)) FROM contact_email answer_known
	     WHERE answer_known.contact_id = answer_asker.contact_id AND answer_known.archived_at IS NULL
	  ) answer_address`
	// A call answers only when it reached somebody (relstrength.CallCountsSQL):
	// a voicemail or a call nobody took is no answer.
	touch := `((answer_touch.kind = '` + string(commonapi.ActivityKindCall) + `' AND ` + relstrength.CallCountsSQL("answer_touch") + `)
	      OR (answer_touch.kind = '` + string(commonapi.ActivityKindMeeting) + `'
	        AND ` + meetingoutcome.HeldSQL("answer_touch") + `))
	    AND ` + everyoneReads("answer_touch") + `
	    AND ` + later("answer_touch")
	return []answerArm{
		{at: "answer_mail.occurred_at", id: "answer_mail.id", from: `FROM activity_participant answer_asker
	  ` + senderAddresses + `
	  CROSS JOIN LATERAL (SELECT ` + answerMailColumns + ` FROM activity answer_mail
	     WHERE answer_mail.counterparty_email = answer_address.address
	       AND ` + ourMailIndexed + ` OFFSET 0) answer_mail
	  WHERE ` + asker + `
	    AND ` + ourMailBeyondIndexed},
		{at: "answer_mail.occurred_at", id: "answer_mail.id", from: `FROM activity_participant answer_asker
	  ` + senderAddresses + `
	  CROSS JOIN LATERAL (SELECT ` + answerMailColumns + ` FROM activity_participant answer_told
	     JOIN activity answer_mail ON answer_mail.id = answer_told.activity_id
	     WHERE lower(answer_told.address) = answer_address.address
	       AND answer_told.role IN ('to', 'cc') OFFSET 0) answer_mail
	  WHERE ` + asker + `
	    AND ` + ourMail},
		// One arm walks both ways to the sender's touches, so the touch test is
		// planned once. A `UNION ALL` keeps a touch reached both ways twice, as
		// two arms did.
		touchAnswerArm(asker, touch, `SELECT answer_link.activity_id FROM activity_link answer_link
	     WHERE answer_link.contact_id = answer_asker.contact_id
	   UNION ALL
	   SELECT answer_attendee.activity_id FROM activity_participant answer_attendee
	     WHERE answer_attendee.contact_id = answer_asker.contact_id`),
	}
}

// Explicit columns keep custom activity fields out of the lateral row shape.
const answerMailColumns = `answer_mail.internal_mail_authorization, answer_mail.thread_key, answer_mail.id, answer_mail.kind, answer_mail.channel_provider,
	answer_mail.direction, answer_mail.counterparty_outbound_attested, answer_mail.restricted_at, answer_mail.hidden_at,
	answer_mail.audience, answer_mail.source_activity_id, answer_mail.source_system, answer_mail.source_id, answer_mail.archived_at,
	answer_mail.occurred_at, answer_mail.occurred_precision, answer_mail.subject`

// Contact-first probes keep the planner from scanning all later calls and meetings.
// OFFSET 0 preserves that join order.
func touchAnswerArm(asker, touch, walk string) answerArm {
	return answerArm{at: "answer_touch.occurred_at", id: "answer_touch.id", from: `FROM activity_participant answer_asker
	  CROSS JOIN LATERAL (` + walk + ` OFFSET 0) answer_walk
	  CROSS JOIN LATERAL (SELECT answer_touch.id, answer_touch.occurred_at FROM activity answer_touch
	     WHERE answer_touch.id = answer_walk.activity_id
	       AND ` + touch + ` OFFSET 0) answer_touch
	  WHERE ` + asker}
}

// A thread can contain different correspondents. Only a reply delivered to this sender counts.
// Same-thread answers retain the waiting lane's established audience semantics.
// Settlement uses ourOutboundInThisThread's narrower attested-counterparty question instead.
func threadAnswerArm(inbound, until string) answerArm {
	return answerArm{at: "answer_thread.occurred_at", id: "answer_thread.id", from: `FROM activity answer_thread
	  WHERE answer_thread.thread_key = ` + inbound + `.thread_key
	    AND answer_thread.direction = 'outbound'
	    AND ` + ourReplySQL("answer_thread", inbound, until)}
}

// ourReplyArms are our replies to the inbound row: in its conversation, and on
// a new topic to it.
func ourReplyArms(inbound, until string) []answerArm {
	return []answerArm{threadAnswerArm(inbound, until), splitAnswerArm(inbound, until)}
}

// splitAnswerArm is our reply on a new topic to a message of the inbound row's
// conversation. It carries its own key, so only its delivery links it here.
func splitAnswerArm(inbound, until string) answerArm {
	return answerArm{at: "answer_split.occurred_at", id: "answer_split.id", from: `FROM ` + SplitRepliesSQL("answer_split", inbound) + `
	    AND answer_split.direction = 'outbound'
	    AND ` + ourReplySQL("answer_split", inbound, until)}
}

// ourReplySQL tests that row, an outbound message, was delivered to the inbound
// row's sender in the same medium by until. One page sends this text dozens of
// times, so its lines carry no deep indent.
func ourReplySQL(row, inbound, until string) string {
	sender := `SELECT ` + inbound + `.counterparty_email
	 UNION
	 SELECT lower(btrim(answer_known.email)) FROM activity_participant answer_asker
	 JOIN contact_email answer_known ON answer_known.contact_id = answer_asker.contact_id
	 AND answer_known.archived_at IS NULL
	 WHERE answer_asker.activity_id = ` + inbound + `.id AND answer_asker.role = 'from'`
	return row + `.kind = ` + inbound + `.kind
	 AND ` + row + `.kind IN ('email', 'message')
	 AND ` + row + `.channel_provider IS NOT DISTINCT FROM ` + inbound + `.channel_provider
	 AND ` + DeliveredSQL(row) + `
	 AND (` + inbound + `.counterparty_email IS NULL
	 OR (` + row + `.counterparty_email IN (` + sender + `)
	 AND NOT EXISTS (SELECT 1 FROM activity_participant answer_blind
	 WHERE answer_blind.activity_id = ` + row + `.id AND answer_blind.role = 'bcc'
	 AND lower(btrim(answer_blind.address)) = ` + row + `.counterparty_email))
	 OR EXISTS (SELECT 1 FROM activity_participant answer_told
	 WHERE answer_told.activity_id = ` + row + `.id AND answer_told.role IN ('to', 'cc')
	 AND lower(btrim(answer_told.address)) IN (` + sender + `)))
	 AND ` + answerLater(row, inbound, until)
}

// DeliveredSQL holds unless our send of the row bounced or the provider never took
// it. Captured mail has no send row and stands.
func DeliveredSQL(row string) string {
	return `NOT EXISTS (SELECT 1 FROM comms_outbound lost WHERE lost.activity_id = ` + row + `.id
	 AND (lost.bounced_at IS NOT NULL OR NOT ` + ProviderAcceptedSQL("lost") + `))`
}

// ThreadAnswerIDsSQL lets a reader require a shared deal link on the
// delivered reply instead of accepting a reply from any record.
func ThreadAnswerIDsSQL(inbound, until string) string {
	arm := threadAnswerArm(inbound, until)
	return "SELECT " + arm.id + " " + arm.from
}

// ThreadAnsweredAtSQL is when our earliest same-thread reply that reached the
// inbound row's sender happened, or NULL when none did. It is the thread arm of
// AnsweredSQL at any instant, so a time it names answers the row from then on.
func ThreadAnsweredAtSQL(inbound string) string {
	until := "'infinity'::timestamptz"
	thread, split := threadAnswerArm(inbound, until), splitAnswerArm(inbound, until)
	return "least((SELECT min(" + thread.at + ") " + thread.from + "), (SELECT min(" + split.at + ") " + split.from + "))"
}

// ThreadNewestReplySQL selects the id, occurred_at and occurred_precision of
// our newest same-thread reply that reached the inbound row's sender and had
// begun by until. It is the thread arm of AnsweredSQL, read for its newest
// answer instead of its first.
func ThreadNewestReplySQL(inbound, until string) string {
	arms := make([]string, 0, 2)
	for _, arm := range ourReplyArms(inbound, until) {
		precision := strings.TrimSuffix(arm.at, "occurred_at") + "occurred_precision"
		arms = append(arms, "SELECT "+arm.id+" AS id, "+arm.at+" AS occurred_at, "+precision+" "+arm.from)
	}
	return "SELECT newest_reply.* FROM (" + strings.Join(arms, "\n\t UNION ALL ") + ") newest_reply" +
		"\n\t  ORDER BY newest_reply.occurred_at DESC, newest_reply.id DESC LIMIT 1"
}

// SplitRepliesSQL joins row to every reply we sent on a new topic that answers
// a message of anchor's conversation. Such a reply carries a key of its own,
// and its delivery names the message it answers. The caller adds more tests.
//
// The walk starts at the deliveries that name a message of the conversation,
// and reaches the reply by its id. OFFSET 0 keeps that order. Left free, the
// planner starts at activity by the caller's own tests: the correspondent and
// the kind. A busy correspondent then costs a bitmap over every later message
// of that kind, for each request, although few deliveries name an answered
// message.
func SplitRepliesSQL(row, anchor string) string {
	origin, send := "origin_"+row, "split_"+row
	return `(SELECT ` + send + `.activity_id FROM comms_outbound ` + send + `
	     JOIN activity ` + origin + ` ON ` + origin + `.id = ` + send + `.answers_activity_id
	    WHERE ` + origin + `.thread_key = ` + anchor + `.thread_key
	      AND ` + origin + `.kind = ` + anchor + `.kind
	      AND ` + origin + `.channel_provider IS NOT DISTINCT FROM ` + anchor + `.channel_provider OFFSET 0) ` + send + `
	  JOIN activity ` + row + ` ON ` + row + `.id = ` + send + `.activity_id
	 WHERE ` + anchor + `.thread_key <> ''`
}

// NormalisedSubjectSQL is a subject with its reply prefixes and outer spaces
// removed and inner runs of space folded, lower-cased. A forward prefix stays,
// so "Fwd: Invoice" never equals "Invoice".
func NormalisedSubjectSQL(column string) string {
	return `lower(btrim(regexp_replace(regexp_replace(coalesce(` + column + `, ''),
	    '` + mailsubject.ReplyPrefixPattern() + `', '', 'i'), '\s+', ' ', 'g')))`
}

// AnsweredSQL is true when the inbound row under the given alias has an
// answer no later than until. It renders no placeholder of its own.
func AnsweredSQL(inbound, until string) string {
	return anyArmSQL(answerArms(inbound, until))
}

// RepliedSQL is AnsweredSQL by our reply alone, on the message's thread or split
// off it. A call or a mail about something else does not count.
func RepliedSQL(inbound, until string) string {
	return anyArmSQL(ourReplyArms(inbound, until))
}

func anyArmSQL(arms []answerArm) string {
	exists := make([]string, 0, len(arms))
	for _, arm := range arms {
		exists = append(exists, "EXISTS (SELECT 1 "+arm.from+")")
	}
	return "(" + strings.Join(exists, "\n\t OR ") + ")"
}

// AnswerIDsSQL selects the id of every answer the inbound row under the given
// alias has no later than until. Each arm that finds an answer adds a row. A caller that
// counts only answers its reader may read gates these ids with the rest of its
// statement's activity, under one content gate.
func AnswerIDsSQL(inbound, until string) string {
	arms := answerArms(inbound, until)
	selects := make([]string, 0, len(arms))
	for _, arm := range arms {
		selects = append(selects, "SELECT "+arm.id+" AS id "+arm.from)
	}
	return strings.Join(selects, "\n\t UNION ALL ")
}

// OffThreadAnswersSQL supplies the existing settlement engine with off-thread evidence.
func OffThreadAnswersSQL(inbound, until string) string {
	arms := offThreadAnswerArms(inbound, until)
	selects := make([]string, 0, len(arms))
	for _, arm := range arms {
		selects = append(selects, "SELECT "+arm.id+" AS id, "+arm.at+" AS occurred_at "+arm.from)
	}
	return strings.Join(selects, "\n\t UNION ")
}

// FirstAnswerAtSQL is when the inbound row got its first answer, or NULL when
// it has none. The response time is measured to it.
func FirstAnswerAtSQL(inbound, until string) string {
	arms := answerArms(inbound, until)
	firsts := make([]string, 0, len(arms))
	for _, arm := range arms {
		firsts = append(firsts, "(SELECT min("+arm.at+") "+arm.from+")")
	}
	return "LEAST(" + strings.Join(firsts, ",\n\t ") + ")"
}

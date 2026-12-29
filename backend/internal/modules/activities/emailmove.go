// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/mailresend"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// EmailRowState keeps obligation and delivery facts in one page-batched read.
type EmailRowState struct {
	RequestHasReminder bool
	// OurReply is ourReplySQL on the row: nil unless we replied after the
	// request and our reply is still the newest message on its thread.
	OurReply *commonapi.RequestReply
	Delivery DeliveryState
	Move     commonapi.EmailSummaryMove
}

// EmailStatesFor reads obligation and delivery after the caller's content
// gate. "Needs reply" is owedSQL and "waiting for them" is
// awaitingTheirAnswerSQL for a mail the reader sent. The waiting and follow-up
// lanes start from the same two, so a badge and a lane row agree on whose move
// it is. A captured reminder's completion settles its source request.
//
// asOf is the instant the move is judged at, the reading's own clock.
func EmailStatesFor(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID, asOf time.Time) (map[ids.UUID]EmailRowState, error) {
	if len(activityIDs) == 0 {
		return map[ids.UUID]EmailRowState{}, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	wanted := arg(activityIDs)
	// Every mail on the rows' threads and each row's reminder share one
	// content gate. The later mail the move walks is tested against it, and so
	// is the reminder our reply names.
	candidates := `WITH ` + emailStateCandidates + ` AS MATERIALIZED (
  SELECT a.id, a.thread_key, a.kind, a.channel_provider FROM activity a
   WHERE a.id = ANY(` + fmt.Sprintf("$%d", wanted) + `) AND a.restricted_at IS NULL)`
	need := answerNeedSQL(emailStateCandidates) + `
	 UNION SELECT reminder_row.id FROM ` + emailStateCandidates + ` c
	   JOIN activity reminder_row ON reminder_row.source_system = '` + EmailRequestTaskSource + `'
	    AND reminder_row.source_activity_id = c.id
 UNION SELECT stopped.sent_by_hand_activity_id FROM ` + emailStateCandidates + ` c
 JOIN comms_outbound stopped ON stopped.activity_id=c.id WHERE stopped.sent_by_hand_activity_id IS NOT NULL`
	readable, err := auth.ContentReadableInSnapshot(ctx, tx, candidates, need, args, arg)
	if err != nil {
		return nil, err
	}
	in := moveInputsGatedBy(ctx, arg, asOf, InGatedSetSQL(emailStateReadable, "later"))
	sendAgain, err := canSendAgainSQL(ctx, arg)
	if err != nil {
		return nil, err
	}
	handReadable := InGatedSetSQL(emailStateReadable, "hand_sent")
	retry := mailresend.HandSent(ctx, "delivery", "a", arg).EligibleSQL()
	rows, err := tx.Query(ctx, candidates+`,
`+emailStateReadable+` AS MATERIALIZED (`+readable+`)
SELECT a.id, coalesce(`+storekit.DeliveryStatusSQL("delivery")+`, ''), delivery.reason,
 delivery.sent_at, delivery.bounced_at, delivery.bounce_reason, coalesce(delivery.attachments, '[]'::jsonb),
 `+ControllerSendSQL+`, `+sendAgain+`,
 `+moveSQL(in, mailKinds)+`, `+openRequestReminderSQL+`,
 hand_sent.id, CASE WHEN hand_sent.id IS NOT NULL THEN delivery.provider END, hand_sent.occurred_at, coalesce((`+retry+`),false),
 our_reply.replied_at, our_reply.replied_precision, our_reply.still_asked, our_reply.reminder_id, our_reply.reminder_version, our_reply.by_reader
 FROM activity a LEFT JOIN LATERAL (`+spokenDeliverySQL("a")+`) delivery ON true
 LEFT JOIN activity hand_sent ON hand_sent.id=delivery.sent_by_hand_activity_id
  AND hand_sent.archived_at IS NULL AND hand_sent.restricted_at IS NULL AND `+handReadable+`
 LEFT JOIN LATERAL (`+ourReplySQL(in.asOf, InGatedSetSQL(emailStateReadable, "reminder_row"), in.replyByReader)+`) our_reply ON true
 WHERE a.id IN (SELECT id FROM `+emailStateCandidates+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading email states: %w", err)
	}
	defer rows.Close()
	out := make(map[ids.UUID]EmailRowState, len(activityIDs))
	for rows.Next() {
		var id ids.UUID
		var state EmailRowState
		var reply ourReplyRow
		if err := rows.Scan(append([]any{
			&id, &state.Delivery.Status, &state.Delivery.Reason, &state.Delivery.SentAt,
			&state.Delivery.BouncedAt, &state.Delivery.BounceReason, &state.Delivery.Files,
			&state.Delivery.Controller, &state.Delivery.FromAddress, &state.Delivery.CanSendAgain, &state.Move,
			&state.RequestHasReminder,
			&state.Delivery.HandSentActivity, &state.Delivery.HandSentProvider, &state.Delivery.HandSentAt, &state.Delivery.CanRetryDelivery,
		}, reply.targets()...)...); err != nil {
			return nil, err
		}
		state.OurReply = reply.contract(openapi_types.UUID(id))
		out[id] = state
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := keepWritableHandSent(ctx, tx, out); err != nil {
		return nil, err
	}
	if err := keepWritableReminders(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// moveSQL is whose move the mail on alias a is, as its History badge reads.
//
// A request reads needs_reply only inside the waiting horizon, the same bound
// the queue and the waiting_reply filter apply (withinWaitingHorizonSQL). Past
// it the request is no longer current work unless a human kept it, so it reads
// none. The mail stays on the timeline; none does not mean answered.
//
// A request we replied to (ourReplySQL) reads none too, so the badge says
// what the deal card says. The request itself stays open.
func moveSQL(in moveBinding, kinds string) string {
	return `CASE WHEN coalesce(` + owedSQL(in.asOf, neverRelaxed, neverRelaxed, neverRelaxed) + ` AND ` +
		withinWaitingHorizonSQL(in.asOf, in.horizon) + `
     AND NOT EXISTS (` + ourReplySQL(in.asOf, "false", "false") + `), false)
   THEN '` + string(commonapi.EmailSummaryMoveNeedsReply) + `'
   WHEN coalesce(` + awaitingTheirAnswerSQL(in.asOf, in.sentByReader, in.laterContent, kinds) + `, false)
   THEN '` + string(commonapi.EmailSummaryMoveWaitingForThem) + `'
   ELSE '` + string(commonapi.EmailSummaryMoveNone) + `' END`
}

// moveBinding is what moveSQL reads, already bound as parameters.
type moveBinding struct {
	asOf, sentByReader, laterContent, horizon string
	// replyByReader is sentByReaderSQL over the reply row ourReplySQL reads.
	replyByReader string
}

// moveInputs binds what moveSQL reads about the reader and the instant. Only
// the seat stamp counts as the reader's. Their hand-typed addresses live with
// capture, which a page read cannot reach. Such a mail reads none, never
// theirs. The horizon is the stored measurement the queue reads, clamped to its
// ceiling.
func moveInputs(ctx context.Context, arg func(any) int, asOf time.Time) (moveBinding, error) {
	laterContent, err := auth.ActivityContentClause(ctx, "later", arg)
	if err != nil {
		return moveBinding{}, err
	}
	return moveInputsGatedBy(ctx, arg, asOf, laterContent), nil
}

// moveInputsGatedBy is moveInputs for a statement that gates the later mail
// itself, through laterContent over the alias later.
func moveInputsGatedBy(ctx context.Context, arg func(any) int, asOf time.Time, laterContent string) moveBinding {
	reader, addresses := fmt.Sprintf("$%d", arg(readerOrNobody(ctx))), fmt.Sprintf("$%d", arg([]string{}))
	return moveBinding{
		asOf:          fmt.Sprintf("$%d::timestamptz", arg(asOf)),
		sentByReader:  sentByReaderSQL(reader, addresses),
		replyByReader: sentByReaderOn("reply_row", reader, addresses),
		laterContent:  laterContent,
		horizon:       storekit.WaitingHorizonSQL(asOf, arg),
	}
}

// MailMoveColumnSQL is the History badge's move on the activity under alias a
// as a column. readable names the set MailThreadReadableSQL renders over a's
// candidates. It is NULL when the row is not a mail the reader may read, since
// the move is judged from the mail's content.
func MailMoveColumnSQL(ctx context.Context, arg func(any) int, asOf time.Time, readable string) string {
	in := moveInputsGatedBy(ctx, arg, asOf, InGatedSetSQL(readable, "later"))
	return `CASE WHEN a.kind = 'email' AND a.restricted_at IS NULL AND ` + InGatedSetSQL(readable, "a") + ` THEN ` +
		moveSQL(in, mailKinds) + ` END`
}

// MailThreadReadableSQL renders the ids the reader may read among the
// activities in candidates and every mail on their threads, under one content
// gate. candidates names a set with id, thread_key, kind and channel_provider.
func MailThreadReadableSQL(ctx context.Context, candidates string, arg func(any) int) (string, error) {
	return auth.ContentReadableActivitiesSQL(ctx, answerNeedSQL(candidates), arg)
}

// MailsAwaitingNothing says which mails wait on the contact for nothing. Either
// the mail never reached them (undeliveredSQL, bouncedFromContactSQL), its own
// words only close the thread (closes_thread), or they accepted a later
// meeting by awaitingTheirAnswerSQL's rule. The mail itself keeps waiting
// while another addressee has not answered.
func MailsAwaitingNothing(ctx context.Context, tx pgx.Tx, mailIDs []ids.UUID, contact ids.ContactID) (map[ids.UUID]bool, error) {
	out := make(map[ids.UUID]bool, len(mailIDs))
	if len(mailIDs) == 0 {
		return out, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	wanted, who := arg(mailIDs), fmt.Sprintf("$%d::uuid", arg(contact.UUID))
	need := `SELECT guest.activity_id FROM activity_participant guest
 JOIN activity later ON later.id=guest.activity_id
 WHERE guest.contact_id=$1 AND guest.role='attendee' AND guest.response='accepted'
 AND later.kind='meeting' AND later.archived_at IS NULL
 AND later.occurred_at >= (SELECT min(mail.occurred_at) FROM activity mail WHERE mail.id=ANY($2)) -- occurred_at raw: same-time meetings may sort after mail by id
 `
	laterContent, err := auth.ActivityContentAmong(ctx, tx, "later", need, []any{contact.UUID, mailIDs}, arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT a.id FROM activity a
 WHERE a.id = ANY($%d) AND a.kind = 'email' AND a.archived_at IS NULL AND `, wanted)+
		`(a.closes_thread IS TRUE OR `+undeliveredSQL("a")+` OR `+bouncedFromContactSQL("a", who)+` OR `+recipientAddressedSQL("a", who, "'to'")+` AND `+contactAcceptedMeetingSQL(who, orUnbounded(laterContent))+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading which mails a meeting answered: %w", err)
	}
	answered, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("activities: reading which mails a meeting answered: %w", err)
	}
	for _, id := range answered {
		out[id] = true
	}
	return out, nil
}

// MailMovesFor reads the History badge's move for each mail among activityIDs.
// A mail the reader may not read, or another kind, is absent, so its caller
// decides whose move it is by its own rule.
func MailMovesFor(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID, asOf time.Time) (map[ids.UUID]commonapi.EmailSummaryMove, error) {
	out := make(map[ids.UUID]commonapi.EmailSummaryMove, len(activityIDs))
	if len(activityIDs) == 0 {
		return out, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	wanted := arg(activityIDs)
	// The mails and every mail on their threads share one content gate, which
	// the later mail the move walks tests membership in.
	candidates := `WITH ` + mailMoveCandidates + ` AS MATERIALIZED (
  SELECT a.id, a.thread_key, a.kind, a.channel_provider FROM activity a
   WHERE a.id = ANY(` + fmt.Sprintf("$%d", wanted) + `) AND a.kind = 'email' AND a.restricted_at IS NULL)`
	readable, err := auth.ContentReadableInSnapshot(ctx, tx, candidates, answerNeedSQL(mailMoveCandidates), args, arg)
	if err != nil {
		return nil, err
	}
	in := moveInputsGatedBy(ctx, arg, asOf, InGatedSetSQL(mailMoveReadable, "later"))
	rows, err := tx.Query(ctx, candidates+`,
`+mailMoveReadable+` AS MATERIALIZED (`+readable+`)
SELECT a.id, `+moveSQL(in, mailKinds)+` FROM activity a
 WHERE a.id IN (SELECT id FROM `+mailMoveCandidates+`) AND `+InGatedSetSQL(mailMoveReadable, "a"), args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading whose move each mail is: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var move commonapi.EmailSummaryMove
		if err := rows.Scan(&id, &move); err != nil {
			return nil, fmt.Errorf("activities: reading whose move each mail is: %w", err)
		}
		out[id] = move
	}
	return out, rows.Err()
}

// The sets EmailStatesFor reads: the rows asked about, and the ids among
// their threads and reminders that the reader may read.
const (
	emailStateCandidates = "email_state_candidates"
	emailStateReadable   = "email_state_readable"
)

// The sets MailMovesFor reads: the mails asked about, and the ids among them
// and their threads that the reader may read.
const (
	mailMoveCandidates = "mail_move_candidates"
	mailMoveReadable   = "mail_move_readable"
)

// canSendAgainSQL is whether the reader may send the message's bounce again,
// by the rule the Worklist and its endpoint use (platform/mailresend). A reader
// with no user behind them, such as a system caller, may not.
func canSendAgainSQL(ctx context.Context, arg func(any) int) (string, error) {
	if actor, ok := principal.Actor(ctx); !ok || actor.UserID.IsZero() {
		return sqlFalse, nil
	}
	rule, err := mailresend.ForGatedRows(ctx, "delivery", "a", arg)
	if err != nil {
		return "", err
	}
	return "(delivery.id IS NOT NULL AND " + rule.EligibleSQL() + ")", nil
}

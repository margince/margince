// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// spokenAnswersSQL is, for a request the buyer made aloud, the buyer's later
// mail on the same deal. A call has no thread. So mail from the same
// correspondent, authenticated and filed on a deal the call is filed on,
// may answer or withdraw the ask.
func spokenAnswersSQL(private bool) string {
	return `SELECT reply.id, reply.occurred_at FROM activity reply
   WHERE a.kind IN ('call', 'meeting') AND a.source_system = '` + meetingoutcome.TranscriptSourceSystem + `'
     AND reply.kind = 'email' AND reply.archived_at IS NULL AND reply.id <> a.id
     AND reply.counterparty_email = a.counterparty_email
     AND ` + CapturedInboundSQL("reply") + ` AND ` + judgeableAudienceSQL("reply", private) + `
     AND ` + occurredday.BegunSQL("reply", "$1") + ` AND ` + occurredday.AnswersSQL("reply", "a") + `
     AND EXISTS (SELECT 1 FROM activity_link on_reply JOIN activity_link on_call ON on_call.deal_id = on_reply.deal_id
       WHERE on_reply.activity_id = reply.id AND on_call.activity_id = a.id)`
}

// SpokenConversation is the evidence of a request the buyer made aloud: the
// ask as the call's transcript stated it, and the buyer's later mail.
type SpokenConversation struct {
	Ask, Subject string
	At           time.Time
	Replies      []SpokenReply
}

// SpokenReply is one later mail of the buyer that may answer or withdraw the ask.
type SpokenReply struct {
	ID         ids.UUID
	Subject    string
	Body       string
	At         time.Time
	Incomplete bool
}

// SpokenConversationTx reads the evidence of one request made in a call or
// meeting, newest reply first. It reports false for any other request. System
// only: the bodies go to the settlement model.
func SpokenConversationTx(ctx context.Context, tx pgx.Tx, request ids.UUID, asOf time.Time, bodyLimit, limit int) (SpokenConversation, bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return SpokenConversation{}, false, err
	}
	var out SpokenConversation
	err := tx.QueryRow(ctx, `SELECT coalesce(a.owed_ask, ''), coalesce(a.subject, ''), a.occurred_at FROM activity a
		WHERE a.id = $1 AND `+storekit.SpokenRequestSQL("a")+` AND a.restricted_at IS NULL`, request).Scan(&out.Ask, &out.Subject, &out.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return SpokenConversation{}, false, nil
	}
	if err != nil {
		return SpokenConversation{}, false, fmt.Errorf("activities: reading a request made aloud: %w", err)
	}
	private, err := privateMailRequests(ctx, tx)
	if err != nil {
		return SpokenConversation{}, false, err
	}
	rows, err := tx.Query(ctx, `SELECT reply.id, coalesce(reply.subject, ''), coalesce(left(reply.body, $3), ''), reply.occurred_at,
		       NOT `+provenance.MailBodyCompleteSQL("reply")+`
		  FROM activity a
		  CROSS JOIN LATERAL (`+spokenAnswersSQL(private)+`) found
		  JOIN activity reply ON reply.id = found.id
		 WHERE a.id = $2
		 ORDER BY reply.occurred_at DESC, reply.id DESC LIMIT $4`, asOf, request, bodyLimit, limit)
	if err != nil {
		return SpokenConversation{}, false, fmt.Errorf("activities: reading the buyer's later mail: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var reply SpokenReply
		if err := rows.Scan(&reply.ID, &reply.Subject, &reply.Body, &reply.At, &reply.Incomplete); err != nil {
			return SpokenConversation{}, false, err
		}
		out.Replies = append(out.Replies, reply)
	}
	return out, true, rows.Err()
}

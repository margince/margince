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
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// Scope the evidence to the importing reader. No audience is inferred from this join.
func mailAssessmentSQL(write bool) string {
	query := `SELECT i.id,a.version,coalesce(a.direction,'unknown'),a.has_calendar_part,a.occurred_at,coalesce(a.subject,''),left(coalesce(a.body,''),20001),
 a.body_completeness,coalesce(a.calendar_event->>'notice_digest',''),coalesce(mailbox.id,''),i.provider_received_at,
 coalesce(a.original_mail_context,false),coalesce(a.counterparty_email,''),a.sender_is_machine,` + correspondence.AuthenticatedInboundSQL("a") + `,a.bulk_mail_attested,` + correspondence.OurOutboundSQL("a") + `,
 jsonb_build_array(a.source_revision,a.source_revision_seq,a.raw_capture_id,a.capture_label,
 a.owed_verdict,a.owed_verdict_ruleset,a.owed_ask,a.reply_verdict)::text,
 coalesce(a.owed_verdict,''),` + humanReviewedOwedSQL("a") + `,
 jsonb_build_array(i.id,i.posture_at_import,i.verdict_status,i.verdict_reason,i.bcc_only,
 a.audience,a.audience_reason,a.reply_settled_at,
 i.delivered_by,mailbox.settings,
 (SELECT v.status FROM capture_thread_verdict v WHERE v.user_id=i.user_id AND v.thread_key=a.thread_key),
 (SELECT s.decision FROM capture_sender_override s WHERE s.user_id=i.user_id AND s.address=lower(a.counterparty_email) LIMIT 1),
 (SELECT jsonb_agg(h.id ORDER BY h.id) FROM activity_reply_verdict_history h WHERE h.activity_id=a.id AND h.is_human),
 (SELECT jsonb_agg(jsonb_build_array(l.id,l.deal_relevance,l.relevance_source) ORDER BY l.id) FROM activity_link l WHERE l.activity_id=a.id),
 (SELECT s.decided_at FROM activity_request_settlement s WHERE s.request_activity_id=a.id LIMIT 1),
 ` + readerSetAsideSQL("i.user_id", "false") + `)::text,
 EXISTS(SELECT 1 FROM attachment d WHERE d.entity_type='activity' AND d.entity_id=a.id
   AND d.archived_at IS NULL AND d.filename ~* '\.(pdf|docx?|xlsx?|pptx?|csv|odt|rtf)$'),
 coalesce((SELECT bool_and(coalesce(d.content_type IN ('image/jpeg','image/png') AND NOT d.bytes_withheld,false))
 FROM attachment d WHERE d.entity_type='activity' AND d.entity_id=a.id AND d.archived_at IS NULL),false),
 coalesce((SELECT string_agg(left(files.filename,160),' ' ORDER BY files.id)
 FROM (SELECT d.id,d.filename FROM attachment d WHERE d.entity_type='activity' AND d.entity_id=a.id AND d.archived_at IS NULL ORDER BY d.id LIMIT 16) files),''),
 coalesce(` + storekit.MailDocumentsSQL + `::text,''),
 coalesce(` + storekit.MailParticipantsSQL + `::text,'[]'),
 ARRAY(SELECT p.address FROM activity_participant p WHERE p.activity_id=a.id AND p.role='from' AND p.address IS NOT NULL ORDER BY p.address),
 ARRAY(SELECT p.address FROM activity_participant p WHERE p.activity_id=a.id AND p.role='to' AND p.address IS NOT NULL ORDER BY p.address),
 ARRAY(SELECT p.address FROM activity_participant p WHERE p.activity_id=a.id AND p.role IN ('cc','bcc') AND p.address IS NOT NULL ORDER BY p.address),
 a.audience,a.audience_reason,i.verdict_status,
 EXISTS(SELECT 1 FROM activity_reply_verdict_history h WHERE h.activity_id=a.id AND h.is_human),
 EXISTS(SELECT 1 FROM activity_link l WHERE l.activity_id=a.id AND l.relevance_source='human'),
 EXISTS(SELECT 1 FROM activity t WHERE t.source_activity_id=a.id AND t.kind='task'),
 EXISTS(SELECT 1 FROM mail_choice c WHERE c.user_id=@reader AND NOT (c.assess AND c.suggest)),
 EXISTS(SELECT 1 FROM activity_request_settlement s WHERE s.request_activity_id=a.id),
 ` + readerSetAsideSQL("i.user_id", "false") + `
 FROM activity a JOIN capture_import i ON i.activity_id=a.id AND i.user_id=@reader
 CROSS JOIN LATERAL (
 SELECT CASE WHEN count(*)=1 THEN min(c.id::text) END id,
 jsonb_agg(jsonb_build_array(c.id,c.generation,c.mail_posture,c.status,c.account_bound_at) ORDER BY c.id) settings
 FROM capture_connection c WHERE c.user_id=i.user_id AND ` + storekit.MailboxMarkSQL("c") + `=ANY(i.delivered_by)
 ) mailbox
 WHERE a.id=@id AND a.kind='email' AND a.restricted_at IS NULL AND a.hidden_at IS NULL AND a.archived_at IS NULL`
	if write {
		query += " FOR UPDATE OF a,i"
	}
	return query
}

// MailSnapshot joins reader decisions with live access and task facts from their owners.
type MailSnapshot struct {
	suggestionsPaused                   bool
	ImportID                            ids.UUID
	SetAside, Settled                   bool
	Owed                                string
	ReviewedOwed                        bool
	Admission                           CommitmentAdmissionEvidence
	Evidence                            MailEvidence
	Version, SourceVersion              int64
	Audience, Hold, PrivacyOrigin       string
	HumanReply, HumanLink, ExistingWork bool
	Decision                            MailAssessment
}

func mailSnapshotTx(ctx context.Context, tx pgx.Tx, id, reader ids.UUID, write bool) (MailSnapshot, error) {
	var snapshot MailSnapshot
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, id); err != nil {
		return snapshot, err
	}
	args := pgx.StrictNamedArgs{"id": id, mailReaderKey: reader}
	s := MailSource{Activity: id.String(), Seat: reader.String(), DocumentState: mailNoFiles}
	var envelope storekit.MailEnvelope
	var received *time.Time
	var sender mailSenderFacts
	var reason, status *string
	err := tx.QueryRow(ctx, mailAssessmentSQL(write), args).Scan(&snapshot.ImportID, &snapshot.SourceVersion, &s.Delivery.Direction, &s.Delivery.Calendar, &s.At, &s.Subject, &s.Body, &s.BodyState, &s.NoticeDigest, &s.Mailbox, &received,
		&sender.intact, &sender.address, &sender.machine, &sender.authenticated, &envelope.List, &envelope.VerifiedSender, &s.SourceRevision, &snapshot.Owed, &snapshot.ReviewedOwed, &s.OwnerRevision, &s.BusinessFile, &s.ImagesOnly, &s.Delivery.FileTitles, &s.DocumentRevision, &s.ParticipantRevision,
		&envelope.From, &envelope.To, &envelope.Copies, &snapshot.Audience, &reason, &status, &snapshot.HumanReply, &snapshot.HumanLink, &snapshot.ExistingWork, &snapshot.suggestionsPaused, &snapshot.Settled, &snapshot.SetAside)
	if errors.Is(err, pgx.ErrNoRows) {
		return snapshot, apperrors.ErrNotFound
	}
	if err != nil {
		return snapshot, fmt.Errorf("read imported mail evidence: %w", err)
	}
	if write {
		if err := auth.EnsureActivityWritable(ctx, tx, id); err != nil {
			return snapshot, err
		}
		if err := auth.EnsureActivityContentVisibleLive(ctx, tx, id); err != nil {
			return snapshot, err
		}
	}
	envelope.Seat = s.Seat
	envelope.Connection = s.Mailbox
	if received != nil {
		envelope.At = *received
	}
	s.Role, err = storekit.MailRoleAt(ctx, tx, envelope)
	if err != nil {
		return snapshot, err
	}
	s.Origin = sender.origin(s.Role.Role)
	if s.DocumentRevision != "" {
		s.DocumentState = mailUnread
	}
	err = earlierMailTx(ctx, tx, id, reader, &s)
	if err != nil {
		return snapshot, err
	}
	s.serviceEvent = sender.serviceEvent(s, envelope)
	s.Delivery.Authenticated, s.Delivery.Sent = sender.authenticated, envelope.VerifiedSender
	s.Delivery.List, s.Delivery.Original, s.Delivery.Document = envelope.List, sender.intact, s.BusinessFile
	snapshot.Evidence, err = ProjectMail(s)
	if err != nil {
		return snapshot, err
	}
	snapshot.Hold = optional.OrEmpty(reason)
	snapshot.PrivacyOrigin = privacyOrigin(snapshot.Hold, optional.OrEmpty(status))
	snapshot.Admission, err = CommitmentAdmissionEvidenceTx(ctx, tx, CommitmentAdmissionInput{Preview: !write, SourceID: ids.ActivityID{UUID: id}, ReadMessages: []ids.UUID{}})
	if err != nil {
		return snapshot, err
	}
	err = readMailDecisionTx(ctx, tx, args, &snapshot)
	return snapshot, err
}

func privacyOrigin(reason, status string) string {
	switch {
	case reason == ReasonManual || status == "held_by_owner" || status == "shared_by_owner":
		return OriginHuman
	case status == mailHeld || status == mailCleared || status == "unsure":
		return "inherited"
	default:
		return mailUnknown
	}
}

// Keep conversation history and earlier assigned work independent. A newer acknowledgment
// cannot displace an open task. Check both audiences before ranking or limiting.
func earlierMailTx(ctx context.Context, tx pgx.Tx, id, reader ids.UUID, source *MailSource) error {
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return fmt.Errorf("read mail recipient identities: %w", err)
	}
	readable, err := auth.ContentReadableActivitiesSQL(ctx, `SELECT id FROM candidates UNION ALL
 SELECT t.id FROM candidates e JOIN activity t ON t.source_activity_id=e.id AND t.kind='task' AND t.assignee_id=e.user_id`, arg)
	if err != nil {
		return err
	}
	query := fmt.Sprintf(`WITH candidates AS MATERIALIZED (
 SELECT p.id,p.version,p.occurred_at,p.direction,p.subject,p.body_completeness,a.occurred_at AS cutoff,i.user_id
 FROM activity a JOIN capture_import i ON i.activity_id=a.id
 JOIN activity p ON %s
 JOIN capture_import old ON old.activity_id=p.id AND old.user_id=i.user_id AND old.delivered_by && i.delivered_by
 WHERE a.id=$%d AND i.user_id=$%d AND %s AND %s
 AND a.occurred_precision='instant' AND p.occurred_precision='instant'
 AND p.occurred_at<a.occurred_at -- occurred_at raw: both messages have instant precision
 AND (p.updated_at<a.occurred_at OR ( -- occurred_at raw: edits must predate this exact delivery
      p.original_mail_context AND a.original_mail_context
      AND old.source_occurred_at=p.occurred_at AND i.source_occurred_at=a.occurred_at
      AND cardinality(i.delivered_by)=1 AND old.delivered_by=i.delivered_by
      AND old.provider_received_at<i.provider_received_at))
 AND p.audience='workspace' AND p.restricted_at IS NULL AND p.hidden_at IS NULL AND old.verdict_status IN ('cleared','shared_by_owner')
 ), allowed AS MATERIALIZED (%s),
 earlier AS (SELECT * FROM candidates WHERE %s), latest AS (
 SELECT e.occurred_at,e.direction,e.subject,jsonb_build_array(e.id,e.version)::text revision,
 CASE WHEN e.body_completeness='complete' THEN left(coalesce(b.body,''),20001) ELSE '' END AS words
 FROM earlier e JOIN activity b ON b.id=e.id
 ORDER BY e.occurred_at DESC,e.id DESC LIMIT %d
 ), existing AS (
 SELECT t.updated_at,jsonb_build_array(t.id,t.version,e.id,e.version)::text revision,
 left(coalesce(t.subject,''),512) AS title,t.is_done,%s AS due_at,t.id
 FROM earlier e JOIN activity t ON t.source_activity_id=e.id
 WHERE t.kind='task' AND t.assignee_id=e.user_id AND t.archived_at IS NULL AND t.restricted_at IS NULL AND t.hidden_at IS NULL
 AND t.audience='workspace' AND (t.is_done OR %s) AND (%s) AND t.created_at<e.cutoff AND t.updated_at<e.cutoff
 AND (NOT t.is_done OR t.done_at<e.cutoff)
 ORDER BY t.is_done,t.updated_at DESC,t.id DESC LIMIT %d
 )
 SELECT occurred_at,direction,revision,words,false AS done,NULL::timestamptz,coalesce(subject,'') FROM latest
 UNION ALL SELECT updated_at,'task',revision,title,is_done,due_at,'' FROM existing
 ORDER BY done,occurred_at DESC,revision DESC`, correspondentInThisThread("p", "a"), arg(id), arg(reader), correspondence.ProvenSQL("a"), correspondence.ProvenSQL("p"), readable, auth.ContentReadableMember("candidates.id", "allowed"), maxEarlierTurns+1,
		storekit.TaskDueSQL("t"), storekit.CurrentTaskClause("t", source.At, identities, arg), auth.ContentReadableMember("t.id", "allowed"), maxEarlierTasks+1)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("read earlier owner evidence: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var prior EarlierMail
		var task MailTaskFact
		var subject string
		if err := rows.Scan(&prior.At, &prior.Direction, &prior.Revision, &prior.Body, &task.Done, &task.Due, &subject); err != nil {
			return err
		}
		if prior.Direction == mailTaskFactKind {
			task.Subject = prior.Body
			source.Tasks = append(source.Tasks, EarlierTask{Revision: prior.Revision, AsOf: prior.At, Task: task})
		} else {
			if mailsubject.IsForward(subject) {
				prior.Body = ""
			}
			source.Prior = append(source.Prior, prior)
		}
	}
	return rows.Err()
}

type mailSenderFacts struct {
	machine, authenticated, intact bool
	address                        string
}

func (sender mailSenderFacts) origin(role string) string {
	if sender.machine {
		return mailMachine
	}
	if role == mailAuthor || (sender.authenticated && role == mailDirect) {
		return OriginHuman
	}
	return mailUnknown
}

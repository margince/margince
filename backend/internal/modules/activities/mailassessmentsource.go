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
)

// Scope the evidence to the importing reader. No audience is inferred from this join.
func mailAssessmentSQL(write bool) string {
	query := `SELECT i.id,a.version,a.occurred_at,coalesce(a.subject,''),left(coalesce(a.body,''),20001),
 a.body_completeness,coalesce(mailbox.id,''),i.provider_received_at,
 a.sender_is_machine,` + correspondence.AuthenticatedInboundSQL("a") + `,a.bulk_mail_attested,` + correspondence.OurOutboundSQL("a") + `,
 jsonb_build_array(a.source_revision,a.source_revision_seq,a.raw_capture_id,a.capture_label,
 a.owed_verdict,a.owed_verdict_ruleset,a.owed_ask,a.reply_verdict)::text,
 coalesce(a.capture_label,''),coalesce(a.owed_verdict,''),coalesce(a.owed_ask,''),` + humanReviewedOwedSQL("a") + `,
 jsonb_build_array(i.id,i.posture_at_import,i.verdict_status,i.verdict_reason,i.bcc_only,
 a.audience,a.audience_reason,a.reply_settled_at,
 i.delivered_by,mailbox.settings,
 (SELECT v.status FROM capture_thread_verdict v WHERE v.user_id=i.user_id AND v.thread_key=a.thread_key),
 (SELECT s.decision FROM capture_sender_override s WHERE s.user_id=i.user_id AND s.address=lower(a.counterparty_email) LIMIT 1),
 (SELECT jsonb_agg(h.id ORDER BY h.id) FROM activity_reply_verdict_history h WHERE h.activity_id=a.id AND h.is_human),
 (SELECT jsonb_agg(jsonb_build_array(l.id,l.deal_relevance,l.relevance_source) ORDER BY l.id) FROM activity_link l WHERE l.activity_id=a.id),
 (SELECT s.decided_at FROM activity_request_settlement s WHERE s.request_activity_id=a.id LIMIT 1),
 ` + readerSetAsideSQL("i.user_id", "false") + `)::text,
 coalesce(` + storekit.MailDocumentsSQL + `::text,''),
 coalesce(` + storekit.MailParticipantsSQL + `::text,'[]'),
 ARRAY(SELECT p.address FROM activity_participant p WHERE p.activity_id=a.id AND p.role='from' AND p.address IS NOT NULL ORDER BY p.address),
 ARRAY(SELECT p.address FROM activity_participant p WHERE p.activity_id=a.id AND p.role='to' AND p.address IS NOT NULL ORDER BY p.address),
 ARRAY(SELECT p.address FROM activity_participant p WHERE p.activity_id=a.id AND p.role IN ('cc','bcc') AND p.address IS NOT NULL ORDER BY p.address),
 a.audience,a.audience_reason,i.verdict_status,
 EXISTS(SELECT 1 FROM activity_reply_verdict_history h WHERE h.activity_id=a.id AND h.is_human),
 EXISTS(SELECT 1 FROM activity_link l WHERE l.activity_id=a.id AND l.relevance_source='human'),
 EXISTS(SELECT 1 FROM activity t WHERE t.source_activity_id=a.id AND t.kind='task'),
 EXISTS(SELECT 1 FROM activity_request_settlement s WHERE s.request_activity_id=a.id),
 ` + readerSetAsideSQL("i.user_id", "false") + `
 FROM activity a JOIN capture_import i ON i.activity_id=a.id AND i.user_id=@reader
 CROSS JOIN LATERAL (
 SELECT CASE WHEN count(*)=1 THEN min(c.id::text) END id,
 jsonb_agg(jsonb_build_array(c.id,c.generation,c.mail_posture,c.status,c.account_bound_at) ORDER BY c.id) settings
 FROM capture_connection c WHERE c.user_id=i.user_id AND ` + storekit.MailboxMarkSQL("c") + `=ANY(i.delivered_by)
 ) mailbox
 WHERE a.id=@id AND a.kind='email' AND a.restricted_at IS NULL AND a.archived_at IS NULL`
	if write {
		query += " FOR UPDATE OF a,i"
	}
	return query
}

// MailSnapshot joins reader decisions with live access and task facts from their owners.
type MailSnapshot struct {
	ImportID                            ids.UUID
	SetAside, Settled                   bool
	Label, Owed, Ask                    string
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
	err := tx.QueryRow(ctx, mailAssessmentSQL(write), args).Scan(&snapshot.ImportID, &snapshot.SourceVersion, &s.At, &s.Subject, &s.Body, &s.BodyState, &s.Mailbox, &received,
		&sender.machine, &sender.authenticated, &envelope.List, &envelope.VerifiedSender, &s.SourceRevision, &snapshot.Label, &snapshot.Owed, &snapshot.Ask, &snapshot.ReviewedOwed, &s.OwnerRevision, &s.DocumentRevision, &s.ParticipantRevision,
		&envelope.From, &envelope.To, &envelope.Copies, &snapshot.Audience, &reason, &status, &snapshot.HumanReply, &snapshot.HumanLink, &snapshot.ExistingWork, &snapshot.Settled, &snapshot.SetAside)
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
		s.DocumentState = "unread"
	}
	err = earlierMailTx(ctx, tx, id, &s)
	if err != nil {
		return snapshot, err
	}
	snapshot.Evidence, err = ProjectMail(s)
	if err != nil {
		return snapshot, err
	}
	snapshot.Hold = deref(reason)
	snapshot.PrivacyOrigin = privacyOrigin(snapshot.Hold, deref(status))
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

func earlierMailTx(ctx context.Context, tx pgx.Tx, id ids.UUID, source *MailSource) error {
	var prior ids.UUID
	err := tx.QueryRow(ctx, `SELECT prior.id FROM activity a JOIN activity prior ON `+ourOutboundInThisThread("prior", "a")+`
 WHERE a.id=@id AND a.occurred_precision='instant' AND prior.occurred_precision='instant'
 AND prior.occurred_at<a.occurred_at -- occurred_at raw: strict ordering of two instant messages
 ORDER BY prior.occurred_at DESC,prior.id DESC LIMIT 1`, pgx.StrictNamedArgs{"id": id}).Scan(&prior)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	err = auth.EnsureActivityContentVisibleLive(ctx, tx, prior)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var earlier EarlierMail
	err = tx.QueryRow(ctx, `SELECT occurred_at,jsonb_build_array(id,source_revision_seq,source_revision,body_completeness)::text,left(coalesce(body,''),4096)
 FROM activity WHERE id=@prior AND archived_at IS NULL AND restricted_at IS NULL AND body_completeness='complete'`, pgx.StrictNamedArgs{"prior": prior}).Scan(&earlier.At, &earlier.Revision, &earlier.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	source.Prior = &earlier
	return nil
}

type mailSenderFacts struct{ machine, authenticated bool }

func (sender mailSenderFacts) origin(role string) string {
	if sender.machine {
		return mailMachine
	}
	if role == "author" || (sender.authenticated && role == "direct") {
		return OriginHuman
	}
	return mailUnknown
}

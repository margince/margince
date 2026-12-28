// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// ReviewedReplyClassifier names a reply verdict an admin confirmed in a
// reviewed repair, in place of the model that predicted it.
const ReviewedReplyClassifier = "reviewed_repair"

// ReplyReviewCandidate is one judged mail bound to a complete source snapshot.
type ReplyReviewCandidate struct {
	Message UnlabeledMessage
	Verdict string
	// Pristine says a machine wrote the verdict and nobody has touched it since.
	Pristine         bool
	EvidenceComplete bool
	Snapshot         string
}

// ReplyReviewPageTx reads judged mail inside the reader's content scope.
func ReplyReviewPageTx(ctx context.Context, tx pgx.Tx, after ids.UUID, scope OwedReviewScope, limit, bodyLimit int) ([]ReplyReviewCandidate, error) {
	return replyReviewReadTx(ctx, tx, after, nil, scope, limit, bodyLimit)
}

// ReplyReviewTx rereads one reviewed mail through the preview projection.
func ReplyReviewTx(ctx context.Context, tx pgx.Tx, id ids.UUID, bodyLimit int) (ReplyReviewCandidate, error) {
	rows, err := replyReviewReadTx(ctx, tx, ids.Nil, &id, OwedReviewScope{}, 1, bodyLimit)
	if err != nil {
		return ReplyReviewCandidate{}, err
	}
	if len(rows) == 0 {
		return ReplyReviewCandidate{}, apperrors.ErrNotFound
	}
	return rows[0], nil
}

// ReplyReviewCountTx counts the mail a review of scope pages over. A review
// protects some of it without asking the model, so it is an upper bound.
func ReplyReviewCountTx(ctx context.Context, tx pgx.Tx, scope OwedReviewScope) (int64, error) {
	args := []any{}
	mail, err := replyReviewMailSQL(ctx, scope, func(value any) int { args = append(args, value); return len(args) })
	if err != nil {
		return 0, err
	}
	var n int64
	err = tx.QueryRow(ctx, `SELECT count(*) `+mail, args...).Scan(&n)
	return n, err
}

// replyReviewMailSQL selects the mail a review of scope may read, as activity a.
func replyReviewMailSQL(ctx context.Context, scope OwedReviewScope, arg func(any) int) (string, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return "", err
	}
	gate, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	return storekit.SQLf(`FROM activity a
 WHERE a.direction='inbound' AND a.kind='email' AND a.reply_verdict IS NOT NULL AND a.reply_verdict_at IS NOT NULL
 AND a.archived_at IS NULL AND a.hidden_at IS NULL AND (%s) AND %s AND NOT %s
 %s`, gate, auth.WorkspaceAudienceSQL("a"), auth.ActivityRestrictedSQL("a.id"), scope.SQL(arg)), nil
}

func replyReviewReadTx(ctx context.Context, tx pgx.Tx, after ids.UUID, exact *ids.UUID, scope OwedReviewScope, limit, bodyLimit int) ([]ReplyReviewCandidate, error) {
	args := []any{}
	arg := func(value any) int { args = append(args, value); return len(args) }
	mail, err := replyReviewMailSQL(ctx, scope, arg)
	if err != nil {
		return nil, err
	}
	reviewed := arg(ReviewedReplyClassifier)
	exactArg := arg(exact)
	query := storekit.SQLf(`SELECT a.id, a.kind, coalesce(a.channel_provider,''), coalesce(a.subject,''), coalesce(left(a.body,$%d),''), a.version,
 a.reply_verdict, encode(sha256(convert_to(jsonb_build_object('source',to_jsonb(a),
 'history',(SELECT coalesce(jsonb_agg(to_jsonb(h) ORDER BY h.id),'[]') FROM activity_reply_verdict_history h WHERE h.activity_id=a.id))::text,'UTF8')),'hex'),
 -- The native verdict and its audit share the transaction's now().
 EXISTS(SELECT 1 FROM audit_log proof WHERE proof.entity_type='activity' AND proof.entity_id=a.id
 AND proof.actor_type IN ('system','agent') AND proof.occurred_at=a.reply_verdict_at
 AND proof.after->>'reply_verdict'=a.reply_verdict)
 AND NOT EXISTS(SELECT 1 FROM audit_log human WHERE human.entity_type='activity' AND human.entity_id=a.id
 AND human.actor_type='human' AND human.occurred_at>=a.reply_verdict_at)
 AND EXISTS(SELECT 1 FROM activity_reply_verdict_history m WHERE m.activity_id=a.id AND NOT m.is_human
 AND m.verdict=a.reply_verdict AND m.decided_by=a.reply_verdict_by AND m.decided_at=a.reply_verdict_at
 AND NOT EXISTS(SELECT 1 FROM activity_reply_verdict_history later WHERE later.activity_id=a.id AND later.id>m.id))
 AND NOT EXISTS(SELECT 1 FROM activity_reply_verdict_history h WHERE h.activity_id=a.id AND (h.is_human OR h.decided_by=$%d))
 AND a.reply_verdict_by IS DISTINCT FROM $%d,
 `+provenance.MailBodyCompleteSQL("a")+`
 %s
 AND a.id>$%d AND ($%d::uuid IS NULL OR a.id=$%d)
 ORDER BY a.id LIMIT $%d`, arg(storedBodyReadRunes), reviewed, reviewed, mail,
		arg(after), exactArg, exactArg, arg(min(max(limit, 1), 25)))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReplyReviewCandidate, error) {
		item := ReplyReviewCandidate{Message: UnlabeledMessage{Inbound: true}}
		m := &item.Message
		err := row.Scan(&m.ID, &m.Kind, &m.ChannelProvider, &m.Subject, &m.Body, &m.Version, &item.Verdict, &item.Snapshot, &item.Pristine, &item.EvidenceComplete)
		m.Body = ClassifyBody(m.Kind, m.Body, bodyLimit)
		return item, err
	})
}

const replyVerdictField = "reply_verdict"

// ApplyReviewedReplyVerdictTx replaces one machine-written reply verdict under
// ordered locks, with the history row and audit the original writer records.
func ApplyReviewedReplyVerdictTx(ctx context.Context, tx pgx.Tx, expected ReplyReviewCandidate, verdict, reason string, runID ids.UUID, bodyLimit int) (bool, error) {
	id := expected.Message.ID
	current, err := lockReplyForReview(ctx, tx, expected, bodyLimit)
	if err != nil || current.Verdict == verdict {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE activity SET reply_verdict=@verdict, reply_verdict_at=now(), reply_verdict_by=@by WHERE id=@id AND archived_at IS NULL`,
		pgx.NamedArgs{"id": id, "verdict": verdict, "by": ReviewedReplyClassifier})
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, apperrors.ErrConflict
	}
	if err := appendReplyVerdictHistory(ctx, tx, id, &verdict, ReviewedReplyClassifier, false); err != nil {
		return false, err
	}
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "update", "activity", id,
		map[string]any{replyVerdictField: current.Verdict},
		map[string]any{replyVerdictField: verdict, "reply_verdict_by": ReviewedReplyClassifier},
		map[string]any{"reviewed_classification": true, repairReasonField: reason, repairRunField: runID})
	if err != nil {
		return false, err
	}
	return true, storekit.EmitEvent(ctx, tx, auditID, id, eventsapi.PublicEventActivityUpdated{})
}

// lockReplyForReview authorises the write, locks the row and rereads it, so a
// change since the review is a conflict rather than an overwrite.
func lockReplyForReview(ctx context.Context, tx pgx.Tx, expected ReplyReviewCandidate, bodyLimit int) (ReplyReviewCandidate, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		return ReplyReviewCandidate{}, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return ReplyReviewCandidate{}, err
	}
	id := expected.Message.ID
	if err := auth.EnsureActivityWritable(ctx, tx, id); err != nil {
		return ReplyReviewCandidate{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM activity WHERE id=@id FOR UPDATE`, pgx.NamedArgs{"id": id}); err != nil {
		return ReplyReviewCandidate{}, err
	}
	current, err := ReplyReviewTx(ctx, tx, id, bodyLimit)
	if err != nil {
		return ReplyReviewCandidate{}, err
	}
	if !current.Pristine || !current.EvidenceComplete || current.Message.Version != expected.Message.Version || current.Snapshot != expected.Snapshot || current.Verdict != expected.Verdict {
		return ReplyReviewCandidate{}, apperrors.ErrConflict
	}
	return current, nil
}

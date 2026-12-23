// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// The attention label keeps no author record of its own, and a human cannot
// write it. A reviewed rewrite therefore treats every label as protected unless
// the record proves a machine wrote it and nothing has touched it since:
//
//   - a native label written in one transaction with a reply verdict, shown by a
//     machine history row and a machine audit entry at the label's own time, or
//   - a label a reviewed rewrite wrote, shown by that rewrite's audit entry.
//
// A rewrite records an audit entry with the before image, so the next review can
// prove the label it wrote. The classifier's own label write stays unaudited.

const (
	captureLabelField = "capture_label"
	repairReasonField = "repair_reason"
	repairRunField    = "repair_run"
)

// ReviewedLabelEvidence marks the audit entry of a reviewed label rewrite.
const ReviewedLabelEvidence = "reviewed_label"

// LabelReviewCandidate is one labelled mail bound to a complete source snapshot.
type LabelReviewCandidate struct {
	Message UnlabeledMessage
	Label   string
	// Pristine says the record proves a machine wrote the label and nothing has
	// touched it since.
	Pristine         bool
	EvidenceComplete bool
	Snapshot         string
}

// LabelReviewPageTx reads labelled mail inside the reader's content scope.
func LabelReviewPageTx(ctx context.Context, tx pgx.Tx, after ids.UUID, scope OwedReviewScope, limit, bodyLimit int) ([]LabelReviewCandidate, error) {
	return labelReviewReadTx(ctx, tx, after, nil, scope, limit, bodyLimit)
}

// LabelReviewTx rereads one reviewed mail through the preview projection.
func LabelReviewTx(ctx context.Context, tx pgx.Tx, id ids.UUID, bodyLimit int) (LabelReviewCandidate, error) {
	rows, err := labelReviewReadTx(ctx, tx, ids.Nil, &id, OwedReviewScope{}, 1, bodyLimit)
	if err != nil {
		return LabelReviewCandidate{}, err
	}
	if len(rows) == 0 {
		return LabelReviewCandidate{}, apperrors.ErrNotFound
	}
	return rows[0], nil
}

func labelReviewReadTx(ctx context.Context, tx pgx.Tx, after ids.UUID, exact *ids.UUID, scope OwedReviewScope, limit, bodyLimit int) ([]LabelReviewCandidate, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{}
	arg := func(value any) int { args = append(args, value); return len(args) }
	gate, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	private, err := privateMailRequests(ctx, tx)
	if err != nil {
		return nil, err
	}
	exactArg, scopeIDs := arg(exact), arg(scope.IDs)
	from, to := fmt.Sprintf("$%d::timestamptz", arg(scope.From)), fmt.Sprintf("$%d::timestamptz", arg(scope.To))
	window := fmt.Sprintf("AND (%s IS NULL OR %s) AND (%s IS NULL OR %s)", from, occurredday.FromSQL("a", from), to, occurredday.BeforeSQL("a", to))
	query := storekit.SQLf(`SELECT a.id, a.kind, coalesce(a.channel_provider,''), coalesce(a.subject,''), coalesce(left(a.body,$%d),''), a.version,
 coalesce(a.direction='inbound',false), a.capture_label,
 encode(sha256(convert_to(to_jsonb(a)::text,'UTF8')),'hex'),
 -- A native label and its reply verdict share the transaction's now().
 (EXISTS(SELECT 1 FROM activity_reply_verdict_history m WHERE m.activity_id=a.id AND NOT m.is_human AND m.decided_at=a.capture_labeled_at)
 AND EXISTS(SELECT 1 FROM audit_log proof WHERE proof.entity_type='activity' AND proof.entity_id=a.id
 AND proof.actor_type IN ('system','agent') AND proof.occurred_at=a.capture_labeled_at AND proof.after ? 'reply_verdict')
 OR EXISTS(SELECT 1 FROM audit_log proof WHERE proof.entity_type='activity' AND proof.entity_id=a.id
 AND proof.actor_type IN ('human','agent') AND proof.occurred_at=a.capture_labeled_at
 AND proof.after->>'capture_label'=a.capture_label AND proof.evidence->>'%s'='true')),
 `+provenance.MailBodyCompleteSQL("a")+`
 FROM activity a
 WHERE a.kind='email' AND a.capture_label IS NOT NULL AND a.capture_labeled_at IS NOT NULL
 AND a.archived_at IS NULL AND (%s) AND %s AND NOT %s
 AND a.id>$%d AND ($%d::uuid IS NULL OR a.id=$%d)
 AND (coalesce(cardinality($%d::uuid[]),0)=0 OR a.id=ANY($%d::uuid[]))
 %s
 ORDER BY a.id LIMIT $%d`, arg(storedBodyReadRunes), ReviewedLabelEvidence, gate, judgeableAudienceSQL("a", private), auth.ActivityRestrictedSQL("a.id"),
		arg(after), exactArg, exactArg, scopeIDs, scopeIDs, window, arg(min(max(limit, 1), 25)))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LabelReviewCandidate, error) {
		var item LabelReviewCandidate
		m := &item.Message
		err := row.Scan(&m.ID, &m.Kind, &m.ChannelProvider, &m.Subject, &m.Body, &m.Version, &m.Inbound, &item.Label, &item.Snapshot, &item.Pristine, &item.EvidenceComplete)
		m.Body = ClassifyBody(m.Kind, m.Body, bodyLimit)
		return item, err
	})
}

// ApplyReviewedLabelTx replaces one provably machine-written label under an
// ordered lock, with an audit entry that holds the old label.
func ApplyReviewedLabelTx(ctx context.Context, tx pgx.Tx, expected LabelReviewCandidate, label, reason string, runID ids.UUID, bodyLimit int) (bool, error) {
	id := expected.Message.ID
	current, err := lockLabelForReview(ctx, tx, expected, bodyLimit)
	if err != nil || current.Label == label {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE activity SET capture_label=@next, capture_labeled_at=now() WHERE id=@id AND capture_label=@before AND archived_at IS NULL`,
		pgx.NamedArgs{"id": id, "next": label, "before": current.Label})
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, apperrors.ErrConflict
	}
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "update", "activity", id,
		map[string]any{captureLabelField: current.Label},
		map[string]any{captureLabelField: label},
		map[string]any{ReviewedLabelEvidence: true, repairReasonField: reason, repairRunField: runID})
	if err != nil {
		return false, err
	}
	return true, storekit.EmitEvent(ctx, tx, auditID, id, crmcontracts.PublicEventActivityUpdated{})
}

//nolint:dupl // The reply review locks the same way for another column.
func lockLabelForReview(ctx context.Context, tx pgx.Tx, expected LabelReviewCandidate, bodyLimit int) (LabelReviewCandidate, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		return LabelReviewCandidate{}, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return LabelReviewCandidate{}, err
	}
	id := expected.Message.ID
	if err := auth.EnsureActivityWritable(ctx, tx, id); err != nil {
		return LabelReviewCandidate{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM activity WHERE id=@id FOR UPDATE`, pgx.NamedArgs{"id": id}); err != nil {
		return LabelReviewCandidate{}, err
	}
	current, err := LabelReviewTx(ctx, tx, id, bodyLimit)
	if err != nil {
		return LabelReviewCandidate{}, err
	}
	if !current.Pristine || !current.EvidenceComplete || current.Message.Version != expected.Message.Version || current.Snapshot != expected.Snapshot || current.Label != expected.Label {
		return LabelReviewCandidate{}, apperrors.ErrConflict
	}
	return current, nil
}

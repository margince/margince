// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// QueueMail opts new imports into the local queue without scheduling older rows.
var QueueMail = config.Define(config.Spec[bool]{
	Key: "capture.queue_mail", Env: "MARGINCE_CAPTURE_QUEUE_MAIL", Roles: []config.Role{config.RoleAPI, config.RoleWorker}, Type: config.Bool, Default: config.Some(false),
	Doc: "Check new email for each reader. Turn off to pause. Turn on the model check separately.",
})

// AssessMail is separate from queuing so an operator can keep local assessment during a rollback.
var AssessMail = config.Define(config.Spec[bool]{
	Key: "capture.assess_mail", Env: "MARGINCE_CAPTURE_ASSESS_MAIL", Roles: []config.Role{config.RoleWorker}, Type: config.Bool, Default: config.Some(false),
	Doc: "Check queued mail for each reader with both models. Requires the mail queue and both model bindings.",
})

const mailDigestArg = "digest"

// ModelAssessmentEnabled requires separate consent to use the model on queued mail.
func ModelAssessmentEnabled(ctx context.Context) bool { return config.Enabled(ctx, AssessMail) }

// MailQueueEnabled lets the worker pause without discarding checkpoints.
func MailQueueEnabled(ctx context.Context) bool { return config.Enabled(ctx, QueueMail) }

// MailLease binds a checkpoint to one claim so a late worker cannot retire its replacement.
type MailLease struct {
	Activity, Reader ids.UUID
	Imported, Until  time.Time
}

// ClaimOwnerMail prioritizes recent imports and takes turns across readers.
func ClaimOwnerMail(ctx context.Context, tx pgx.Tx) ([]MailLease, error) {
	rows, err := tx.Query(ctx, `
WITH ranked AS (
 SELECT id,mail_due_at, coalesce(provider_received_at,source_occurred_at) >= imported_at-interval '24 hours' AS live,
 row_number() OVER (PARTITION BY user_id ORDER BY
 (coalesce(provider_received_at,source_occurred_at) >= imported_at-interval '24 hours') DESC NULLS LAST,mail_due_at,id) AS turn
 FROM capture_import WHERE mail_due_at<=now() AND user_id IS NOT NULL
), chosen AS (
 SELECT i.id FROM ranked r JOIN capture_import i USING(id) WHERE i.mail_due_at<=now()
 ORDER BY r.live DESC NULLS LAST,r.turn,r.mail_due_at,i.id LIMIT 32 FOR UPDATE OF i SKIP LOCKED
)
UPDATE capture_import i SET mail_due_at=now()+interval '5 minutes'
FROM chosen WHERE i.id=chosen.id
RETURNING i.activity_id,i.user_id,i.imported_at,i.mail_due_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MailLease])
}

// Checkpoint delays unfinished work and retires only the matching claim.
func (l MailLease) Checkpoint(ctx context.Context, tx pgx.Tx, done bool) error {
	_, err := tx.Exec(ctx, `UPDATE capture_import SET mail_due_at=CASE WHEN NOT @finished THEN
 now()+greatest(interval '5 minutes',least(interval '24 hours',(now()-imported_at)/2)) END
 WHERE activity_id=@mailID AND user_id=@reader AND mail_due_at=@lease`, pgx.StrictNamedArgs{"mailID": l.Activity, "reader": l.Reader, "lease": l.Until, "finished": done})
	return err
}

// Settling the thread can change earlier evidence after an assessment finished.
// Replace active leases too, so a late checkpoint cannot retire the fresh work.
func refreshOwnerMailTx(ctx context.Context, tx pgx.Tx, thread string, reader ids.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE capture_import i SET mail_due_at=now()
 FROM activity a
 WHERE a.id=i.activity_id AND a.kind='email' AND a.thread_key=@mailThread AND i.user_id=@reader
 AND a.archived_at IS NULL AND a.restricted_at IS NULL
 AND (i.mail_due_at>now() OR (i.mail_due_at IS NULL AND EXISTS (
     SELECT 1 FROM activity_mail_assessment m WHERE m.activity_id=a.id
       AND m.reader_id=i.user_id AND m.work_origin='machine')))`,
		pgx.StrictNamedArgs{"mailThread": thread, "reader": reader})
	return err
}

// ReserveReview spends at most one model pass on a reader's revision, even
// after a lost checkpoint. A replacement lease cannot use an old worker's slot.
func (l MailLease) ReserveReview(ctx context.Context, tx pgx.Tx, digest string) (bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE capture_import SET mail_review_digest=@digest
 WHERE activity_id=@mailID AND user_id=@reader AND mail_due_at=@lease AND mail_due_at>now()
 AND mail_review_digest IS DISTINCT FROM @digest`, pgx.StrictNamedArgs{"mailID": l.Activity, "reader": l.Reader, "lease": l.Until, mailDigestArg: digest})
	if err != nil || tag.RowsAffected() == 1 {
		return err == nil, err
	}
	var spent bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM capture_import WHERE activity_id=@mailID AND user_id=@reader
 AND mail_due_at=@lease AND mail_due_at>now() AND mail_review_digest=@digest)`, pgx.StrictNamedArgs{"mailID": l.Activity, "reader": l.Reader, "lease": l.Until, mailDigestArg: digest}).Scan(&spent); err != nil {
		return false, err
	}
	if !spent {
		return false, apperrors.ErrConflict
	}
	return false, nil
}

// ReleaseReview is only for a refusal before the first provider call.
func (l MailLease) ReleaseReview(ctx context.Context, tx pgx.Tx, digest string) error {
	_, err := tx.Exec(ctx, `UPDATE capture_import SET mail_review_digest=NULL
 WHERE activity_id=@mailID AND user_id=@reader AND mail_due_at=@lease AND mail_review_digest=@digest`, pgx.StrictNamedArgs{"mailID": l.Activity, "reader": l.Reader, "lease": l.Until, mailDigestArg: digest})
	return err
}

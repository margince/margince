// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// QueueMail opts new imports into the local queue without scheduling older rows.
var QueueMail = config.Define(config.Spec[bool]{
	Key: "capture.queue_mail", Env: "MARGINCE_CAPTURE_QUEUE_MAIL", Roles: []config.Role{config.RoleAPI, config.RoleWorker}, Type: config.Bool, Default: config.Some(false),
	Doc: "Check new email for each reader. Turn off to pause. Turn on the model check separately.",
})

// AssessMail is separate from queuing so an operator can keep local assessment during a rollback.
var AssessMail = config.Define(config.Spec[bool]{
	Key: "capture.assess_mail", Env: "MARGINCE_CAPTURE_ASSESS_MAIL", Roles: []config.Role{config.RoleAPI, config.RoleWorker}, Type: config.Bool, Default: config.Some(false),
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

// MailPressure leaves connections for interactive work.
func MailPressure(db *database.DB) bool {
	s := db.Pool().Stat()
	return s.AcquiredConns()*5 >= s.MaxConns()*4
}

// DueOwnerMail releases the page locks before any reader work starts.
func DueOwnerMail(ctx context.Context, db *database.DB, pressure func(*database.DB) bool) ([]MailLease, error) {
	if !MailQueueEnabled(ctx) || pressure(db) {
		return nil, nil
	}
	var leases []MailLease
	err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		leases, err = PendingOwnerMail(ctx, tx)
		return err
	})
	return leases, err
}

// PendingOwnerMail samples both ends of the due index. The oldest row
// gets a turn even under continuous live traffic. Park pre-existing archives
// outside the batch. Lock the activity too so a concurrent restore
// cannot be overwritten with an archive decision from an old snapshot.
func PendingOwnerMail(ctx context.Context, tx pgx.Tx) ([]MailLease, error) {
	const due = `SELECT id FROM capture_import WHERE mail_due_at<=now() AND user_id IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM mail_choice c WHERE c.user_id=capture_import.user_id AND NOT c.assess)`
	rows, err := tx.Query(ctx, `
WITH page AS (
 SELECT id,activity_id,user_id,imported_at,mail_due_at,
 coalesce(provider_received_at,source_occurred_at)>=imported_at-interval '24 hours' AS live
 FROM capture_import WHERE user_id IS NOT NULL AND id IN (
 (`+due+`
 ORDER BY mail_due_at,user_id LIMIT 64)
 UNION ALL
 (`+due+`
 ORDER BY mail_due_at DESC,user_id DESC LIMIT 64)
 ) AND mail_due_at<=now() FOR UPDATE SKIP LOCKED
), eligible AS (
 SELECT p.*,a.archived_at IS NULL AND a.restricted_at IS NULL AND a.hidden_at IS NULL AS active
 FROM page p JOIN activity a ON a.id=p.activity_id
 FOR SHARE OF a SKIP LOCKED
), park AS (
 UPDATE capture_import i SET mail_due_at=NULL,mail_waiting=true
 FROM eligible e WHERE i.id=e.id AND NOT e.active
), ranked AS (
 SELECT *,row_number() OVER (ORDER BY mail_due_at,id)=1 AS oldest,
 row_number() OVER (PARTITION BY user_id ORDER BY live DESC NULLS LAST,mail_due_at,id) AS turn
 FROM eligible WHERE active
)
SELECT activity_id,user_id,imported_at,mail_due_at FROM ranked
ORDER BY oldest DESC,live DESC NULLS LAST,turn,mail_due_at,id LIMIT 32`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MailLease])
}

// Claim starts the clock only when the worker is ready for this message.
func (l *MailLease) Claim(ctx context.Context, tx pgx.Tx) error {
	err := tx.QueryRow(ctx, `UPDATE capture_import SET mail_due_at=now()+interval '5 minutes'
 WHERE activity_id=@mailID AND user_id=@reader AND mail_due_at=@lease AND mail_due_at<=now()
 RETURNING mail_due_at`, l.args()).Scan(&l.Until)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrConflict
	}
	return err
}

func (l MailLease) args() pgx.StrictNamedArgs {
	return pgx.StrictNamedArgs{"mailID": l.Activity, readerArg: l.Reader, "lease": l.Until}
}

// MailDisposition distinguishes a timer from a wait for new evidence.
type MailDisposition int

// A zero disposition keeps the import eligible for a later attempt.
const (
	RetryMail MailDisposition = iota
	FinishMail
	WaitForMail
)

// Checkpoint rejects a lost claim so the local transaction rolls back its prediction.
func (l MailLease) Checkpoint(ctx context.Context, tx pgx.Tx, disposition MailDisposition) error {
	args := l.args()
	args["retry"], args["waiting"] = disposition == RetryMail, disposition == WaitForMail
	tag, err := tx.Exec(ctx, `UPDATE capture_import SET mail_waiting=@waiting,mail_due_at=CASE WHEN @retry THEN
 now()+greatest(interval '5 minutes',least(interval '24 hours',(now()-imported_at)/2)) END
 WHERE activity_id=@mailID AND user_id=@reader AND mail_due_at=@lease`, args)
	if err == nil && tag.RowsAffected() == 0 {
		return apperrors.ErrConflict
	}
	return err
}

// Privacy settlement also revisits completed machine work. The database
// trigger reschedule_pending_mail covers pending imports across all activity
// writers, including restores that never pass through thread settlement.
func refreshOwnerMailTx(ctx context.Context, tx pgx.Tx, thread string, reader ids.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE capture_import i SET mail_waiting=false,mail_due_at=now()
 FROM activity a
 WHERE a.id=i.activity_id AND a.kind='email' AND a.thread_key=@mailThread AND i.user_id=@reader
 AND a.archived_at IS NULL AND a.restricted_at IS NULL AND a.hidden_at IS NULL
 AND (i.mail_due_at>now() OR (i.mail_due_at IS NULL AND EXISTS (
     SELECT 1 FROM activity_mail_assessment m WHERE m.activity_id=a.id
       AND m.reader_id=i.user_id AND m.work_origin='machine')))`,
		pgx.StrictNamedArgs{"mailThread": thread, readerArg: reader})
	return err
}

// RefreshRepairedMailTx wakes existing machine assessments only. Later replies
// may have used the repaired message as evidence for the same mailbox.
func RefreshRepairedMailTx(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE capture_import i SET mail_waiting=false,mail_due_at=now()
 FROM activity a, activity repaired
 WHERE repaired.id=@id AND repaired.hidden_at IS NULL AND a.id=i.activity_id AND a.kind='email' AND a.hidden_at IS NULL
 AND a.archived_at IS NULL AND a.restricted_at IS NULL
 AND (i.mail_due_at IS NULL OR i.mail_due_at>now())
 AND (a.id=repaired.id OR (a.occurred_at>repaired.occurred_at -- occurred_at raw: match earlier mail at instant precision
 AND a.occurred_precision='instant' AND repaired.occurred_precision='instant'
 AND `+correspondence.ConversationSQL("repaired", "a")+`
 AND EXISTS (SELECT 1 FROM capture_import old WHERE old.activity_id=repaired.id
 AND old.user_id=i.user_id AND old.delivered_by && i.delivered_by)))
 AND EXISTS (SELECT 1 FROM activity_mail_assessment m WHERE m.activity_id=a.id
 AND m.reader_id=i.user_id AND m.work_origin='machine')`, pgx.StrictNamedArgs{"id": id})
	return err
}

// ReserveReview spends at most one model pass on a key, even after a lost checkpoint. The key
// names evidence and instructions. A replacement lease cannot use an old worker's slot.
func (l MailLease) ReserveReview(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	args := l.args()
	args[mailDigestArg] = key
	var reserved bool
	err := tx.QueryRow(ctx, `WITH held AS (
 SELECT id,mail_review_digest IS DISTINCT FROM @digest AS available FROM capture_import
 WHERE activity_id=@mailID AND user_id=@reader AND mail_due_at=@lease AND mail_due_at>now() FOR UPDATE
 ), reserved AS (
 UPDATE capture_import i SET mail_review_digest=@digest, mail_review_lease=@lease
 FROM held WHERE i.id=held.id AND held.available RETURNING i.id
 ) SELECT EXISTS(SELECT FROM reserved) FROM held`, args).Scan(&reserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, apperrors.ErrConflict
	}
	return reserved, err
}

// ReleaseReview invalidates a replacement that may already have seen
// the unused reservation as spent. Its late checkpoint must not hide the retry.
func (l MailLease) ReleaseReview(ctx context.Context, tx pgx.Tx, key string) error {
	args := l.args()
	args[mailDigestArg] = key
	_, err := tx.Exec(ctx, `UPDATE capture_import SET mail_review_digest=NULL,mail_review_lease=NULL,
 mail_due_at=CASE WHEN NOT mail_waiting AND mail_due_at IS DISTINCT FROM @lease THEN now() ELSE mail_due_at END
 WHERE activity_id=@mailID AND user_id=@reader AND mail_review_lease=@lease AND mail_review_digest=@digest`, args)
	return err
}

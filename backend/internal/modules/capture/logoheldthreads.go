// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Threads an ordinary answer left closed because the mail carried a signature
// logo. The data task that opens them asks no model, so a thread opens only
// when the stored facts leave the logo as the sole reason. Any doubt holds.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// logoHeldSQL selects the questions worth inspecting: unsure on a confident
// opening answer, about a classified mailbox's mail that has a small image. An
// answer older than its row was copied from another thread's question.
var logoHeldSQL = `
	  FROM capture_thread_verdict v
	 WHERE v.status = @unsure AND v.kind = @opening
	   AND v.confidence >= @floor::numeric AND v.confidence <= 1
	   AND v.resolved_at >= v.created_at
	   AND EXISTS (SELECT 1 FROM capture_connection c
	                WHERE c.user_id = v.user_id AND c.mail_posture = @classified)
	   AND EXISTS (SELECT 1 FROM attachment logo
	                WHERE logo.entity_type = 'activity' AND logo.entity_id = v.first_activity_id
	                  AND logo.byte_size > 0 AND ` + storekit.SmallImageSQL("logo") + `)`

// LogoHeldRule is the classifier's opening answer, which the caller owns.
type LogoHeldRule struct {
	Kind  string
	Floor float64
	// Admits runs the verdict path's guards that ask no model.
	Admits func(PendingThread) bool
}

func (r LogoHeldRule) args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"unsure": VerdictUnsure, "opening": r.Kind, "floor": r.Floor,
		"classified": PostureClassified,
	}
}

// LogoHeldThread names one seat's question to inspect.
type LogoHeldThread struct {
	ID        ids.UUID
	ThreadKey string
	UserID    ids.UUID
}

// EstimateLogoHeldThreads counts the questions the data task would inspect.
func EstimateLogoHeldThreads(
	rule LogoHeldRule,
) func(context.Context, datatask.Querier, int64) (int64, bool, error) {
	return func(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
		if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
			return 0, false, err
		}
		args := rule.args()
		args["cap"] = maximum + 1
		var count int64
		err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT v.id `+logoHeldSQL+` LIMIT @cap) candidates`, args).Scan(&count)
		if err != nil {
			return 0, false, fmt.Errorf("capture: counting threads held for a logo: %w", err)
		}
		return min(count, maximum), count > maximum, nil
	}
}

// LogoHeldThreadsTx pages the candidate questions after `after`, by id.
func LogoHeldThreadsTx(
	ctx context.Context, tx pgx.Tx, rule LogoHeldRule, after ids.UUID, limit int,
) ([]LogoHeldThread, error) {
	args := rule.args()
	args["after"], args["page_size"] = after, limit
	rows, err := tx.Query(ctx, `SELECT v.id, v.thread_key, v.user_id `+logoHeldSQL+`
	   AND v.id > @after ORDER BY v.id LIMIT @page_size`, args)
	if err != nil {
		return nil, fmt.Errorf("capture: paging threads held for a logo: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LogoHeldThread])
	if err != nil {
		return nil, fmt.Errorf("capture: paging threads held for a logo: %w", err)
	}
	return out, nil
}

// logoThreadMessage is one of the seat's messages on a candidate thread.
type logoThreadMessage struct {
	id                             ids.UUID
	kind, subject, body, from      string
	posture                        string
	barred, restricted, whole, old bool
	// alwaysHeld mail came through a mailbox no answer may open.
	alwaysHeld bool
}

// OpenLogoHeldThreadTx clears one candidate when signature logos were the sole
// reason it stayed closed, and answers the messages whose audience to
// recompute. The caller holds the thread's key locks.
func (s *ThreadVerdictStore) OpenLogoHeldThreadTx(
	ctx context.Context, tx pgx.Tx, rule LogoHeldRule, candidate LogoHeldThread,
) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	if err := LockThreadHoldTx(ctx, tx, candidate.ThreadKey); err != nil {
		return nil, err
	}
	args := rule.args()
	args["id"], args["thread"] = candidate.ID, candidate.ThreadKey
	var judged ids.UUID
	var seen []string
	err := tx.QueryRow(ctx, `SELECT v.first_activity_id, v.seen_addresses `+logoHeldSQL+`
	   AND v.id = @id AND v.thread_key = @thread FOR UPDATE OF v`, args).Scan(&judged, &seen)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("capture: locking a thread held for a logo: %w", err)
	}
	messages, err := logoThreadMessagesTx(ctx, tx, candidate)
	if err != nil || len(messages) > threadSiblingBatch {
		return nil, err
	}
	at := slices.IndexFunc(messages, func(m logoThreadMessage) bool { return m.id == judged })
	if at < 0 || !addressWasSeen(messages[at].from, seen) {
		return nil, nil
	}
	changed, err := changedSinceAskedTx(ctx, tx, candidate.ID, judged)
	if err != nil || changed {
		return nil, err
	}
	sole, err := onlyLogosHeldTx(ctx, tx, rule, messages[at], messages)
	if err != nil || !sole {
		return nil, err
	}
	return s.openLogoHeldTx(ctx, tx, rule, candidate, judged, seen, messages)
}

// logoThreadMessagesTx reads and locks the seat's messages on the thread. The
// row lock also holds off new files through their activity foreign key.
func logoThreadMessagesTx(ctx context.Context, tx pgx.Tx, candidate LogoHeldThread) ([]logoThreadMessage, error) {
	// whole: the claim's preview was all the text, whichever review policy it read under.
	rows, err := tx.Query(ctx, `
		SELECT a.id, a.kind, coalesce(a.subject, ''), coalesce(a.body, ''), coalesce(a.counterparty_email, ''),
		       coalesce(i.posture_at_import, ''), `+barredMailSQL("a")+`, a.restricted_at IS NOT NULL,
		       (`+reviewableMailSQL()+` AND length(a.body) <= $4), a.archived_at IS NOT NULL,
		       coalesce(i.posture_at_import, '') = $5 OR EXISTS (SELECT 1 FROM capture_connection c
		          WHERE c.user_id = i.user_id AND c.mail_posture = $5
		            AND (cardinality(i.delivered_by) = 0 OR EXISTS (SELECT 1 FROM unnest(i.delivered_by) AS d(mark)
		                  WHERE split_part(d.mark, ':', 1) = `+storekit.MailboxSQL("c")+`)))
		  FROM activity a
		  JOIN capture_import i ON i.activity_id = a.id AND i.user_id = $2
		 WHERE a.thread_key = $1
		 ORDER BY a.id
		 LIMIT $3
		   FOR UPDATE OF a`, candidate.ThreadKey, candidate.UserID, threadSiblingBatch+1, MaxCapturedBodyChars, PostureHeld)
	if err != nil {
		return nil, fmt.Errorf("capture: reading a thread held for a logo: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (logoThreadMessage, error) {
		var m logoThreadMessage
		err := r.Scan(&m.id, &m.kind, &m.subject, &m.body, &m.from, &m.posture,
			&m.barred, &m.restricted, &m.whole, &m.old, &m.alwaysHeld)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("capture: reading a thread held for a logo: %w", err)
	}
	return out, nil
}

// The keys an audit row files a change of audience under.
const (
	auditedAudience       = "audience"
	auditedAudienceReason = "audience_reason"
)

// judgementKeys are the audited fields no verdict reads as text. Any other
// audited change to the judged mail may have changed what was read.
var judgementKeys = []string{
	auditedAudience, auditedAudienceReason, "owed_ask", "owed_verdict", "owed_verdict_at", "owed_verdict_ruleset",
	"reply_verdict", "reply_verdict_by",
}

// changedSinceAskedTx says whether the judged mail or its files changed after
// it was asked about. That is after the question, or after the mail itself when
// the question moved to a later reply. A write in that same transaction is its
// capture. Times are transaction starts, so a writer that began up to an hour
// earlier may still have committed after the model read the mail.
func changedSinceAskedTx(ctx context.Context, tx pgx.Tx, question, judged ids.UUID) (bool, error) {
	var changed bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM audit_log t
		                WHERE t.entity_type = 'activity' AND t.entity_id = $2 AND t.action <> 'create'
		                  AND t.occurred_at > asked.at - interval '1 hour' AND t.occurred_at <> asked.at
		                  AND (t.action <> 'activity_relink' OR t.evidence ->> 'reason' LIKE 'own\_address\_%')
		                  AND (coalesce(t.before, '{}') || coalesce(t.after, '{}')) - $3::text[] <> '{}')
		    OR EXISTS (SELECT 1 FROM attachment at
		                WHERE at.entity_type = 'activity' AND at.entity_id = $2 AND at.created_at > asked.at)
		  FROM capture_thread_verdict v JOIN activity a ON a.id = $2,
		       LATERAL (SELECT greatest(v.created_at, a.created_at) AS at) asked
		 WHERE v.id = $1`, question, judged, judgementKeys).Scan(&changed)
	if err != nil {
		return false, fmt.Errorf("capture: asking whether a judged mail changed: %w", err)
	}
	return changed, nil
}

// onlyLogosHeldTx says whether nothing but signature logos can have kept the
// judged mail closed, over every message of the thread.
func onlyLogosHeldTx(
	ctx context.Context, tx pgx.Tx, rule LogoHeldRule, judged logoThreadMessage, messages []logoThreadMessage,
) (bool, error) {
	if judged.old || judged.posture != PostureClassified || !judged.whole {
		return false, nil
	}
	activities := make([]ids.UUID, 0, len(messages))
	for _, m := range messages {
		if m.kind != kindEmail || m.barred || m.restricted || m.alwaysHeld {
			return false, nil
		}
		activities = append(activities, m.id)
	}
	names, logos, err := threadLogosTx(ctx, tx, activities, judged.id)
	if err != nil || !logos {
		return false, err
	}
	for _, m := range messages {
		read := PendingThread{ActivityID: m.id, Subject: m.subject, Body: m.body}
		if m.id == judged.id {
			read.Attachments = names
		}
		if !rule.Admits(read) {
			return false, nil
		}
	}
	return true, nil
}

// threadLogosTx answers whether every file of the messages is a stored, live
// signature logo and the judged message has one, and names the judged files.
// A file that is gone, withheld or anything else may have held the thread.
//
// The files are locked by a statement of their own. One that waited for a
// writer would still read the old facts in its subqueries.
func threadLogosTx(ctx context.Context, tx pgx.Tx, activities []ids.UUID, judged ids.UUID) ([]string, bool, error) {
	if _, err := tx.Exec(ctx, `SELECT id FROM attachment
		 WHERE entity_type = 'activity' AND entity_id = ANY($1) ORDER BY id FOR SHARE`, activities); err != nil {
		return nil, false, fmt.Errorf("capture: locking a thread's files: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT at.entity_id, at.filename, coalesce(at.content_type, ''), coalesce(at.byte_size, 0),
		       `+storekit.CapturedMailPartSQL("at")+`,
		       at.archived_at IS NULL AND at.storage_key <> '' AND NOT at.bytes_withheld
		  FROM attachment at
		 WHERE at.entity_type = 'activity' AND at.entity_id = ANY($1)
		 ORDER BY at.filename, at.id`, activities)
	if err != nil {
		return nil, false, fmt.Errorf("capture: reading a thread's files: %w", err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var on ids.UUID
		var f ThreadDocument
		var live bool
		if err := rows.Scan(&on, &f.Filename, &f.ContentType, &f.ByteSize, &f.InMail, &live); err != nil {
			return nil, false, fmt.Errorf("capture: reading a thread's files: %w", err)
		}
		if !live || !f.signatureLogo() {
			return nil, false, nil
		}
		if on == judged {
			names = append(names, f.Filename)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("capture: reading a thread's files: %w", err)
	}
	return names, len(names) > 0, nil
}

// openLogoHeldTx puts the thread back where its answer found it and applies
// that answer to the judged mail. Each reply waits for its own check, because
// the stored answer does not say whether a reply once got a worse one.
func (s *ThreadVerdictStore) openLogoHeldTx(
	ctx context.Context, tx pgx.Tx, rule LogoHeldRule, candidate LogoHeldThread,
	judged ids.UUID, seen []string, messages []logoThreadMessage,
) ([]ids.UUID, error) {
	activities := make([]ids.UUID, 0, len(messages))
	for _, m := range messages {
		activities = append(activities, m.id)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE capture_import SET verdict_status = $3, verdict_reason = NULL
		 WHERE user_id = $1 AND activity_id = ANY($2) AND verdict_status = $4`,
		candidate.UserID, activities, VerdictPending, VerdictUnsure); err != nil {
		return nil, fmt.Errorf("capture: reopening the messages held for a logo: %w", err)
	}
	cleared, err := tx.Exec(ctx, `
		UPDATE capture_thread_verdict
		   SET status = $2, resolved_at = now(), reader_refreshed_at = NULL, updated_at = now()
		 WHERE id = $1 AND status = $3`, candidate.ID, threadverdict.Cleared, VerdictUnsure)
	if err != nil {
		return nil, fmt.Errorf("capture: clearing a thread held for a logo: %w", err)
	}
	if cleared.RowsAffected() != 1 {
		return nil, fmt.Errorf("capture: thread question %s was answered while its row was locked", candidate.ID)
	}
	row := PendingThread{ThreadKey: candidate.ThreadKey, UserID: candidate.UserID, ActivityID: judged}
	if err := s.RecordOutcomeTx(ctx, tx, row, VerdictCleared, rule.Kind); err != nil {
		return nil, err
	}
	if _, err := s.settleWholeThreadTx(ctx, tx, row.ThreadKey, row.UserID, VerdictCleared, rule.Kind, seen, true); err != nil {
		return nil, err
	}
	return activities, nil
}

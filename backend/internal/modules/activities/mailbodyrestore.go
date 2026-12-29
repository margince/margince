// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// rulesetColumn names the verdict's ruleset in the audit images.
const rulesetColumn = "owed_verdict_ruleset"

// MailBodyRestoration is a mail body re-derived from its stored original, and
// the row it was derived for as it was read.
//
// Subject is the subject re-derived from the same original, or nil to leave the
// stored one. A subject only arrives from a parser that read the charset the
// message declared, so it is written under the same guards as the body.
type MailBodyRestoration struct {
	Activity     ids.UUID
	Version      int64
	StoredBody   string
	Body         string
	Completeness string
	Subject      *string
}

// restoredImage is the trail's after image. The text itself stays out of it, as
// at capture: the trail records which text was re-derived, not what it says.
func restoredImage(completeness string, ruleset *string, subjectRedecoded bool) map[string]any {
	image := map[string]any{
		"body_completeness": completeness, rulesetColumn: ruleset, "body_restored": true,
	}
	if subjectRedecoded {
		image["subject_redecoded"] = true
	}
	return image
}

// mailTextIsTheirsSQL declines a row whose text a member ever edited. The keys
// are the columns this write touches: a member who rewrote the subject owns it
// just as one who rewrote the body does.
func mailTextIsTheirsSQL(withSubject bool) string {
	keys := "edit.after ? 'body' OR edit.before ? 'body'"
	if withSubject {
		keys += " OR edit.after ? 'subject' OR edit.before ? 'subject'"
	}
	return `NOT EXISTS (SELECT 1 FROM audit_log edit
	         WHERE edit.entity_type = 'activity' AND edit.entity_id = a.id AND edit.actor_type = 'human'
	           AND (` + keys + `))`
}

// RestoreMailBodyTx writes a mail body re-derived from its stored original.
// It writes nothing when the row changed since it was read, or when a member
// ever edited its body: that text is theirs. The occurrence time stays, so the
// mail keeps its age. The language, the attention label, an automatic request
// verdict and any decline the models gave were read from the old text. The
// label, the language and both declines are cleared, and the verdict is
// re-judged.
func RestoreMailBodyTx(ctx context.Context, tx pgx.Tx, r MailBodyRestoration) (bool, *string, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, nil, err
	}
	if _, err := storekit.LockRow(ctx, tx, "activity", r.Activity, storekit.LiveOnly); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return false, nil, nil
		}
		return false, nil, err
	}
	ownEnd, err := restoredOwnEnd(ctx, tx, r)
	if err != nil {
		return false, nil, err
	}
	var before, after struct {
		completeness string
		ruleset      *string
	}
	var threadKey *string
	var replyCleared bool
	err = tx.QueryRow(ctx, `
		WITH old AS (SELECT body_completeness, owed_verdict_ruleset, reply_verdict FROM activity
		              WHERE id = $1 AND restricted_at IS NULL)
		UPDATE activity a SET body = $2, body_own_end = $7, closes_thread = NULL, body_completeness = $3, language = NULL,
		       -- A cleared label returns the row to the classify backlog. The stamp
		       -- goes with it: activity_capture_label_stamped holds the two together.
		       capture_label = NULL, capture_labeled_at = NULL,
		       -- A decline was given to the old text, and its stamp keeps the row
		       -- out of the backlog the cleared label returns it to.
		       `+declineStampsClearedWhen("true")+`,
		       -- The classifier's reply verdict judged the old text and is written
		       -- once, so it is cleared for the pass to judge again. A human's stays.
		       reply_verdict = CASE WHEN `+humanJudgedReplySQL+` THEN a.reply_verdict END,
		       reply_verdict_at = CASE WHEN `+humanJudgedReplySQL+` THEN a.reply_verdict_at END,
		       reply_verdict_by = CASE WHEN `+humanJudgedReplySQL+` THEN a.reply_verdict_by END,
		       subject = COALESCE($6, a.subject),
		       owed_verdict_ruleset = CASE WHEN `+humanReviewedOwedSQL("a")+` THEN a.owed_verdict_ruleset END
		  FROM old
		 WHERE a.id = $1 AND a.version = $4 AND a.body = $5
		   AND `+mailTextIsTheirsSQL(r.Subject != nil)+`
		RETURNING old.body_completeness, old.owed_verdict_ruleset, a.body_completeness, a.owed_verdict_ruleset, a.thread_key,
		          old.reply_verdict IS NOT NULL AND a.reply_verdict IS NULL`,
		r.Activity, r.Body, r.Completeness, r.Version, r.StoredBody, r.Subject,
		ownEnd).
		Scan(&before.completeness, &before.ruleset, &after.completeness, &after.ruleset, &threadKey, &replyCleared)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, fmt.Errorf("activities: restoring a mail body from its original: %w", err)
	}
	if err := recordReplyVerdictCleared(ctx, tx, r.Activity, replyCleared); err != nil {
		return false, nil, err
	}
	// The body itself stays out of the audit row, as at capture; the trail
	// records that it was restored and what that changed.
	image := restoredImage(after.completeness, after.ruleset, r.Subject != nil)
	if replyCleared {
		image["reply_verdict"] = nil
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "activity", r.Activity,
		map[string]any{"body_completeness": before.completeness, rulesetColumn: before.ruleset},
		image)
	if err != nil {
		return false, nil, err
	}
	touched := true
	if err := storekit.EmitEvent(ctx, tx, auditID, r.Activity, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{Body: &touched},
	}); err != nil {
		return false, nil, err
	}
	return true, threadKey, nil
}

// humanJudgedReplySQL is true when the newest reply verdict on the row a came
// from a human; a restore keeps that one.
const humanJudgedReplySQL = `COALESCE((SELECT h.is_human FROM activity_reply_verdict_history h
	WHERE h.activity_id = a.id ORDER BY h.decided_at DESC, h.id DESC LIMIT 1), false)`

// recordReplyVerdictCleared appends the restore's clear to the verdict
// history, so the history still ends in the row's current answer.
func recordReplyVerdictCleared(ctx context.Context, tx pgx.Tx, id ids.UUID, cleared bool) error {
	if !cleared {
		return nil
	}
	actor, ok := principal.Actor(ctx)
	if !ok {
		return errNoActorForCorrection
	}
	return appendReplyVerdictHistory(ctx, tx, id, nil, actor.ID, false)
}

// restoredOwnEnd is the stored end of the restored body under the subject the
// row keeps, which a forward prefix in it moves.
func restoredOwnEnd(ctx context.Context, tx pgx.Tx, r MailBodyRestoration) (*int, error) {
	subject := r.Subject
	if subject == nil {
		if err := tx.QueryRow(ctx, `SELECT subject FROM activity WHERE id = $1`, r.Activity).Scan(&subject); err != nil {
			return nil, fmt.Errorf("activities: reading the subject of %s for its own text: %w", r.Activity, err)
		}
	}
	return mailquote.OwnEnd(mailquote.MailKind, optional.OrEmpty(subject), &r.Body), nil
}

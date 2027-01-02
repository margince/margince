// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// RequireMailRevision prevents a previous verdict or contact from clearing unread mail.
var RequireMailRevision = config.Define(config.Spec[bool]{
	Key: "capture.check_mail_revisions", Env: "MARGINCE_CAPTURE_CHECK_MAIL_REVISIONS",
	Roles: []config.Role{config.RoleAPI, config.RoleWorker}, Type: config.Bool, Default: config.Some(true),
	Doc: "Require a separate privacy check for each new classified email, including replies from known senders.",
})

// CheckMailRevisions keeps import and confidentiality checks on the same policy.
func CheckMailRevisions(ctx context.Context) bool { return config.Enabled(ctx, RequireMailRevision) }

// The reader and the commit check must agree on the last character seen.
const mailPrivacyBodyChars = 16000

func reviewableMailSQL() string {
	return "a.kind='email' AND a.restricted_at IS NULL AND a.archived_at IS NULL" +
		" AND a.body_completeness='complete' AND length(trim(a.body))>0" +
		" AND length(a.body)<=" + strconv.Itoa(mailPrivacyBodyChars) + " AND coalesce(length(a.subject),0)<=" + strconv.Itoa(MaxCapturedSubjectChars)
}

func reviewBodySQL(ctx context.Context) string {
	preview := "left(a.body," + strconv.Itoa(MaxCapturedBodyChars) + ")"
	if CheckMailRevisions(ctx) {
		return "CASE WHEN " + reviewableMailSQL() + " THEN a.body ELSE " + preview + " END"
	}
	return preview
}

// A claim must still cover the complete message and every document at commit.
func mailRevisionSQL(activity string) string {
	return `(SELECT sha256(convert_to(jsonb_build_array(
 a.id,a.source_revision_seq,a.source_revision,a.subject,a.body,a.counterparty_email,
 ` + storekit.MailParticipantsSQL + `,` + storekit.MailDocumentsSQL + `
 )::text,'UTF8')) FROM activity a
 WHERE a.id=` + activity + ` AND ` + reviewableMailSQL() + `)`
}

// CheckedMailStatus vetoes clearance when the model saw a different revision.
func (t PendingThread) CheckedMailStatus(ctx context.Context, tx pgx.Tx, status string) (string, error) {
	if status != VerdictCleared || t.IsBurst() || !CheckMailRevisions(ctx) {
		return status, nil
	}
	if t.unreadRevision() || ExplicitlyConfidential(t.Subject) || t.HasSigningLink() {
		return VerdictUnsure, nil
	}
	if err := storekit.LockMeetingAttendeeChecks(ctx, tx, t.ActivityID); err != nil {
		return "", err
	}
	// A statement that waited for a writer can still see the old body in its subqueries.
	// FOR UPDATE also holds off new files through their activity foreign key.
	id := pgx.StrictNamedArgs{"id": t.ActivityID}
	locked, err := tx.Exec(ctx, `SELECT id FROM activity WHERE id=@id AND restricted_at IS NULL AND archived_at IS NULL FOR UPDATE`, id)
	if err != nil {
		return "", fmt.Errorf("lock message for privacy review: %w", err)
	}
	if locked.RowsAffected() != 1 {
		return VerdictUnsure, nil
	}
	if _, err = tx.Exec(ctx, `SELECT id FROM attachment WHERE entity_type='activity' AND entity_id=@id ORDER BY id FOR SHARE`, id); err != nil {
		return "", fmt.Errorf("lock message files for privacy review: %w", err)
	}
	var same bool
	err = tx.QueryRow(ctx, `SELECT coalesce(`+mailRevisionSQL("@id")+`=@revision,false)`, pgx.StrictNamedArgs{"id": t.ActivityID, "revision": t.mailRevision}).Scan(&same)
	if err != nil {
		return "", fmt.Errorf("recheck confidentiality evidence: %w", err)
	}
	if !same {
		return VerdictUnsure, nil
	}
	return status, nil
}

func claimRevisionSQL(ctx context.Context) string {
	if CheckMailRevisions(ctx) {
		return mailRevisionSQL("v.first_activity_id")
	}
	return "NULL::bytea"
}

// HasMailRevision excludes chat bursts and claims with only a body preview.
func (t PendingThread) HasMailRevision() bool { return !t.IsBurst() && len(t.mailRevision) > 0 }

func (t PendingThread) unreadRevision() bool {
	if len(t.mailRevision) == 0 || strings.TrimSpace(t.Body) == "" || t.DocumentsOmitted != 0 || len(t.Attachments) != len(t.Documents)+t.logos {
		return true
	}
	for _, d := range t.Documents {
		if d.Truncated || d.Unreadable || strings.TrimSpace(d.Excerpt) == "" {
			return true
		}
	}
	return false
}

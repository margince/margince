// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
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
	Roles: []config.Role{config.RoleAPI, config.RoleWorker}, Type: config.Bool, Default: config.Some(false),
	Doc: "Require a separate privacy check for each new classified email, including replies from known senders.",
})

// CheckMailRevisions keeps import and confidentiality checks on the same policy.
func CheckMailRevisions(ctx context.Context) bool { return config.Enabled(ctx, RequireMailRevision) }

// A claim must still cover the complete message and every document at commit.
func mailRevisionSQL(activity string) string {
	return `(SELECT sha256(convert_to(jsonb_build_array(
 a.id,a.source_revision_seq,a.source_revision,a.subject,a.body,a.counterparty_email,
 ` + storekit.MailParticipantsSQL + `,` + storekit.MailDocumentsSQL + `
 )::text,'UTF8')) FROM activity a
 WHERE a.id=` + activity + ` AND a.kind='email' AND a.restricted_at IS NULL AND a.archived_at IS NULL
 AND a.body_completeness='complete' AND length(trim(a.body))>0
 AND length(a.body)<=` + strconv.Itoa(MaxCapturedBodyChars) + ` AND coalesce(length(a.subject),0)<=` + strconv.Itoa(MaxCapturedSubjectChars) + `)`
}

// CheckedMailStatus vetoes clearance when the model saw a different revision.
func (t PendingThread) CheckedMailStatus(ctx context.Context, tx pgx.Tx, status string) (string, error) {
	if status != VerdictCleared || t.IsBurst() || !CheckMailRevisions(ctx) {
		return status, nil
	}
	if len(t.mailRevision) == 0 || strings.TrimSpace(t.Body) == "" || ExplicitlyConfidential(t.Subject) {
		return VerdictUnsure, nil
	}
	var same bool
	err := tx.QueryRow(ctx, `SELECT coalesce(`+mailRevisionSQL("locked.id")+`=@revision,false)
 FROM activity locked WHERE locked.id=@id FOR UPDATE OF locked`, pgx.StrictNamedArgs{"id": t.ActivityID, "revision": t.mailRevision}).Scan(&same)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !same {
		return VerdictUnsure, nil
	}
	if err != nil {
		return "", fmt.Errorf("recheck confidentiality evidence: %w", err)
	}
	return status, nil
}

func claimRevisionSQL(ctx context.Context) string {
	if CheckMailRevisions(ctx) {
		return mailRevisionSQL("v.first_activity_id")
	}
	return "NULL::bytea"
}

// UnreadRevision prevents truncated or missing documents from supporting disclosure.
func (t PendingThread) UnreadRevision(ctx context.Context) bool {
	if t.IsBurst() || !CheckMailRevisions(ctx) {
		return false
	}
	for _, d := range t.Documents {
		if d.Truncated {
			return true
		}
	}
	return len(t.Attachments) > len(t.Documents)
}

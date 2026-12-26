// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/retentionscope"
)

// eraseRequestReminders erases the reminder filed for a customer's request.
// It copies the mail's subject and quotes the sender's ask, so it is text of
// the message and goes with it. A held reminder keeps what its hold keeps.
// The erased mark is the system text, which no mail can carry as its subject.
func (e *Eraser) eraseRequestReminders(ctx context.Context, tx pgx.Tx, source ids.UUID, act erasureAct) error {
	// Capture files a reminder while it holds this lock, and skips a locked
	// source. So the read below sees every reminder capture will ever file.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM activity WHERE id = $1 FOR UPDATE`, source); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT a.id FROM activity a
 WHERE a.source_system = @system AND a.source_activity_id = @source AND a.system_text IS DISTINCT FROM @erased
 AND a.restricted_at IS NULL AND NOT `+retentionscope.HeldThroughAnyLink("a.id")+`
 ORDER BY a.id FOR UPDATE`,
		pgx.NamedArgs{"system": provenance.EmailRequestSource, "source": source, erasedTextParameter: erasedActivityText()})
	if err != nil {
		return err
	}
	reminders, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return err
	}
	for _, reminder := range reminders {
		// Each locked copy has its own audit and may itself be a review source.
		scope := ctx
		if id, ok := ctx.Value(messagePurgeKey{}).(ids.UUID); ok && id == source {
			scope = context.WithValue(ctx, messagePurgeKey{}, reminder)
		}
		if err := e.eraseRequestReminder(scope, tx, reminder, act); err != nil {
			return err
		}
	}
	return nil
}

func (e *Eraser) eraseRequestReminder(ctx context.Context, tx pgx.Tx, reminder ids.UUID, act erasureAct) error {
	if err := clearActivityContent(ctx, tx, reminder); err != nil {
		return err
	}
	if err := e.purgeContentDerivedFrom(ctx, tx, reminder, act); err != nil {
		return err
	}
	evidence := map[string]any{evidenceKeyReason: act.collateralReason, evidenceKeyCause: act.cause}
	bindMessagePurge(ctx, evidence)
	auditID, err := storekit.AuditWithEvidence(ctx, tx, actionErase, "activity", reminder, nil, nil, evidence)
	if err != nil {
		return err
	}
	if err := storekit.RedactAuditHistory(ctx, tx, auditID); err != nil {
		return err
	}
	return storekit.EmitEventForEntity(ctx, tx, auditID, "activity", reminder,
		retentionAppliedPayload(eventsapi.RetentionAppliedErase, nil, &act.collateralReason))
}

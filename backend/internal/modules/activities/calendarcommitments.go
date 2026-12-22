// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarmethod"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// CalendarNotice distinguishes generated invitations and reminders from a guest's reply.
func CalendarNotice(method, subject, body string) bool {
	return calendarmethod.IsNotice(method, subject, body) || mailcopy.IsMeetingReminder(subject, textlang.OwnWords(body))
}

// CalendarCommitmentsDataTask withdraws only the automatic decision. A human
// edit or pin keeps the task current independently of that decision.
func CalendarCommitmentsDataTask(now func() time.Time) datatask.Task {
	return datatask.Task{
		ID: "core/1797493595_calendar_commitments", Version: 2,
		Title:    systemtext.Literal("datatask.title.core.1797493595_calendar_commitments"),
		Requires: []string{"core/" + CalendarMethodMigration, "core/1792393316"},
		Steps: []datatask.Step{{
			Name: "withdraw_calendar_commitments", Limit: 50, MinLimit: 5,
			Audit: datatask.AuditPolicy{PerRecord: true}, Estimate: estimateCalendarCommitments,
			Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
				return withdrawCalendarCommitments(ctx, tx, in, now().UTC())
			},
		}},
	}
}

const commitmentMailScope = ` FROM activity a WHERE a.kind='email' AND a.source <> 'manual'
 AND a.archived_at IS NULL AND a.restricted_at IS NULL
 AND EXISTS (SELECT 1 FROM activity_commitment_admission adm
 WHERE adm.source_activity_id=a.id AND adm.current_work AND adm.renewed_by IS NULL)`

func estimateCalendarCommitments(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
		return 0, false, err
	}
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1`+commitmentMailScope+` LIMIT @cap) sources`, pgx.NamedArgs{"cap": maximum + 1}).Scan(&count)
	return min(count, maximum), count > maximum, err
}

func withdrawCalendarCommitments(ctx context.Context, tx pgx.Tx, in datatask.BatchIn, now time.Time) (datatask.BatchOut, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return datatask.BatchOut{}, err
	}
	after, err := datatask.UUIDCursor(in.Cursor)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	rows, err := tx.Query(ctx, `SELECT a.id,coalesce(a.calendar_method,''),coalesce(a.subject,''),coalesce(a.body,'')`+commitmentMailScope+`
 AND a.id>@after ORDER BY a.id LIMIT @page_size FOR UPDATE OF a`, pgx.NamedArgs{repairAfterArg: after, "page_size": in.Limit})
	if err != nil {
		return datatask.BatchOut{}, err
	}
	var scanned []ids.UUID
	var notices []crmcontracts.Activity
	var id ids.UUID
	var method, subject, body string
	_, err = pgx.ForEachRow(rows, []any{&id, &method, &subject, &body}, func() error {
		scanned = append(scanned, id)
		if CalendarNotice(method, subject, body) {
			notices = append(notices, crmcontracts.Activity{Id: crmcontracts.Id(id)})
		}
		return nil
	})
	if err != nil {
		return datatask.BatchOut{}, err
	}
	if err := WithCommitmentAdmissions(ctx, tx, notices); err != nil {
		return datatask.BatchOut{}, err
	}
	changed := 0
	for _, notice := range notices {
		if notice.CommitmentAdmissions == nil {
			continue
		}
		corrected := false
		for _, decision := range *notice.CommitmentAdmissions {
			if !decision.CurrentWork || decision.RenewedBy != nil || decision.EvaluatedAt.After(now) {
				continue
			}
			decision.CurrentWork = false
			decision.Outcome = "calendar_notice"
			decision.EvaluatedAt = now
			if err := RecordCommitmentAdmissionTx(ctx, tx, ids.From[ids.ActivityKind](ids.UUID(notice.Id)), decision); err != nil {
				return datatask.BatchOut{}, err
			}
			corrected = true
		}
		if corrected {
			changed++
		}
	}
	return datatask.AdvanceUUID(in, scanned, changed)
}

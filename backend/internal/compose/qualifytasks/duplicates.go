// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package qualifytasks repairs the "Review qualification" tasks written before
// today's rules: extra open ones on a lead, and subjects fixed in English.
package qualifytasks

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// DuplicatesDataTask keeps the newest open qualify task on each lead and
// retires the rest as of now.
func DuplicatesDataTask(now func() time.Time) datatask.Task {
	return datatask.Task{
		ID: "core/1794740089_one_open_qualify_task_per_lead", Version: 2,
		Title: systemtext.Literal("datatask.title.core.1794740089_one_open_qualify_task_per_lead"),
		Steps: []datatask.Step{retireStep("retire_duplicate_qualify_tasks", activities.DuplicateLeadTask, now)},
	}
}

// ObsoleteQualificationStep retires tasks prompted by an automated response.
func ObsoleteQualificationStep(now func() time.Time) datatask.Step {
	return retireStep("retire_notice_qualification_tasks", activities.NoticeLeadTask, now)
}

func retireStep(name string, repair activities.LeadTaskRepair, now func() time.Time) datatask.Step {
	return datatask.Step{
		Name: name, Limit: 50, MinLimit: 1,
		Audit: datatask.AuditPolicy{PerRecord: true},
		Estimate: func(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
			return repair.Count(ctx, q, maximum)
		},
		Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
			after, err := datatask.UUIDCursor(in.Cursor)
			if err != nil {
				return datatask.BatchOut{}, err
			}
			tasks, retired, err := repair.RetireTx(ctx, tx, after, in.Limit, now())
			if err != nil {
				return datatask.BatchOut{}, err
			}
			return datatask.AdvanceUUID(in, tasks, retired)
		},
	}
}

// RetireInapplicableWork repairs tasks filed before their lead or deal stopped needing attention.
func RetireInapplicableWork(now func() time.Time) datatask.Task {
	return datatask.Task{
		ID: "core/1797840002_retire_inapplicable_work", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1797840002_retire_inapplicable_work"),
		Requires: []string{"core/1797673571"},
		Steps:    []datatask.Step{retireStep("retire_colleague_work", activities.ColleagueWork, now), retireStep("retire_closed_requests", activities.ClosedDealWork, now)},
	}
}

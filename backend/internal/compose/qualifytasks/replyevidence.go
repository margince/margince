// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package qualifytasks

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

const taskTextMigration = "core/1794283985"

// LeadReplyEvidenceDataTask keeps the mail on file and corrects what it triggered.
func LeadReplyEvidenceDataTask(now func() time.Time) datatask.Task {
	return datatask.Task{
		ID: "core/1797479648_lead_reply_evidence", Version: 3,
		Title:    systemtext.Literal("datatask.title.core.1797479648_lead_reply_evidence"),
		Requires: []string{"core/1792795558", taskTextMigration},
		Steps: []datatask.Step{
			openLeadStep("repair_lead_reply_evidence", now, contacts.RepairLeadRepliesTx),
			ObsoleteQualificationStep(now),
		},
	}
}

// LeadPotentialDataTask applies the current weights to existing open leads.
func LeadPotentialDataTask(now func() time.Time) datatask.Task {
	return datatask.Task{
		ID: "core/1797809652_lead_potential", Version: 4,
		Title:    systemtext.Literal("datatask.title.core.1797809652_lead_potential"),
		Requires: []string{"core/1792840940"},
		Steps:    []datatask.Step{RescoreOpenLeadsStep(now)},
	}
}

// LoggedCallsDataTask lets the calls colleagues logged by hand before they
// counted answer the open leads they are filed on.
func LoggedCallsDataTask(now func() time.Time) datatask.Task {
	return datatask.Task{
		ID: "core/1798126745_logged_calls_answer_leads", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1798126745_logged_calls_answer_leads"),
		Requires: []string{"core/1793781268"},
		Steps:    []datatask.Step{openLeadStep("count_logged_calls", now, contacts.CountLoggedCallsTx)},
	}
}

// RescoreOpenLeadsStep keeps upgrades on the scorer used by activity edits.
func RescoreOpenLeadsStep(now func() time.Time) datatask.Step {
	return openLeadStep("rescore_open_leads", now, contacts.RescoreOpenLeadsTx)
}

func openLeadStep(name string, now func() time.Time, apply func(context.Context, pgx.Tx, ids.UUID, int, time.Time) ([]ids.UUID, int, error)) datatask.Step {
	return datatask.Step{
		Name: name, Limit: 100, MinLimit: 10, Audit: datatask.AuditPolicy{PerRecord: true},
		Estimate: func(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
			if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
				return 0, false, err
			}
			count, err := contacts.CountOpenLeads(ctx, q, maximum)
			return min(count, maximum), count > maximum, err
		},
		Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
			after, err := datatask.UUIDCursor(in.Cursor)
			if err != nil {
				return datatask.BatchOut{}, err
			}
			scanned, changed, err := apply(ctx, tx, after, in.Limit, now().UTC())
			if err != nil {
				return datatask.BatchOut{}, err
			}
			return datatask.AdvanceUUID(in, scanned, changed)
		},
	}
}

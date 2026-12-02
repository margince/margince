// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// codeReportArchived names the refusal of new work for an archived report.
const codeReportArchived = "report_archived"

// errReportArchived refuses a snapshot or a schedule for an archived report.
// The report and its saved snapshots stay readable, so it is a conflict with
// the report's state and never a missing report.
var errReportArchived error = reportArchivedError{}

type reportArchivedError struct{}

func (reportArchivedError) Error() string {
	return "this report is archived, so it takes no new snapshots or schedules; its saved snapshots stay readable"
}

func (reportArchivedError) Unwrap() error { return apperrors.ErrConflict }

func (e reportArchivedError) MessageFault() (code, message string) {
	return codeReportArchived, e.Error()
}

// refuseArchived answers errReportArchived for an archived report, nil otherwise.
func refuseArchived(report crmcontracts.ReportingReport) error {
	if report.ArchivedAt != nil {
		return errReportArchived
	}
	return nil
}

// ReportFilter narrows the library to scheduled reports, or to archived ones
// in place of the live ones.
type ReportFilter struct{ Scheduled, Archived bool }

// RestoreReport brings an archived report back. It asks the grant archiving
// asks, so a seat that may not archive cannot undo an archive. Its schedules
// stay paused, because archiving paused them and a schedule's owner starts
// it again.
func (s *Service) RestoreReport(ctx context.Context, id ids.UUID) (crmcontracts.ReportingReport, error) {
	if err := requireReadWrite(ctx, "report_definition", principal.ActionDelete); err != nil {
		return crmcontracts.ReportingReport{}, err
	}
	var out crmcontracts.ReportingReport
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		before, err := s.report(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := s.canEditReport(ctx, tx, before); err != nil {
			return err
		}
		if before.ArchivedAt == nil {
			out = before
			return nil
		}
		out = before
		out.ArchivedAt = nil
		out.Version++
		var b bindings
		query := "UPDATE report_definition SET archived_at=NULL,version=" + b.add(out.Version) + " WHERE id=" + b.add(id)
		if _, err := tx.Exec(ctx, query, b.values...); err != nil {
			return err
		}
		return recordChange(ctx, tx, "report_definition", id, "restore", &before, out)
	})
	return out, err
}

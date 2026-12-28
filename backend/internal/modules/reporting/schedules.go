// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const scheduleColumns = "id,report_id,owner_id,definition,timezone,version,next_due_at,last_status"

func scanSchedule(row pgx.Row) (reportsapi.ReportingSchedule, error) {
	var out reportsapi.ReportingSchedule
	err := row.Scan(&out.Id, &out.ReportId, &out.OwnerId, &out.Definition, &out.Timezone, &out.Version, &out.NextDueAt, &out.LastStatus)
	return out, storedError(err)
}

// ListSchedules checks the owning report before disclosing its schedules.
func (s *Service) ListSchedules(ctx context.Context, reportID ids.UUID) (reportsapi.ReportingScheduleList, error) {
	if err := auth.Require(ctx, "report_schedule", principal.ActionRead); err != nil {
		return reportsapi.ReportingScheduleList{}, err
	}
	if err := auth.Require(ctx, "report_definition", principal.ActionRead); err != nil {
		return reportsapi.ReportingScheduleList{}, err
	}
	out := reportsapi.ReportingScheduleList{Data: []reportsapi.ReportingSchedule{}}
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := s.report(ctx, tx, reportID, false); err != nil {
			return err
		}
		var b bindings
		query := "SELECT " + scheduleColumns + " FROM report_schedule WHERE report_id=" + b.add(reportID) + " ORDER BY id"
		rows, err := tx.Query(ctx, query, b.values...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			row, err := scanSchedule(rows)
			if err != nil {
				return err
			}
			out.Data = append(out.Data, row)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) reportRevision(ctx context.Context, tx pgx.Tx, report reportsapi.ReportingReport, revision int64) (commonapi.ReportingSelection, int64, error) {
	if revision < 1 || revision > report.Revision {
		return commonapi.ReportingSelection{}, 0, apperrors.ErrNotFound
	}
	selection, framework, err := s.revisionSelection(ctx, tx, ids.UUID(report.Id), revision)
	// Only a drafted report's first revision holds no metric, and nothing is
	// evaluated, scheduled or frozen from it.
	if err == nil && len(selection.Metrics) == 0 {
		return selection, framework, invalid("this revision holds no charts; publish the report's draft first")
	}
	return selection, framework, err
}

func (s *Service) validateSchedule(ctx context.Context, tx pgx.Tx, report reportsapi.ReportingReport, in reportsapi.ReportingScheduleInput) error {
	if in.Enabled {
		configured, err := scheduleReady(ctx, tx)
		if err != nil {
			return err
		}
		if !configured {
			return refuse("enabled", "retention_unconfigured", "configure report edition retention before enabling a schedule")
		}
	}
	if err := refuseArchived(report); err != nil {
		return err
	}
	if err := s.canEditReport(ctx, tx, report); err != nil {
		return err
	}
	selection, _, err := s.reportRevision(ctx, tx, report, in.ReportRevision)
	if err != nil {
		return err
	}
	if selection.Scope.Kind == "managed_teams" {
		return refuse("report_revision", "invalid", "choose one fixed team, owner or company for a schedule")
	}
	if _, err := s.authority.Scope(ctx, tx, selection.Scope, true); err != nil {
		return err
	}
	if err := s.validateSelection(ctx, selection); err != nil {
		return err
	}
	_, err = scheduleMinutes(in)
	return err
}

// CreateSchedule pins the report revision and computes its first local run.
func (s *Service) CreateSchedule(ctx context.Context, reportID ids.UUID, in reportsapi.ReportingScheduleInput) (reportsapi.ReportingSchedule, error) {
	if err := requireReadWrite(ctx, "report_schedule", principal.ActionCreate); err != nil {
		return reportsapi.ReportingSchedule{}, err
	}
	if err := auth.Require(ctx, "report_definition", principal.ActionRead); err != nil {
		return reportsapi.ReportingSchedule{}, err
	}
	owner, err := actorID(ctx)
	if err != nil {
		return reportsapi.ReportingSchedule{}, err
	}
	out := reportsapi.ReportingSchedule{Id: openapi_types.UUID(ids.NewV7()), ReportId: openapi_types.UUID(reportID), OwnerId: openapi_types.UUID(owner), Definition: in, Version: 1}
	err = s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		report, err := s.report(ctx, tx, reportID, true)
		if err != nil {
			return err
		}
		if err := s.validateSchedule(ctx, tx, report, in); err != nil {
			return err
		}
		var count int
		var b bindings
		query := "SELECT count(*) FROM report_schedule WHERE report_id=" + b.add(reportID)
		if err := tx.QueryRow(ctx, query, b.values...).Scan(&count); err != nil {
			return err
		}
		if count >= 20 {
			return refuse("report_id", "limit_reached", "a report supports at most twenty schedules")
		}
		calendar, err := s.calendar(ctx, tx)
		if err != nil {
			return err
		}
		out.Timezone = calendar.Timezone
		out.NextDueAt, err = NextDue(in, out.Timezone, s.now())
		if err != nil {
			return err
		}
		raw, err := encode(in)
		if err != nil {
			return err
		}
		b = bindings{}
		values := []string{b.add(out.Id), b.add(reportID), b.add(in.ReportRevision), b.add(owner), b.add(raw), b.add(out.Timezone), b.add(in.Enabled), b.add(1), b.add(out.NextDueAt)}
		if _, err := tx.Exec(ctx, "INSERT INTO report_schedule(id,report_id,report_revision,owner_id,definition,timezone,enabled,version,next_due_at) VALUES ("+strings.Join(values, ",")+")", b.values...); err != nil {
			return err
		}
		return recordChange(ctx, tx, "report_schedule", ids.UUID(out.Id), "create", nil, out)
	})
	return out, err
}

// UpdateSchedule uses version checks to preserve concurrent scheduling intent.
func (s *Service) UpdateSchedule(ctx context.Context, id ids.UUID, version int64, in reportsapi.ReportingScheduleInput) (reportsapi.ReportingSchedule, error) {
	if err := requireReadWrite(ctx, "report_schedule", principal.ActionUpdate); err != nil {
		return reportsapi.ReportingSchedule{}, err
	}
	if err := auth.Require(ctx, "report_definition", principal.ActionRead); err != nil {
		return reportsapi.ReportingSchedule{}, err
	}
	var out reportsapi.ReportingSchedule
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		var b bindings
		query := "SELECT " + scheduleColumns + " FROM report_schedule WHERE id=" + b.add(id)
		before, err := scanSchedule(tx.QueryRow(ctx, query, b.values...))
		if err != nil {
			return err
		}
		report, err := s.report(ctx, tx, ids.UUID(before.ReportId), true)
		if err != nil {
			return err
		}
		b = bindings{}
		statement := "SELECT " + scheduleColumns + " FROM report_schedule WHERE id=" + b.add(id) + " FOR UPDATE"
		before, err = scanSchedule(tx.QueryRow(ctx, statement, b.values...))
		if err != nil {
			return err
		}
		if err := s.validateSchedule(ctx, tx, report, in); err != nil {
			return err
		}
		if before.Version != version {
			return apperrors.ErrVersionSkew
		}
		calendar, err := s.calendar(ctx, tx)
		if err != nil {
			return err
		}
		out = before
		out.Definition = in
		out.Version++
		out.Timezone = calendar.Timezone
		out.NextDueAt, err = NextDue(in, out.Timezone, s.now())
		if err != nil {
			return err
		}
		if err := s.writeSchedule(ctx, tx, out); err != nil {
			return err
		}
		return recordChange(ctx, tx, "report_schedule", id, "update", &before, out)
	})
	return out, err
}

func (s *Service) writeSchedule(ctx context.Context, tx pgx.Tx, schedule reportsapi.ReportingSchedule) error {
	raw, err := encode(schedule.Definition)
	if err != nil {
		return err
	}
	var b bindings
	query := "UPDATE report_schedule SET definition=" + b.add(raw) + ",report_revision=" + b.add(schedule.Definition.ReportRevision) + ",timezone=" + b.add(schedule.Timezone) + ",enabled=" + b.add(schedule.Definition.Enabled) + ",version=" + b.add(schedule.Version) + ",next_due_at=" + b.add(schedule.NextDueAt) + ",last_status=" + b.add(schedule.LastStatus) + " WHERE id=" + b.add(schedule.Id)
	_, err = tx.Exec(ctx, query, b.values...)
	return err
}

func (s *Service) pauseReportSchedules(ctx context.Context, tx pgx.Tx, reportID ids.UUID) error {
	var b bindings
	query := "SELECT " + scheduleColumns + " FROM report_schedule WHERE report_id=" + b.add(reportID) + " AND enabled FOR UPDATE"
	rows, err := tx.Query(ctx, query, b.values...)
	if err != nil {
		return err
	}
	schedules, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reportsapi.ReportingSchedule, error) { return scanSchedule(row) })
	if err != nil {
		return err
	}
	for _, before := range schedules {
		after := before
		after.Definition.Enabled = false
		after.Version++
		if err := s.writeSchedule(ctx, tx, after); err != nil {
			return err
		}
		if err := recordChange(ctx, tx, "report_schedule", ids.UUID(after.Id), "update", &before, after); err != nil {
			return err
		}
	}
	return nil
}

func scheduleReady(ctx context.Context, tx pgx.Tx) (bool, error) {
	var ready bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM retention_policy WHERE object_type='report_edition' AND action='erase' AND enabled)").Scan(&ready)
	return ready, err
}

// editionRetentionDays is the shortest enabled erase policy for editions, the
// one that removes an edition first.
func editionRetentionDays(ctx context.Context, tx pgx.Tx) (int, error) {
	var days int
	err := tx.QueryRow(ctx, "SELECT min(retain_days) FROM retention_policy WHERE object_type='report_edition' AND action='erase' AND enabled").Scan(&days)
	return days, err
}

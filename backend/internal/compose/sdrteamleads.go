// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/weekly"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// sdrTeamTargets reads members' own targets, as the reporting service holds
// them. The team review asks it once for the whole page of members.
type sdrTeamTargets interface {
	OwnerTargets(ctx context.Context, tx pgx.Tx, scope commonapi.ReportingScope, metric commonapi.ReportingMetricID,
		window commonapi.ReportingWindow, owners []ids.UUID) (map[ids.UUID]int64, bool, error)
}

// sdrTeamLeads are one member's lead figures. monthQualified is the qualified
// rule over the target month, the actual a monthly target stands against.
type sdrTeamLeads struct{ qualified, unanswered, monthQualified int }

// readSdrTeamLeads counts each seat's leads by the predicates the Leads
// qualified and Leads still waiting for a reply readings use. It reads under
// their row scope and field masks, in one statement for every seat. A lead counts
// for its owner now. month is nil when no target is read.
func readSdrTeamLeads(ctx context.Context, tx pgx.Tx, seats []ids.UUID, window sdrTeamWindow, month *sdrTeamWindow, at time.Time) (map[ids.UUID]sdrTeamLeads, error) {
	if err := auth.Require(ctx, "lead", principal.ActionRead); err != nil {
		return nil, err
	}
	var b reportingBindings
	rowScope, err := auth.ScopeClauseFor(ctx, string(recordTypeLead), "l", b.arg)
	if err != nil {
		return nil, err
	}
	qualifiedScope, _, err := reportingFieldScope(ctx, tx, string(recordTypeLead), "l", reportingLeadFields(reportingLeadsPromoted), &b)
	if err != nil {
		return nil, err
	}
	awaitingScope, _, err := reportingFieldScope(ctx, tx, string(recordTypeLead), "l", reportingLeadFields(reportingLeadsAwaitingResponse), &b)
	if err != nil {
		return nil, err
	}
	cutoff, from, to := b.add(at), b.add(window.from), b.add(window.to)
	qualified := leadQualifiedBySQL(cutoff) + " AND " + qualifiedScope
	createdIn := func(start, end string) string { return "l.created_at>=" + start + " AND l.created_at<" + end }
	monthQualified, earliest := sqlNoRecord, window.from
	if month != nil {
		monthQualified = createdIn(b.add(month.from), b.add(month.to)) + " AND " + qualified
		if month.from.Before(earliest) {
			earliest = month.from
		}
	}
	since := b.add(earliest)
	query := `SELECT l.owner_id,count(*) FILTER (WHERE ` + createdIn(from, to) + ` AND ` + qualified + `),
 count(*) FILTER (WHERE ` + leadWroteInBetweenSQL(from, to) + ` AND ` + leadAwaitingBySQL(cutoff) + ` AND ` + awaitingScope + `),
 count(*) FILTER (WHERE ` + monthQualified + `)
 FROM lead l WHERE ` + countedLeadSQL + ` AND l.owner_id=ANY(` + b.add(seats) + `) AND ` + orUnnarrowed(rowScope) + `
 AND (l.created_at>=` + since + ` OR ` + leadWroteInSQL + `>=` + since + `) GROUP BY l.owner_id`
	rows, err := tx.Query(ctx, query, b.values...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[ids.UUID]sdrTeamLeads{}
	for rows.Next() {
		var seat ids.UUID
		var figures sdrTeamLeads
		if err := rows.Scan(&seat, &figures.qualified, &figures.unanswered, &figures.monthQualified); err != nil {
			return nil, err
		}
		out[seat] = figures
	}
	return out, rows.Err()
}

// sdrTeamSeatSQL holds for the seat bound as $1 when it is a human member of a
// live team, which is who the team review lists. Home offers the unassigned
// overdue leads to those seats only.
var sdrTeamSeatSQL = `EXISTS (SELECT 1 FROM ` + teamMembershipFrom() + ` WHERE tm.user_id = $1 AND NOT u.is_agent)`

// mayReadHandoffs is the one grant every handoff figure of a review answers
// to, the team's and each member's, in either workflow.
func mayReadHandoffs(ctx context.Context) bool {
	return auth.Allows(ctx, contacts.HandoffObject, principal.ActionRead)
}

// readerWithheldFigures names the figures the requesting reader's grants
// and field masks leave out of a review. A mask on some leads leaves a count
// over the rest, which would read as measured, so it withholds the figure. A
// target held against a figure the reader may not see says nothing.
func readerWithheldFigures(ctx context.Context, workflow reportsapi.SdrTeamReviewWorkflow) ([]reportsapi.SdrTeamReviewWithheldFigures, error) {
	out := []reportsapi.SdrTeamReviewWithheldFigures{}
	if !weekly.MayReadMeetings(ctx) {
		out = append(out, reportsapi.SdrTeamReviewWithheldFiguresMeetings)
	}
	if !mayReadHandoffs(ctx) {
		out = append(out, reportsapi.SdrTeamReviewWithheldFiguresHandoffs)
	}
	leads := auth.Allows(ctx, string(recordTypeLead), principal.ActionRead)
	qualified, unanswered := true, true
	if leads {
		var err error
		if qualified, unanswered, err = leadReadingsMasked(ctx); err != nil {
			return nil, err
		}
	}
	if !leads {
		out = append(out, reportsapi.SdrTeamReviewWithheldFiguresLeads)
	}
	if leads && qualified {
		out = append(out, reportsapi.SdrTeamReviewWithheldFiguresQualified)
	}
	if leads && unanswered {
		out = append(out, reportsapi.SdrTeamReviewWithheldFiguresUnanswered)
	}
	if workflow == reportsapi.SdrTeamReviewWorkflowQualification && (qualified || !auth.Allows(ctx, "sales_target", principal.ActionRead)) {
		out = append(out, reportsapi.SdrTeamReviewWithheldFiguresTargets)
	}
	return out, nil
}

// leadReadingsMasked says whether a field mask withholds any column the
// qualified and the unanswered readings read. It covers a mask on some leads
// or on all, as each reading's coverage would say.
func leadReadingsMasked(ctx context.Context) (qualified, unanswered bool, err error) {
	if qualified, err = auth.MasksAnyFieldOf(ctx, string(recordTypeLead), reportingLeadFields(reportingLeadsPromoted)); err != nil {
		return false, false, err
	}
	unanswered, err = auth.MasksAnyFieldOf(ctx, string(recordTypeLead), reportingLeadFields(reportingLeadsAwaitingResponse))
	return qualified, unanswered, err
}

// sdrTeamMemberFigures adds the lead figures and targets to the member rows,
// each under the requesting reader's own grant, and names the ones withheld.
type sdrTeamMemberFigures struct {
	targets  sdrTeamTargets
	scope    commonapi.ReportingScope
	workflow reportsapi.SdrTeamReviewWorkflow
	calendar reporting.Calendar
}

func (f sdrTeamMemberFigures) apply(ctx context.Context, tx pgx.Tx, out *reportsapi.SdrTeamReview, window sdrTeamWindow) error {
	seats := make([]ids.UUID, len(out.Members))
	for index, member := range out.Members {
		seats[index] = ids.UUID(member.Id)
	}
	if slices.Contains(out.WithheldFigures, reportsapi.SdrTeamReviewWithheldFiguresLeads) {
		return nil
	}
	month, targets, err := f.readTargets(ctx, tx, out, window, seats)
	if err != nil {
		return err
	}
	leads, err := readSdrTeamLeads(ctx, tx, seats, window, month, out.AsOf)
	if err != nil {
		return err
	}
	qualified := sdrQualifications{owners: map[ids.UUID]sdrTeamLeads{}}
	readEvents := f.workflow == reportsapi.SdrTeamReviewWorkflowQualification && !slices.Contains(out.WithheldFigures, reportsapi.SdrTeamReviewWithheldFiguresQualified)
	if readEvents {
		qualified, err = readSdrTeamQualifications(ctx, tx, seats, window, month, out.AsOf)
		if err != nil {
			return err
		}
		basis := reportsapi.SdrTeamReviewQualificationBasis("first_qualification")
		out.QualificationBasis = &basis
		out.QualificationUnattributed = &qualified.unattributed
		out.QualificationTargetUnattributed = &qualified.monthUnattributed
	}
	eventTargets, err := f.readEventTargets(ctx, tx, out, month, seats)
	if err != nil {
		return err
	}
	for index := range out.Members {
		member := &out.Members[index]
		figures := leads[ids.UUID(member.Id)]
		if !slices.Contains(out.WithheldFigures, reportsapi.SdrTeamReviewWithheldFiguresQualified) {
			member.Qualified = &figures.qualified
			if readEvents {
				q := qualified.owners[ids.UUID(member.Id)]
				member.QualifiedEvents = &q.qualified
			}
		}
		if !slices.Contains(out.WithheldFigures, reportsapi.SdrTeamReviewWithheldFiguresUnanswered) {
			member.Unanswered = &figures.unanswered
		}
		setSdrMemberTargets(member, figures, targets, eventTargets, qualified, readEvents)
	}
	return nil
}

// setSdrMemberTargets puts each target the member holds beside the month's
// figure it is measured against.
func setSdrMemberTargets(member *reportsapi.SdrTeamMember, figures sdrTeamLeads, targets, eventTargets map[ids.UUID]int64, qualified sdrQualifications, readEvents bool) {
	if value, ok := targets[ids.UUID(member.Id)]; ok {
		member.Target = &reportsapi.SdrTeamMemberTarget{Value: value, Actual: figures.monthQualified}
	}
	if value, ok := eventTargets[ids.UUID(member.Id)]; ok && readEvents {
		q := qualified.owners[ids.UUID(member.Id)]
		member.EventTarget = &reportsapi.SdrTeamMemberTarget{Value: value, Actual: q.monthQualified}
	}
}

// readTargets reads the members' monthly targets for qualified leads, in
// qualification mode only, held against the month an evaluation with a
// monthly target basis reads.
func (f sdrTeamMemberFigures) readTargets(ctx context.Context, tx pgx.Tx, out *reportsapi.SdrTeamReview, window sdrTeamWindow, seats []ids.UUID) (*sdrTeamWindow, map[ids.UUID]int64, error) {
	if f.workflow != reportsapi.SdrTeamReviewWorkflowQualification || f.targets == nil ||
		slices.Contains(out.WithheldFigures, reportsapi.SdrTeamReviewWithheldFiguresTargets) {
		return nil, nil, nil
	}
	target, err := reporting.TargetWindow(commonapi.ReportingWindow{StartAt: window.from, EndAt: window.to}, "month", f.calendar)
	if err != nil {
		return nil, nil, err
	}
	targets, readable, err := f.targets.OwnerTargets(ctx, tx, f.scope, reportingLeadsPromoted, target, seats)
	if err != nil || !readable {
		return nil, nil, err
	}
	out.MemberTargets = &reportsapi.SdrTeamMemberTargets{Metric: reportsapi.SdrTeamMemberTargetsMetricLeadsPromoted, Window: target}
	month := sdrTeamWindow{from: target.StartAt, to: target.EndAt}
	if out.AsOf.Before(month.to) {
		month.to = out.AsOf
	}
	return &month, targets, nil
}

func (f sdrTeamMemberFigures) readEventTargets(ctx context.Context, tx pgx.Tx, out *reportsapi.SdrTeamReview, month *sdrTeamWindow, seats []ids.UUID) (map[ids.UUID]int64, error) {
	if month == nil || f.targets == nil || out.MemberTargets == nil {
		return map[ids.UUID]int64{}, nil
	}
	window := out.MemberTargets.Window
	targets, readable, err := f.targets.OwnerTargets(ctx, tx, f.scope, reportingLeadsQualified, window, seats)
	if err != nil || !readable {
		return nil, err
	}
	out.MemberEventTargets = &reportsapi.SdrTeamMemberTargets{Metric: reportingLeadsQualified, Window: window}
	return targets, nil
}

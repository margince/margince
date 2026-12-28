// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/colleaguework"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/introductions"
	"github.com/margince/margince/backend/internal/modules/reporting"
)

func readReportingIntroductionsMade(ctx context.Context, tx pgx.Tx, frame commonapi.ReportingContext, _ commonapi.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, commonapi.ReportingCoverage, error) {
	var b reportingBindings
	reading := colleaguework.Reading{Fields: sqlUnnarrowed, Label: b.add(reporting.ExplanationCopy(frame).Say(reportingLabelWords.Introduction))}
	return readColleagueWork(ctx, tx, frame, reportingIntroductionsMade, introductions.Table, &b, colleaguework.IntroductionsMade, reading)
}

func readReportingMeetingsBooked(ctx context.Context, tx pgx.Tx, frame commonapi.ReportingContext, _ commonapi.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, commonapi.ReportingCoverage, error) {
	var b reportingBindings
	fields, masked, err := reportingFieldScope(ctx, tx, string(recordTypeActivity), "a", reportingMeetingFields(), &b)
	if err != nil {
		return nil, commonapi.ReportingCoverage{}, err
	}
	reading := colleaguework.Reading{Fields: fields, Label: b.add(reporting.ExplanationCopy(frame).Say(reportingLabelWords.Meeting))}
	facts, coverage, err := readColleagueWork(ctx, tx, frame, reportingMeetingsBookedForColleagues, string(recordTypeActivity), &b, colleaguework.MeetingsBookedForColleagues, reading)
	if err != nil {
		return nil, coverage, err
	}
	coverage.Withheld = coverage.Withheld || masked
	return facts, coverage, colleaguework.NameSystemWritten(ctx, tx, facts, reporting.ExplanationCopy(frame).Lang())
}

// readColleagueWork reads one fact per piece of a figure's work, credited to
// the seat in the scope that did it. Work the reader may not open is not read.
func readColleagueWork(ctx context.Context, tx pgx.Tx, frame commonapi.ReportingContext, metric commonapi.ReportingMetricID, source string, b *reportingBindings, figure colleaguework.Figure, reading colleaguework.Reading) ([]reporting.Fact, commonapi.ReportingCoverage, error) {
	if frame.PipelineId != nil {
		return nil, noPipelineGap(frame), nil
	}
	_, credited, err := analyticsPopulationExpression(ctx, tx, reportingRequested(frame.Scope), figure.Seat, b.arg, unownedIsExcluded)
	if err != nil {
		return nil, commonapi.ReportingCoverage{}, err
	}
	reading.Credited = orUnnarrowed(credited)
	reading.From, reading.Until, reading.Limit = b.add(reportingEarliest(frame)), b.add(frame.EvaluatedAt), b.add(reportingFactLimit+1)
	query, err := figure.SQL(ctx, reading, b.arg)
	if err != nil {
		return nil, commonapi.ReportingCoverage{}, err
	}
	return readOutcomeFacts(ctx, tx, frame, metric, source, query, *b)
}

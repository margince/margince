// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	"github.com/margince/margince/backend/internal/compose/livepipeline"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

//craft:ignore naked-any pgx binds heterogeneous scalar types at the SQL boundary.
type reportingBindings struct{ values []any }

//craft:ignore naked-any pgx binds heterogeneous scalar types at the SQL boundary.
func (b *reportingBindings) arg(value any) int {
	b.values = append(b.values, value)
	return len(b.values)
}

//craft:ignore naked-any pgx binds heterogeneous scalar types at the SQL boundary.
func (b *reportingBindings) add(value any) string { return fmt.Sprintf("$%d", b.arg(value)) }

func reportingCalendar(ctx context.Context, tx pgx.Tx) (reporting.Calendar, error) {
	var out reporting.Calendar
	var err error
	out.Timezone, err = identity.TimezoneAppliedTx(ctx, tx)
	if err != nil {
		return out, err
	}
	out.Currency, err = identity.BaseCurrencyOf(ctx, tx)
	if err != nil {
		return out, err
	}
	out.FiscalStartMonth, err = identity.FiscalYearStartMonthOf(ctx, tx)
	return out, err
}

func errUnsupportedCloseWindow() error {
	return fmt.Errorf("choose a supported expected-close window, all_open, fiscal_quarter or custom: %w", apperrors.ErrInvalidArgument)
}

func reportingContext(ctx context.Context, tx pgx.Tx, selection commonapi.ReportingSelection, framework commonapi.ReportingFramework, owners reporting.MeasurableOwners, at time.Time) (commonapi.ReportingContext, error) {
	out := commonapi.ReportingContext{EvaluatedAt: at, StateAt: at, FrameworkRevision: framework.Revision, DefinitionVersion: "1", PeriodKind: string(selection.Period), PipelineId: selection.PipelineId}
	calendar, err := reportingCalendar(ctx, tx)
	if err != nil {
		return out, err
	}
	language := string(identity.ReaderLanguageForRecord(ctx, tx))
	out.ProseLanguage = &language
	out.Timezone = calendar.Timezone
	out.Currency = calendar.Currency
	fiscalStart := calendar.FiscalStartMonth
	out.FiscalYearStartMonth = &fiscalStart
	out.Scope, err = (reportingAuthority{}).Scope(ctx, tx, selection.Scope, false)
	if err != nil {
		return out, err
	}
	holds, err := scopeHoldsDeals(ctx, tx, reportingRequested(out.Scope), unownedIsExcluded)
	if err != nil {
		return out, err
	}
	out.ScopeHoldsDeals = holds
	if err := reportingPipeline(ctx, tx, selection.PipelineId); err != nil {
		return out, err
	}
	if err := livepipeline.Mark(ctx, tx, &out); err != nil {
		return out, err
	}
	if err := reportingDimensionContext(ctx, tx, selection, &out); err != nil {
		return out, err
	}
	out.Interval, err = reporting.IntervalFor(ctx, selection, calendar, at)
	if err != nil {
		return out, err
	}
	target, err := reporting.TargetWindow(out.Interval, string(selection.TargetBasis), calendar)
	if err != nil {
		return out, err
	}
	out.TargetInterval = &target
	horizon, err := reporting.Horizon(selection, calendar, out.Interval)
	if err != nil {
		return out, err
	}
	out.Horizon = &horizon
	if err := setReportingCloseInterval(ctx, selection, calendar, at, &out); err != nil {
		return out, err
	}
	members, memberErr := reportingMembers(ctx, tx, out.Scope)
	err = memberErr
	for _, id := range members {
		out.MemberIds = append(out.MemberIds, openapi_types.UUID(id))
	}
	if err != nil {
		return out, err
	}
	out.PopulationFingerprint, err = reportingPopulationFingerprint(out.Scope, reportingMemberStrings(out))
	if err != nil {
		return out, err
	}
	out.MemberIds = measurableMemberIDs(owners, out.MemberIds)
	return out, nil
}

// setReportingCloseInterval sets the expected-close window the open-pipeline
// figures count by, and leaves none when every open deal counts.
func setReportingCloseInterval(ctx context.Context, selection commonapi.ReportingSelection, calendar reporting.Calendar, at time.Time, out *commonapi.ReportingContext) error {
	switch selection.CloseWindow {
	case commonapi.ReportingSelectionCloseWindowAllOpen:
		return nil
	case commonapi.ReportingSelectionCloseWindowFiscalQuarter:
		closeWindow, err := reporting.TargetWindow(commonapi.ReportingWindow{StartAt: at, EndAt: at.Add(time.Nanosecond)}, "fiscal_quarter", calendar)
		if err != nil {
			return err
		}
		out.CloseInterval = &closeWindow
	case commonapi.ReportingSelectionCloseWindowCustom:
		closeWindow, err := reporting.CustomCloseWindowFor(ctx, selection.CloseInterval)
		if err != nil {
			return err
		}
		out.CloseInterval = &closeWindow
	default:
		return errUnsupportedCloseWindow()
	}
	return nil
}

func reportingPopulationFingerprint(scope commonapi.ReportingScope, members []string) (string, error) {
	raw, err := json.Marshal(struct {
		Kind    commonapi.ReportingScopeKind
		ID      *openapi_types.UUID
		Members []string
	}{Kind: scope.Kind, ID: scope.Id, Members: members})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}

func reportingMemberStrings(frame commonapi.ReportingContext) []string {
	members := make([]string, len(frame.MemberIds))
	for i, id := range frame.MemberIds {
		members[i] = id.String()
	}
	return members
}

func newReportingService(pool *pgxpool.Pool, now func() time.Time) *reporting.Service {
	db := InstallationDB(pool)
	return reporting.NewService(db, metricEvaluator{forecast: newForecastStore(db), initiatives: NewInitiativeStore(pool)}, reportingAuthority{users: IdentityService(pool)}, reportingCalendar, now).
		WithBaseLanguage(identity.BaseLanguageForRecord).
		WithReaderLanguage(identity.ReaderLanguageForRecord).
		WithGoalYears(NewSettingsStore(pool)).
		WithQuestions(reportingQuestions{floor: analyticsquery.DefaultFloor, names: newAttentionNames(db)})
}

// ReportingServiceFor is the engine the report routes run, for compose subpackage tests.
func ReportingServiceFor(pool *pgxpool.Pool, now func() time.Time) *reporting.Service {
	return newReportingService(pool, now)
}

// measurableMemberIDs narrows a scope's members to the owners the reader may
// measure one by one, so owner targets and owner lists name no one else.
func measurableMemberIDs(owners reporting.MeasurableOwners, scopeMembers []openapi_types.UUID) []openapi_types.UUID {
	if owners.Every {
		return scopeMembers
	}
	out := make([]openapi_types.UUID, 0, len(scopeMembers))
	for _, id := range scopeMembers {
		if owners.Includes(ids.UUID(id)) {
			out = append(out, id)
		}
	}
	return out
}

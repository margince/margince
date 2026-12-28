// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"errors"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// The contract bounds a report name in characters. An accented name that fits
// is accepted, and one a character too long is refused.
func TestAReportNameLimitCountsCharactersNotBytes(t *testing.T) {
	t.Parallel()
	f := reportingBusiness(t)
	create := func(name string) error {
		_, err := f.service.CreateReport(f.human, reportsapi.ReportingReportInput{
			Name: name, Audience: "private", Selection: f.selection(),
		})
		return err
	}
	if err := create(strings.Repeat("é", values.TextLabelCharacters)); err != nil {
		t.Fatalf("a name at the label limit, in two-byte characters, was refused: %v", err)
	}
	if err := create(strings.Repeat("é", values.TextLabelCharacters+1)); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("a name one character past the label limit answered %v, want an invalid-argument refusal", err)
	}
	if err := create("\u200b"); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("an invisible name answered %v, want an invalid-argument refusal", err)
	}
}

// A target's revision reason is bounded in characters, like the contract says.
func TestATargetReasonLimitCountsCharactersNotBytes(t *testing.T) {
	t.Parallel()
	e := setupForecast(t)
	at := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	service := newReportingService(e.Pool, func() time.Time { return at })
	ctx := reportingActor(e)
	create := func(month time.Month, reason string) error {
		_, err := service.CreateTarget(ctx, reportsapi.ReportingTargetInput{
			Metric: "bookings_won", Scope: commonapi.ReportingScope{Kind: "team", Id: ptrUUID(e.Team1)},
			PeriodKind: "month", PeriodStart: openapi_types.Date{Time: time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC)},
			Value: 1000, Reason: reason,
		})
		return err
	}
	if err := create(time.October, strings.Repeat("é", 1000)); err != nil {
		t.Fatalf("1000 characters (2000 bytes) refused: %v", err)
	}
	requireRefusedField(t, create(time.November, strings.Repeat("é", 1001)), "reason")
}

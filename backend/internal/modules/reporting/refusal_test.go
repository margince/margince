// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"errors"
	"net/http"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

func TestRefusedFieldPrefixesANamedChildWithoutChangingItsCause(t *testing.T) {
	cause := &values.ParseError{Field: "scope", Code: "invalid", Message: "an owner scope names which owner"}
	fault, ok := httperr.Classify(refusedField("selection.scope", cause))
	if !ok || len(fault.Fields) != 1 || fault.Fields[0].Field != "selection.scope" ||
		fault.Fields[0].Code != cause.Code || fault.Fields[0].Message != cause.Message {
		t.Fatalf("fault %+v, want the same refusal on selection.scope", fault)
	}
	if cause.Field != "scope" {
		t.Fatalf("renaming the refusal changed its cause: %+v", cause)
	}
	if got := refusedField("scope", cause); got != cause {
		t.Fatalf("a correctly named cause was replaced: %v", got)
	}
}

func TestRefusedFieldNamesTheFieldAndKeepsTheHelpersSentence(t *testing.T) {
	err := refusedField("scope", invalid("an owner scope names which owner"))
	fault, ok := httperr.Classify(err)
	if !ok || fault.Status != http.StatusUnprocessableEntity || len(fault.Fields) != 1 {
		t.Fatalf("want one 422 field, got %+v", fault)
	}
	if got := fault.Fields[0]; got.Field != "scope" || got.Message != "an owner scope names which owner" {
		t.Fatalf("field refusal lost its sentence: %+v", got)
	}
	if !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatal("a refusal must still unwrap to the invalid-argument sentinel")
	}
}

func TestRefusedFieldLeavesOtherFailuresAlone(t *testing.T) {
	if got := refusedField("scope", apperrors.ErrNotFound); !errors.Is(got, apperrors.ErrNotFound) {
		t.Fatalf("a missing row became %v", got)
	}
	named := refuse("value", "out_of_range", "enter a non-negative target")
	if got := refusedField("scope", named); got != named {
		t.Fatalf("an already named refusal was renamed: %v", got)
	}
}

func TestAnIdentityChangeNamesTheFieldThatDiffers(t *testing.T) {
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	window := commonapi.ReportingWindow{StartAt: start, EndAt: start.AddDate(0, 1, 0)}
	before := reportsapi.ReportingTarget{
		Definition: reportsapi.ReportingTargetInput{Metric: "bookings_won", PeriodKind: "month"},
		Interval:   window,
		Unit:       "EUR",
	}
	quarter := commonapi.ReportingWindow{StartAt: start, EndAt: start.AddDate(0, 3, 0)}
	nextMonth := commonapi.ReportingWindow{StartAt: start.AddDate(0, 1, 0), EndAt: start.AddDate(0, 2, 0)}
	cases := []struct {
		name     string
		change   func(*reportsapi.ReportingTargetInput)
		interval commonapi.ReportingWindow
		unit     string
		field    string
	}{
		{"metric", func(in *reportsapi.ReportingTargetInput) { in.Metric = "other" }, window, "EUR", "metric"},
		{"unit follows the metric", func(*reportsapi.ReportingTargetInput) {}, window, "count", "metric"},
		{"scope", func(in *reportsapi.ReportingTargetInput) { in.Scope.Kind = "team" }, window, "EUR", "scope"},
		{"period kind with the same start", func(in *reportsapi.ReportingTargetInput) { in.PeriodKind = "fiscal_quarter" }, quarter, "EUR", "period_kind"},
		{"period start", func(*reportsapi.ReportingTargetInput) {}, nextMonth, "EUR", "period_start"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			in := before.Definition
			test.change(&in)
			fault, ok := httperr.Classify(refuseIdentityChange(before, in, test.interval, test.unit))
			if !ok || len(fault.Fields) != 1 || fault.Fields[0].Field != test.field {
				t.Fatalf("want a refusal naming %q, got %+v", test.field, fault)
			}
		})
	}
	if err := refuseIdentityChange(before, before.Definition, window, "EUR"); err != nil {
		t.Fatalf("an unchanged identity was refused: %v", err)
	}
}

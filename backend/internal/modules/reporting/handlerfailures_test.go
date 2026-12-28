// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
)

func TestReportingMutationHandlersRejectMalformedBodiesBeforeCallingTheService(t *testing.T) {
	handlers := NewHandlers(nil, OpeningSelection{})
	id := commonapi.Id{}
	cases := []struct {
		name string
		call http.HandlerFunc
	}{
		{"create report", func(w http.ResponseWriter, r *http.Request) {
			handlers.CreateReportingReport(w, r, reportsapi.CreateReportingReportParams{})
		}},
		{"create target", handlers.CreateReportingTarget},
		{"update report", func(w http.ResponseWriter, r *http.Request) {
			handlers.UpdateReportingReport(w, r, id, reportsapi.UpdateReportingReportParams{})
		}},
		{"update target", func(w http.ResponseWriter, r *http.Request) {
			handlers.UpdateReportingTarget(w, r, id, reportsapi.UpdateReportingTargetParams{})
		}},
		{"publish framework", func(w http.ResponseWriter, r *http.Request) {
			handlers.PublishReportingFramework(w, r, reportsapi.PublishReportingFrameworkParams{})
		}},
		{"create schedule", func(w http.ResponseWriter, r *http.Request) { handlers.CreateReportingSchedule(w, r, id) }},
		{"update schedule", func(w http.ResponseWriter, r *http.Request) {
			handlers.UpdateReportingSchedule(w, r, id, reportsapi.UpdateReportingScheduleParams{})
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/analytics", strings.NewReader("{"))
			response := httptest.NewRecorder()
			test.call(response, request)
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("malformed body: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestReportingRevisionHandlersRequireAnObservedVersion(t *testing.T) {
	handlers := NewHandlers(nil, OpeningSelection{})
	id := commonapi.Id{}
	calls := []http.HandlerFunc{
		func(w http.ResponseWriter, r *http.Request) {
			handlers.UpdateReportingReport(w, r, id, reportsapi.UpdateReportingReportParams{})
		},
		func(w http.ResponseWriter, r *http.Request) {
			handlers.UpdateReportingTarget(w, r, id, reportsapi.UpdateReportingTargetParams{})
		},
		func(w http.ResponseWriter, r *http.Request) {
			handlers.PublishReportingFramework(w, r, reportsapi.PublishReportingFrameworkParams{})
		},
		func(w http.ResponseWriter, r *http.Request) {
			handlers.UpdateReportingSchedule(w, r, id, reportsapi.UpdateReportingScheduleParams{})
		},
	}
	for _, version := range []string{"", "invalid"} {
		for _, call := range calls {
			request := httptest.NewRequest(http.MethodPatch, "/analytics", strings.NewReader("{}"))
			if version != "" {
				request.Header.Set("If-Match", version)
			}
			response := httptest.NewRecorder()
			call(response, request)
			want := http.StatusUnprocessableEntity
			if version == "" {
				want = http.StatusBadRequest
			}
			if response.Code != want {
				t.Fatalf("missing/invalid version: %d %s", response.Code, response.Body.String())
			}
		}
	}
}

func TestTheFirstFrameworkPublishNamesTheUnpublishedVersion(t *testing.T) {
	for _, test := range []struct {
		ifMatch string
		want    int64
		ok      bool
	}{{"0", 0, true}, {"3", 3, true}, {"-1", 0, false}, {"", 0, false}} {
		request := httptest.NewRequest(http.MethodPut, "/analytics/framework", nil)
		if test.ifMatch != "" {
			request.Header.Set("If-Match", test.ifMatch)
		}
		version, ok := frameworkVersion(httptest.NewRecorder(), request)
		if version != test.want || ok != test.ok {
			t.Fatalf("If-Match %q: version %d, ok %v", test.ifMatch, version, ok)
		}
	}
	report := httptest.NewRequest(http.MethodPatch, "/analytics/reports", nil)
	report.Header.Set("If-Match", "0")
	if _, ok := requiredVersion(httptest.NewRecorder(), report); ok {
		t.Fatal("a report revision starts at 1, so version 0 stays refused there")
	}
}

func TestReportingListHandlersRejectMalformedContinuationTokens(t *testing.T) {
	handlers := NewHandlers(nil, OpeningSelection{})
	cursor := "not-an-id"
	id := commonapi.Id{}
	calls := []http.HandlerFunc{
		func(w http.ResponseWriter, r *http.Request) {
			handlers.ListReportingReports(w, r, reportsapi.ListReportingReportsParams{Cursor: &cursor})
		},
		func(w http.ResponseWriter, r *http.Request) {
			handlers.ListReportingTargets(w, r, reportsapi.ListReportingTargetsParams{Cursor: &cursor})
		},
		func(w http.ResponseWriter, r *http.Request) {
			handlers.ListReportingEditions(w, r, id, reportsapi.ListReportingEditionsParams{Cursor: &cursor})
		},
		func(w http.ResponseWriter, r *http.Request) {
			handlers.ListReportingExecutions(w, r, id, reportsapi.ListReportingExecutionsParams{Cursor: &cursor})
		},
	}
	for _, call := range calls {
		response := httptest.NewRecorder()
		call(response, httptest.NewRequest(http.MethodGet, "/analytics", nil))
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid cursor: %d %s", response.Code, response.Body.String())
		}
	}
}

func TestReportingQueryRejectsMalformedScopeAndDatesBeforeEvaluation(t *testing.T) {
	handlers := NewHandlers(nil, OpeningSelection{})
	scopeID := "00000000-0000-4000-8000-000000000001"
	for query, field := range map[string]string{
		"scope_id=invalid": "scope_id", "pipeline_id=invalid": "pipeline_id", "start_at=invalid": "start_at",
		"scope_kind=unknown": "scope_kind", "scope_kind=owner": "scope_id", "scope_kind=team": "scope_id",
		"scope_kind=workspace&scope_id=" + scopeID: "scope_id", "scope_id=" + scopeID: "scope_kind",
		"start_at=2026-09-01T00:00:00Z&end_at=invalid": "end_at", "end_at=2026-01-01T00:00:00Z": "start_at",
	} {
		for _, evidence := range []bool{false, true} {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/analytics/evaluate?"+query, nil)
			if evidence {
				handlers.GetReportingEvidence(response, request, reportsapi.GetReportingEvidenceParams{})
			} else {
				handlers.EvaluateReporting(response, request, reportsapi.EvaluateReportingParams{})
			}
			if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"field":"`+field+`"`) {
				t.Fatalf("%s: %d %s, want 422 naming %s", query, response.Code, response.Body.String(), field)
			}
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/analytics/evaluate?period=custom&target_basis=fiscal_quarter&close_window=all_open&start_at=2026-09-01T00:00:00Z&end_at=2026-09-08T00:00:00Z", nil)
	selection, err := SelectionFromQuery(request.URL.Query(), OpeningSelection{})
	if err != nil || selection.Interval == nil || selection.Interval.EndAt.Sub(selection.Interval.StartAt).Hours() != 168 || selection.TargetBasis != "fiscal_quarter" || selection.CloseWindow != "all_open" {
		t.Fatalf("custom selection: %+v %v", selection, err)
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/populationscope"
)

func respond[T any](w http.ResponseWriter, r *http.Request, value T, err error) {
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, value)
}

func requiredVersion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	version, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return 0, false
	}
	if version == nil {
		httperr.Write(w, r, invalid("send the last seen version in If-Match"))
		return 0, false
	}
	return *version, true
}

// unpublishedFramework is the version GET /analytics/framework answers before
// the first publish, so that publish must be able to name it.
const unpublishedFramework = "0"

// frameworkVersion is requiredVersion that also takes the unpublished version.
func frameworkVersion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if r.Header.Get("If-Match") == unpublishedFramework {
		return 0, true
	}
	return requiredVersion(w, r)
}

//nolint:nilnil // A missing cursor denotes the first page.
func pageID(cursor *string) (*ids.UUID, error) {
	if cursor == nil {
		return nil, nil
	}
	id, err := ids.Parse(*cursor)
	if err != nil {
		return nil, &storekit.MalformedCursorError{}
	}
	return &id, nil
}

func pageLimit(value *int) int {
	if value == nil {
		return 50
	}
	return *value
}

func textOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// EvaluateReporting uses the same selection parser as evidence reads.
func (h Handlers) EvaluateReporting(w http.ResponseWriter, r *http.Request, _ reportsapi.EvaluateReportingParams) {
	selection, err := SelectionFromQuery(r.URL.Query(), h.opening)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := h.service.Evaluate(r.Context(), selection)
	respond(w, r, out, err)
}

// GetReportingEvidence checks the live evaluation receipt before returning source rows.
func (h Handlers) GetReportingEvidence(w http.ResponseWriter, r *http.Request, params reportsapi.GetReportingEvidenceParams) {
	selection, err := SelectionFromQuery(r.URL.Query(), h.opening)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := h.service.Evidence(r.Context(), selection, params.Metric, params.ContextId, textOrEmpty(params.GroupKey), params.Through, params.Cursor, pageLimit(params.Limit), EvidenceExpectation{Key: params.EvaluationKey, At: params.EvaluatedAt, FrameworkRevision: params.FrameworkRevision})
	respond(w, r, out, err)
}

// GetReportingEditionEvidence reads frozen contributions under current permissions.
func (h Handlers) GetReportingEditionEvidence(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.GetReportingEditionEvidenceParams) {
	out, err := h.service.EditionEvidence(r.Context(), ids.UUID(id), params.Metric, params.ContextId, textOrEmpty(params.GroupKey), params.Through, params.Cursor, pageLimit(params.Limit))
	respond(w, r, out, err)
}

// OpeningSelection is what a request that names no metrics opens on.
//
// Passed in rather than spelled here. The catalog publishes it as a preset,
// which the Analytics screen and the daily benchmark read. A second copy here
// drifted from it by two metrics.
type OpeningSelection struct {
	Metrics []commonapi.ReportingMetricID
	Blocks  []commonapi.ReportingBlockKind
}

// SelectionFromQuery gives live views and evidence identical filter parsing.
func SelectionFromQuery(q url.Values, opening OpeningSelection) (commonapi.ReportingSelection, error) {
	selection := commonapi.ReportingSelection{
		Period: reportingThisMonth, TargetBasis: "month", CloseWindow: reportingFiscalQuarter,
		Metrics: opening.Metrics, Blocks: opening.Blocks,
	}
	selection.Scope.Kind = commonapi.ReportingScopeKind(q.Get("scope_kind"))
	if err := uuidsFromQuery(q, []uuidParam{{"scope_id", &selection.Scope.Id}, {"pipeline_id", &selection.PipelineId}}); err != nil {
		return selection, err
	}
	if err := refuseScopeShape(selection.Scope); err != nil {
		return selection, err
	}
	if value := q.Get("period"); value != "" {
		selection.Period = commonapi.ReportingSelectionPeriod(value)
	}
	if value := q.Get("target_basis"); value != "" {
		selection.TargetBasis = commonapi.ReportingSelectionTargetBasis(value)
	}
	if value := q.Get("close_window"); value != "" {
		selection.CloseWindow = commonapi.ReportingSelectionCloseWindow(value)
	}
	if err := uuidsFromQuery(q, []uuidParam{{"product_id", &selection.ProductId}, {"initiative_id", &selection.InitiativeId}}); err != nil {
		return selection, err
	}
	if value := q.Get("country"); value != "" {
		selection.Country = &value
	}
	if value := q.Get("industry"); value != "" {
		selection.Industry = &value
	}
	if value := q.Get("value_basis"); value != "" {
		basis := commonapi.ReportingValueBasis(value)
		selection.ValueBasis = &basis
	}
	for _, window := range []struct {
		start, end  string
		destination **commonapi.ReportingWindow
	}{{"start_at", "end_at", &selection.Interval}, {"close_start_at", "close_end_at", &selection.CloseInterval}} {
		bounds, sent, err := windowFromQuery(q, window.start, window.end)
		if err != nil {
			return selection, err
		}
		if sent {
			*window.destination = &bounds
		}
	}
	chooseMembers(q, &selection)
	return selection, nil
}

// uuidParam binds one optional UUID query parameter to its selection field.
type uuidParam struct {
	name        string
	destination **openapi_types.UUID
}

// uuidsFromQuery fills each sent parameter, refusing the first that is not a
// UUID by its own name.
func uuidsFromQuery(q url.Values, params []uuidParam) error {
	for _, param := range params {
		if value := q.Get(param.name); value != "" {
			id, err := ids.Parse(value)
			if err != nil {
				return refuse(param.name, "invalid_uuid", param.name+" must be a UUID")
			}
			wire := openapi_types.UUID(id)
			*param.destination = &wire
		}
	}
	return nil
}

// refuseScopeShape refuses a scope kind and id that do not fit together.
func refuseScopeShape(scope commonapi.ReportingScope) error {
	if scope.Kind == "" && scope.Id == nil {
		return nil
	}
	if fault := populationscope.ShapeFault(string(scope.Kind), scope.Id != nil); fault != nil {
		return refuse("scope_"+fault.Part, "invalid", fault.Sentence)
	}
	return nil
}

// windowFromQuery reads a window from its two bounds, and reports whether
// either was sent. A window needs both, so a missing or malformed bound is
// refused by its own name.
func windowFromQuery(q url.Values, startKey, endKey string) (commonapi.ReportingWindow, bool, error) {
	if !q.Has(startKey) && !q.Has(endKey) {
		return commonapi.ReportingWindow{}, false, nil
	}
	var bounds [2]time.Time
	for i, key := range []string{startKey, endKey} {
		if !q.Has(key) {
			return commonapi.ReportingWindow{}, true, refuse(key, "required", key+" is required when "+startKey+" or "+endKey+" is sent")
		}
		bound, err := time.Parse(time.RFC3339Nano, q.Get(key))
		if err != nil {
			return commonapi.ReportingWindow{}, true, refuse(key, "datetime_malformed", key+" must be an RFC 3339 timestamp, such as 2026-01-31T00:00:00Z")
		}
		bounds[i] = bound
	}
	return commonapi.ReportingWindow{StartAt: bounds[0], EndAt: bounds[1]}, true, nil
}

func created[T any](w http.ResponseWriter, r *http.Request, value T, err error) {
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, value)
}

func queryItems(values []string) []string {
	var out []string
	for _, value := range values {
		out = append(out, strings.Split(value, ",")...)
	}
	return out
}

// chooseMembers replaces the opening selection's metrics and charts with the
// ones the query names.
//
// Metrics named alone carry no charts. The opening's charts belong to the
// opening's metrics. Drawing them over metrics the caller chose breaks the
// rule that a chart belongs to what it draws.
func chooseMembers(q url.Values, selection *commonapi.ReportingSelection) {
	if q.Has("metrics") {
		selection.Metrics = nil
		for _, value := range queryItems(q["metrics"]) {
			selection.Metrics = append(selection.Metrics, commonapi.ReportingMetricID(value))
		}
		if !q.Has("blocks") {
			selection.Blocks = []commonapi.ReportingBlockKind{}
		}
	}
	if q.Has("blocks") {
		selection.Blocks = nil
		for _, value := range queryItems(q["blocks"]) {
			selection.Blocks = append(selection.Blocks, commonapi.ReportingBlockKind(value))
		}
	}
}

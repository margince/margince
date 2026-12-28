// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// A retired operation stays declared. Its refusal must not read as a server fault.
var errRouteRetired = &httperr.DetailedError{
	Status: http.StatusGone,
	Code:   "endpoint_retired",
	Detail: "this endpoint is retired and its behaviour is gone",
}

func answerRetired(w http.ResponseWriter, r *http.Request) {
	httperr.Write(w, r, errRouteRetired)
}

// RevertStageProgression answers POST /deals/{id}/stage-progressions/{approvalId}/revert as retired.
func (Server) RevertStageProgression(w http.ResponseWriter, r *http.Request, _ commonapi.Id, _ openapi_types.UUID) {
	answerRetired(w, r)
}

// GetStageAutomationReport answers GET /stage-automation/report as retired.
func (Server) GetStageAutomationReport(w http.ResponseWriter, r *http.Request) {
	answerRetired(w, r)
}

// ListTransitionPolicies answers GET /stage-automation/policies/{id} as retired.
func (Server) ListTransitionPolicies(w http.ResponseWriter, r *http.Request, _ commonapi.Id) {
	answerRetired(w, r)
}

// SetTransitionPolicy answers PUT /stage-automation/policies/{id} as retired.
func (Server) SetTransitionPolicy(w http.ResponseWriter, r *http.Request, _ commonapi.Id) {
	answerRetired(w, r)
}

// ResumeTransitionPolicy answers POST /stage-automation/policies/{id}/resume as retired.
func (Server) ResumeTransitionPolicy(w http.ResponseWriter, r *http.Request, _ commonapi.Id) {
	answerRetired(w, r)
}

// GetForecastAssuranceEnforcement answers GET /forecast/assurance/enforcement as retired.
func (Server) GetForecastAssuranceEnforcement(w http.ResponseWriter, r *http.Request) {
	answerRetired(w, r)
}

// SetForecastAssuranceEnforcement answers PUT /forecast/assurance/enforcement as retired.
func (Server) SetForecastAssuranceEnforcement(w http.ResponseWriter, r *http.Request) {
	answerRetired(w, r)
}

// WaitInputCheck answers POST /forecast/assurance/exceptions/{id}/wait as retired.
func (Server) WaitInputCheck(w http.ResponseWriter, r *http.Request, _ openapi_types.UUID) {
	answerRetired(w, r)
}

// CloseLostInputCheck answers POST /forecast/assurance/exceptions/{id}/close-lost as retired.
func (Server) CloseLostInputCheck(w http.ResponseWriter, r *http.Request, _ openapi_types.UUID) {
	answerRetired(w, r)
}

// GetDealViability answers GET /deals/{id}/viability as retired.
func (Server) GetDealViability(w http.ResponseWriter, r *http.Request, _ commonapi.Id) {
	answerRetired(w, r)
}

// GetMorningDigest answers GET /digest as retired.
func (Server) GetMorningDigest(w http.ResponseWriter, r *http.Request) {
	answerRetired(w, r)
}

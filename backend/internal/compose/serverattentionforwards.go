// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/sellerday"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// The attention and magic surfaces are named fields of Server rather than
// embedded handler sets, so none of their methods is promoted; each one the
// contract asks for is forwarded here by hand.

// GetAttention forwards the day's read to the assembled surface. Explicit
// because the field is named rather than embedded, so no method is promoted.
func (s Server) GetAttention(w http.ResponseWriter, r *http.Request) {
	s.attentionHandlers.GetAttention(w, r)
}

// GetMagic forwards the machinery's receipt to its own surface.
func (s Server) GetMagic(w http.ResponseWriter, r *http.Request, params crmcontracts.GetMagicParams) {
	s.magicHandlers.GetMagic(w, r, params)
}

// GetMagicLineRecords forwards opening one receipt line to the same surface.
func (s Server) GetMagicLineRecords(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, params crmcontracts.GetMagicLineRecordsParams) {
	s.magicHandlers.GetMagicLineRecords(w, r, id, params)
}

// GetWorklist forwards the ranked read to the same assembled surface.
func (s Server) GetWorklist(w http.ResponseWriter, r *http.Request, params crmcontracts.GetWorklistParams) {
	s.attentionHandlers.GetWorklist(w, r, params)
}

// GetHomeDeals forwards Home's first-paint read to the same assembled surface.
func (s Server) GetHomeDeals(w http.ResponseWriter, r *http.Request) {
	s.attentionHandlers.GetHomeDeals(w, r)
}

// GetHomeDealRows forwards the batched read of Home's rows to the same assembled surface.
func (s Server) GetHomeDealRows(w http.ResponseWriter, r *http.Request, params crmcontracts.GetHomeDealRowsParams) {
	s.attentionHandlers.GetHomeDealRows(w, r, params)
}

// GetHomeDone forwards Home's "Done for you" read to the same assembled surface.
func (s Server) GetHomeDone(w http.ResponseWriter, r *http.Request) {
	s.attentionHandlers.GetHomeDone(w, r)
}

// GetResponseMetrics forwards the reading of how fast the workspace replies.
func (s Server) GetResponseMetrics(
	w http.ResponseWriter, r *http.Request, params crmcontracts.GetResponseMetricsParams,
) {
	s.attentionHandlers.GetResponseMetrics(w, r, params)
}

// GetHiddenBacklog forwards the guardrail over the queue's own hiding rules.
func (s Server) GetHiddenBacklog(w http.ResponseWriter, r *http.Request) {
	s.attentionHandlers.GetHiddenBacklog(w, r)
}

// GetHiddenBacklogRows forwards the rows behind one of those rules.
func (s Server) GetHiddenBacklogRows(
	w http.ResponseWriter, r *http.Request, rule crmcontracts.GetHiddenBacklogRowsParamsRule,
) {
	s.attentionHandlers.GetHiddenBacklogRows(w, r, rule)
}

// GetHandledForYou forwards the reader's own receipt of what was done.
func (s Server) GetHandledForYou(w http.ResponseWriter, r *http.Request, params crmcontracts.GetHandledForYouParams) {
	s.attentionHandlers.GetHandledForYou(w, r, params)
}

// GetTeamExceptions forwards the lead's read of what is going wrong.
func (s Server) GetTeamExceptions(w http.ResponseWriter, r *http.Request) {
	s.attentionHandlers.GetTeamExceptions(w, r)
}

// GetTeamBoard forwards the manager's read of the same work.
func (s Server) GetTeamBoard(w http.ResponseWriter, r *http.Request, params crmcontracts.GetTeamBoardParams) {
	s.attentionHandlers.GetTeamBoard(w, r, params)
}

// MarkWorklistRowsDone forwards Done, which the assembled day must vouch for.
func (s Server) MarkWorklistRowsDone(w http.ResponseWriter, r *http.Request) {
	s.attentionHandlers.MarkWorklistRowsDone(w, r)
}

// ReopenWorklistRows forwards the undo behind Done.
func (s Server) ReopenWorklistRows(w http.ResponseWriter, r *http.Request) {
	s.attentionHandlers.ReopenWorklistRows(w, r)
}

// RefreshHomeReview queues work under the existing grant, without waiting for the model.
func (s Server) RefreshHomeReview(w http.ResponseWriter, r *http.Request) {
	if err := s.refreshReview(r.Context()); err != nil {
		if limit, ok := errors.AsType[*sellerday.RefreshLimit](err); ok {
			err = &httperr.DetailedError{
				Status: http.StatusConflict, Code: "conflict",
				Detail:  "Another review can be requested later.",
				Details: map[string]any{"daily_limit": limit.Daily, "retry_after_ms": limit.RetryAfter.Milliseconds()},
			}
		}
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

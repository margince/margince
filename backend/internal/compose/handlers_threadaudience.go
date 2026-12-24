// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The owner's own say over a thread they imported.

import (
	"log/slog"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SetThreadAudience records what this owner concluded about a thread and
// re-derives every message of it they imported.
//
// It lives on the Server rather than on the activities handler set because the
// decision spans two modules: capture owns the ledger the owner's answer is
// written to, activities owns the derivation that answer feeds. Neither may
// import the other, so the assembly is compose's.
func (s Server) SetThreadAudience(w http.ResponseWriter, r *http.Request, threadKey string) {
	if s.threadAudience == nil {
		httperr.ServiceUnavailable(w, r, "this installation captures no mail, so there are no threads to share")
		return
	}
	var req activitiesapi.SetThreadAudienceJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	var seat ids.UUID
	if req.OnBehalfOf != nil {
		seat = ids.UUID(*req.OnBehalfOf)
	}
	outcome, err := s.threadAudience.DecideFor(r.Context(), threadKey, req.Share, seat)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, threadAudienceOutcomeContract(outcome))
}

// SetThreadAudiences is SetThreadAudience over up to MaxThreadBatch threads,
// so an owner sorting a held backlog sends one request instead of one per thread.
func (s Server) SetThreadAudiences(w http.ResponseWriter, r *http.Request) {
	if s.threadAudience == nil {
		httperr.ServiceUnavailable(w, r, "this installation captures no mail, so there are no threads to share")
		return
	}
	var req activitiesapi.SetThreadAudiencesJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	targets := make([]ThreadDecisionTarget, 0, len(req.Threads))
	for _, thread := range req.Threads {
		target := ThreadDecisionTarget{ThreadKey: thread.ThreadKey}
		if thread.OnBehalfOf != nil {
			target.Seat = ids.UUID(*thread.OnBehalfOf)
		}
		targets = append(targets, target)
	}
	batch, err := s.threadAudience.DecideMany(r.Context(), targets, req.Share)
	if err != nil && len(batch.Decided) == 0 {
		httperr.Write(w, r, err)
		return
	}
	if err != nil {
		// Some threads already committed: the reader needs their outcomes and
		// the keys to send again more than the error itself.
		slog.WarnContext(r.Context(), "thread audience batch stopped part way", "error", err, "unfinished", len(batch.Unfinished))
	}
	decided := make([]activitiesapi.ThreadAudienceDecided, 0, len(batch.Decided))
	for _, thread := range batch.Decided {
		decided = append(decided, activitiesapi.ThreadAudienceDecided{
			ThreadKey: thread.ThreadKey,
			Outcome:   threadAudienceOutcomeContract(thread.Outcome),
		})
	}
	httperr.WriteJSON(w, http.StatusOK, activitiesapi.ThreadAudienceBatchOutcome{
		Decided:    decided,
		Skipped:    batch.Skipped,
		Unfinished: batch.Unfinished,
	})
}

// threadAudienceOutcomeContract spells every field once. A copy per handler
// can drop a field: the setter fills it, the literal does not name it, and the
// client then invalidates nothing.
func threadAudienceOutcomeContract(outcome ThreadAudienceOutcome) activitiesapi.ThreadAudienceOutcome {
	activityIDs := make([]openapi_types.UUID, 0, len(outcome.ActivityIDs))
	for _, id := range outcome.ActivityIDs {
		activityIDs = append(activityIDs, openapi_types.UUID(id))
	}
	return activitiesapi.ThreadAudienceOutcome{
		Messages:     outcome.Messages,
		Shared:       outcome.Shared,
		HeldByOthers: outcome.HeldByOthers,
		ActivityIds:  activityIDs,
	}
}

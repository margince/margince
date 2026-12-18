// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The owner's own say over a thread they imported.

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
	var req crmcontracts.SetThreadAudienceJSONRequestBody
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
	var req crmcontracts.SetThreadAudiencesJSONRequestBody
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
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	decided := make([]crmcontracts.ThreadAudienceDecided, 0, len(batch.Decided))
	for _, thread := range batch.Decided {
		decided = append(decided, crmcontracts.ThreadAudienceDecided{
			ThreadKey: thread.ThreadKey,
			Outcome:   threadAudienceOutcomeContract(thread.Outcome),
		})
	}
	httperr.WriteJSON(w, http.StatusOK, crmcontracts.ThreadAudienceBatchOutcome{
		Decided: decided,
		Skipped: batch.Skipped,
	})
}

// threadAudienceOutcomeContract spells every field once. A field-by-field copy
// is how activity_ids reached the wire as null on its first day: the setter
// filled it, the literal did not name it, and the client invalidated nothing.
func threadAudienceOutcomeContract(outcome ThreadAudienceOutcome) crmcontracts.ThreadAudienceOutcome {
	activityIDs := make([]openapi_types.UUID, 0, len(outcome.ActivityIDs))
	for _, id := range outcome.ActivityIDs {
		activityIDs = append(activityIDs, openapi_types.UUID(id))
	}
	return crmcontracts.ThreadAudienceOutcome{
		Messages:     outcome.Messages,
		Shared:       outcome.Shared,
		HeldByOthers: outcome.HeldByOthers,
		ActivityIds:  activityIDs,
	}
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// focus names the obligation a standing cites. The move engine then acts on
// that one, not on the one its own rungs would reach first.
type focus struct {
	Kind SourceKind
	ID   ids.UUID
}

// focusedFacts hands the move engine the cited obligation, and returns the facts
// unchanged when the standing cites none. False means the cited record is not at
// hand, as after a cut read, so no move may stand in for it.
func focusedFacts(f facts, x standingExtras, s Standing) (facts, bool) {
	switch s.State {
	case StateReview:
		return focusedReview(f, s.Source.ActivityID)
	case StateActNow, StateScheduled:
		return focusedObligation(f, x, focus{Kind: s.Source.Kind, ID: s.Source.ActivityID})
	default:
		return f, true
	}
}

// focusedObligation hands the move engine the dated obligation a row cites.
func focusedObligation(f facts, x standingExtras, cited focus) (facts, bool) {
	found := false
	switch cited.Kind {
	case SourceMeeting:
		found = f.nextMeeting != nil && f.nextMeeting.ID == cited.ID
	case SourceFollowUp:
		met, ok := followUpOwed(f)
		found = ok && met.ActivityID == cited.ID
	case SourceTask:
		for _, task := range x.tasks {
			if task.ID == cited.ID && task.SourceSystem != activities.EmailRequestTaskSource {
				f.openTasks, found = []activities.OpenTask{task}, true
			}
		}
	case SourceRequest:
		for _, request := range x.requests {
			if ids.UUID(request.Id) == cited.ID {
				f.currentRequests, f.requests, found = []crmcontracts.Activity{request}, []crmcontracts.Activity{request}, true
			}
		}
	}
	if !found {
		return f, false
	}
	f.focus = &cited
	return f, true
}

// focusedReview hands the move engine the request a Review row cites.
func focusedReview(f facts, cited ids.UUID) (facts, bool) {
	for _, request := range f.requests {
		if ids.UUID(request.Id) == cited {
			f.currentRequests, f.requests = nil, []crmcontracts.Activity{request}
			f.focus = &focus{Kind: SourceRequest, ID: cited}
			return f, true
		}
	}
	return f, false
}

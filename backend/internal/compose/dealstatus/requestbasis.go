// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	basisCurrentRequest = "current_request"
	basisRequestReview  = "request_review"
)

func requestForMove(f facts) (commonapi.Activity, bool, bool) {
	if current, ok := currentRequest(f); ok {
		return current, true, true
	}
	row, found := readableRequest(f.requests)
	return row, false, found
}

func requestBasis(f facts, source commonapi.Activity, kind string) *commonapi.WorkEvidenceBasis {
	return &commonapi.WorkEvidenceBasis{
		Kind: kind, Scope: linkDeal, SourceActivityId: source.Id,
		MailCoverage: f.mailCoverage,
		SourceAt:     source.OccurredAt, SourcePrecision: source.OccurredPrecision,
		SourceVersion: source.Version, EvaluatedAt: f.now, PolicyVersion: ProjectionVersion,
	}
}

func requestMoveBasis(f facts, mv dealsapi.DealStatusCardMove) *commonapi.WorkEvidenceBasis {
	source, current, ok := requestForMove(f)
	if !ok {
		return nil
	}
	operand, ok := NamedActivity(mv)
	if !ok || operand != ids.UUID(source.Id) {
		return nil
	}
	kind := basisRequestReview
	if current {
		kind = basisCurrentRequest
	}
	return requestBasis(f, source, kind)
}

func factActivities(f facts) []commonapi.Activity {
	rows := make([]commonapi.Activity, 0, len(f.timeline)+len(f.requests)+len(f.currentRequests))
	seen := map[ids.UUID]bool{}
	for _, group := range [][]commonapi.Activity{f.currentRequests, f.requests, f.timeline} {
		for _, row := range group {
			id := ids.UUID(row.Id)
			if !seen[id] {
				rows = append(rows, row)
				seen[id] = true
			}
		}
	}
	return rows
}

func requestStates(f facts) map[string]string {
	states := make(map[string]string, len(f.requests)+len(f.currentRequests))
	for _, row := range f.requests {
		if !withheld(row) {
			states[row.Id.String()] = basisRequestReview
		}
	}
	for _, row := range f.currentRequests {
		if !withheld(row) && ourReplyOn(row) == nil {
			states[row.Id.String()] = basisCurrentRequest
		}
	}
	return states
}

func citesReviewRequest(citations []string, states map[string]string) bool {
	for _, id := range citations {
		if states[id] == basisRequestReview {
			return true
		}
	}
	return false
}

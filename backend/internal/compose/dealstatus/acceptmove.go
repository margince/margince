// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ValidateRecommendationTx rechecks the rule, source and reader before its writer commits.
func (s *Service) ValidateRecommendationTx(ctx context.Context, tx pgx.Tx, receipt commonapi.RecommendationReceipt) (dealsapi.DealStatusCardMove, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return dealsapi.DealStatusCardMove{}, err
	}
	var isolation string
	if err := tx.QueryRow(ctx, "SHOW transaction_isolation").Scan(&isolation); err != nil {
		return dealsapi.DealStatusCardMove{}, err
	}
	if isolation != "serializable" {
		return dealsapi.DealStatusCardMove{}, fmt.Errorf("create suggested work through an isolated task write or a serializable transaction: %w", apperrors.ErrInvalidArgument)
	}
	id := ids.UUID(receipt.DealId)
	currentFacts, err := s.currentMoveFacts(ctx, tx, []ids.UUID{id})
	if err != nil {
		return dealsapi.DealStatusCardMove{}, err
	}
	f, visible := currentFacts[id]
	if !visible {
		return dealsapi.DealStatusCardMove{}, apperrors.ErrNotFound
	}

	current, err := assessMove(f, decideMove(f))
	if err != nil {
		return dealsapi.DealStatusCardMove{}, err
	}
	if existing, found := existingTaskFor(receipt, current); found {
		return dealsapi.DealStatusCardMove{}, &activities.ExistingTaskError{TaskID: existing}
	}
	definition, known := moveRules[moveRule(receipt.Rule)]
	prior := current
	prior.Recommendation = &receipt
	if !known || definition.validate == nil || !definition.validate(prior, current) {
		return dealsapi.DealStatusCardMove{}, fmt.Errorf("the suggested step changed; refresh it before accepting: %w", apperrors.ErrVersionSkew)
	}
	setAside, err := withheldMoves(ctx, tx, map[ids.UUID]dealsapi.DealStatusCardMove{id: current}, true)
	if err != nil {
		return dealsapi.DealStatusCardMove{}, err
	}
	if setAside[id] {
		return dealsapi.DealStatusCardMove{}, fmt.Errorf("this suggested step is no longer available; refresh the record: %w", apperrors.ErrVersionSkew)
	}
	return current, nil
}

// existingTaskFor names the task that already stands where an accepted
// suggestion would create one. A review or a colleague's task that appeared since
// the suggestion was made is returned, and the accept writes nothing.
func existingTaskFor(receipt commonapi.RecommendationReceipt, current dealsapi.DealStatusCardMove) (ids.UUID, bool) {
	switch moveRule(receipt.Rule) {
	case ruleNextStep, ruleMeetingRequest:
	default:
		return ids.UUID{}, false
	}
	if current.Action != ActionOpenTask || current.Recommendation == nil {
		return ids.UUID{}, false
	}
	switch moveRule(current.Recommendation.Rule) {
	case ruleOpenReview, ruleOpenTask:
		return NamedActivity(current)
	}
	return ids.UUID{}, false
}

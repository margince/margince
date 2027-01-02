// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The one answer to "is this criterion met on this deal", for the deal's
// checklist and for assurance.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// criterionMetOnDeal asks legal's own review for a legal criterion, as the
// stage gate does, and the evidence ledger for every other one.
func criterionMetOnDeal(ctx context.Context, tx pgx.Tx, deal ids.DealID, fact CriterionFact, legalOn bool) (bool, error) {
	if fact.Kind != CriterionLegalReviewed || !legalOn {
		return criterionSettled(fact), nil
	}
	err := ensureApprovalOfCurrentTerms(ctx, tx, deal)
	if _, refused := errors.AsType[*LegalReviewRequiredError](err); refused {
		return false, nil
	}
	return err == nil, err
}

// UnmetCriteriaSQL is the statement UnmetRequiredCriteria runs. It is apart so
// the input check can be asked which tables it reads.
func UnmetCriteriaSQL() string {
	return `
		SELECT d.id, c.kind, coalesce(e.met, false), coalesce(e.author_side, ''),
		       coalesce(e.commitment, ''), e.confidence, coalesce(e.contradicted, false)
		  FROM deal d
		  JOIN stage_exit_criterion c ON c.stage_id = d.stage_id AND c.required AND c.archived_at IS NULL
		` + standingLateralSQL("d.id", "false") + `
		 WHERE d.id = ANY($1)`
}

// UnmetRequiredCriteria counts, for each of the deals, the required criteria of
// its stage that are not met. A deal with none is absent.
func UnmetRequiredCriteria(ctx context.Context, tx pgx.Tx, deals []ids.UUID) (map[ids.UUID]int, error) {
	rows, err := tx.Query(ctx, UnmetCriteriaSQL(), deals)
	if err != nil {
		return nil, fmt.Errorf("deals: reading which criteria are met: %w", err)
	}
	type standing struct {
		deal ids.UUID
		fact CriterionFact
	}
	read, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (standing, error) {
		var s standing
		var kind, side string
		err := row.Scan(&s.deal, &kind, &s.fact.Met, &side, &s.fact.Commitment, &s.fact.Confidence, &s.fact.Contradicted)
		s.fact.Kind, s.fact.AuthorSide, s.fact.Required = CriterionKind(kind), AuthorSide(side), true
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("deals: reading which criteria are met: %w", err)
	}
	legalOn := false
	if slices.ContainsFunc(read, func(s standing) bool { return s.fact.Kind == CriterionLegalReviewed }) {
		if legalOn, err = config.StoredApplyTx(ctx, tx, config.Bound(ctx), LegalReviewEnabled); err != nil {
			return nil, fmt.Errorf("deals: reading the legal review switch: %w", err)
		}
	}
	unmet := map[ids.UUID]int{}
	for _, s := range read {
		met, err := criterionMetOnDeal(ctx, tx, ids.From[ids.DealKind](s.deal), s.fact, legalOn)
		if err != nil {
			return nil, err
		}
		if !met {
			unmet[s.deal]++
		}
	}
	return unmet, nil
}

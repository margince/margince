// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Where Margince's review of an open deal stands now, for the deal's "Changes
// by Margince" card.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// unplacedWhys names the drops a colleague can answer.
var unplacedWhys = map[string]dealsapi.DealMarginceMessageWhy{
	dealverdict.DroppedUnclearDeal: dealsapi.DealMarginceMessageWhyUnclearDeal,
	dealverdict.DroppedOtherDeal:   dealsapi.DealMarginceMessageWhyOtherDeal,
}

// storedReview is what the deal's receipt says about its review.
type storedReview struct {
	// owners says the reader owns the deal, so they read why.
	owners    bool
	checkedAt *time.Time
	// basis is the verdict, only for a reader it was made for.
	basis  json.RawMessage
	missed json.RawMessage
}

// marginceReviewOf reads where the review of an open deal stands. It is nil for a
// deal that is not open.
func marginceReviewOf(
	ctx context.Context, pool *pgxpool.Pool, dealID ids.UUID, now time.Time,
) (out *dealsapi.DealMarginceReview, err error) {
	// One snapshot, so no change of owner or audience lands between a check and what it admits.
	err = database.WithSnapshot(ctx, pool, func(ctx context.Context) error {
		out, err = marginceReviewIn(ctx, InstallationDB(pool), dealID, now)
		return err
	})
	return out, err
}

func marginceReviewIn(ctx context.Context, db *database.DB, dealID ids.UUID, now time.Time) (*dealsapi.DealMarginceReview, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var out *dealsapi.DealMarginceReview
	err := db.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisible(ctx, tx, entityTypeDeal, dealID); err != nil {
			return err
		}
		stored, err := readStoredReview(ctx, tx, dealID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		review := dealsapi.DealMarginceReview{CheckedAt: stored.checkedAt, Messages: []dealsapi.DealMarginceMessage{}}
		if len(stored.missed) > 0 {
			var missed missedCheck
			if err := json.Unmarshal(stored.missed, &missed); err != nil {
				return fmt.Errorf("compose: decoding a missed check: %w", err)
			}
			review.Missed = &dealsapi.DealMarginceMissedCheck{At: missed.At, Result: dealsapi.DealMarginceMissedCheckResult(missed.Result)}
		}
		if review.Closing, err = closingNow(ctx, tx, dealID, now, stored.owners); err != nil {
			return err
		}
		if review.Messages, err = unplacedMessages(ctx, tx, dealID, stored.basis); err != nil {
			return err
		}
		out = &review
		return nil
	})
	return out, err
}

func readStoredReview(ctx context.Context, tx pgx.Tx, dealID ids.UUID) (storedReview, error) {
	var out storedReview
	err := tx.QueryRow(ctx, storekit.SQLf(`
		SELECT %s, r.verdict_assessed_at,
		       CASE WHEN %s THEN r.verdict_actions END,
		       CASE WHEN jsonb_typeof(r.verdict_actions) = 'object' THEN r.verdict_actions->'missed' END
		  FROM deal d LEFT JOIN assurance_deal_receipt r ON r.deal_id = d.id
		 WHERE d.id = $1 AND d.status = 'open' AND d.archived_at IS NULL`,
		deals.BasisReadableSQL("d.owner_id::text", "d", 2), deals.BasisReadableSQL("r.verdict_actions->>'for'", "d", 2)),
		dealID, deals.ReaderOf(ctx)).Scan(&out.owners, &out.checkedAt, &out.basis, &out.missed)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("compose: reading the deal's review: %w", err)
	}
	return out, err
}

// closingNow judges the close rule as the nightly pass would at now. Only the
// owner reads the reason. Anyone reads that a meeting is planned, and its name
// when they may see it.
func closingNow(
	ctx context.Context, tx pgx.Tx, dealID ids.UUID, now time.Time, owners bool,
) (*dealsapi.DealMarginceClosing, error) {
	assessed, err := closeAssessments(principal.SystemActing(ctx, closeDateSweepActor), tx, now, []ids.UUID{dealID})
	if err != nil || len(assessed) != 1 {
		return nil, err
	}
	standing := assessed[0].standing
	out := &dealsapi.DealMarginceClosing{Why: dealsapi.DealMarginceClosingWhy(standing.reason), NextOn: standing.on}
	if standing.reason != closeMeetingAhead && !owners {
		return nil, nil //nolint:nilnil // the card shows a non-owner no closing line
	}
	if standing.reason == closeDue {
		err := auth.Require(ctx, entityTypeDeal, principal.ActionUpdate)
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			out.Why, err = dealsapi.DealMarginceClosingWhy(closeOwnerCannotEdit), nil
		}
		if err != nil {
			return nil, err
		}
	}
	if standing.reason != closeMeetingAhead {
		return out, nil
	}
	if out.Meeting, err = readableActivity(ctx, tx, dealID, assessed[0].facts.meeting); err != nil {
		return nil, err
	}
	if out.Meeting == nil {
		out.NextOn = nil
	}
	return out, nil
}

// unplacedMessages lists the messages of the verdict nobody has answered yet
// that the reader may read. basis is empty for anyone but the owner.
func unplacedMessages(ctx context.Context, tx pgx.Tx, dealID ids.UUID, basis json.RawMessage) ([]dealsapi.DealMarginceMessage, error) {
	out := []dealsapi.DealMarginceMessage{}
	stored, err := decodeVerdictRecord(basis)
	if err != nil {
		return nil, fmt.Errorf("compose: decoding Margince's latest check: %w", err)
	}
	seen := map[ids.UUID]bool{}
	for _, action := range stored.Actions {
		for _, unplaced := range action.Unplaced {
			why, known := unplacedWhys[unplaced.Outcome]
			id, err := ids.Parse(unplaced.ActivityID)
			if err != nil || !known || seen[id] {
				continue
			}
			seen[id] = true
			open, shared, err := questionStands(ctx, tx, dealID, id)
			if err != nil {
				return nil, err
			}
			if !open {
				continue
			}
			activity, err := readableActivity(ctx, tx, dealID, id)
			if err != nil {
				return nil, err
			}
			if activity != nil {
				out = append(out, dealsapi.DealMarginceMessage{Activity: *activity, Why: why, Shared: shared})
			}
		}
	}
	return out, nil
}

// questionStands reports whether a message still waits for an answer. A
// colleague's answer settles it, unless they placed it here while another open
// deal holds it too. shared says another open deal does.
func questionStands(ctx context.Context, tx pgx.Tx, dealID, id ids.UUID) (open, shared bool, err error) {
	var source, relevance string
	err = tx.QueryRow(ctx, `
		SELECT coalesce(l.relevance_source, ''), coalesce(l.deal_relevance, ''),
		       EXISTS (SELECT 1 FROM activity_link ol JOIN deal o ON o.id = ol.deal_id
		                WHERE ol.activity_id = l.activity_id AND o.id <> l.deal_id AND o.status = 'open'
		                  AND o.archived_at IS NULL AND `+relstrength.DealLinkStandsSQL("ol")+`)
		  FROM activity_link l WHERE l.activity_id = $1 AND l.deal_id = $2`, id, dealID).Scan(&source, &relevance, &shared)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("compose: reading whether a message was answered: %w", err)
	}
	answered := source == relstrength.RelevanceByHuman
	return !answered || (relevance == relstrength.DealRelevant && shared), shared, nil
}

// readableActivity names an activity to a human who may read it now, and is
// nil for anyone else and for an agent.
func readableActivity(ctx context.Context, tx pgx.Tx, dealID, id ids.UUID) (*dealsapi.DealMarginceActivity, error) {
	if deals.ReaderOf(ctx).IsZero() {
		return nil, nil //nolint:nilnil // nil names nothing, as the comment above says
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, ignoreRefusal(err)
	}
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, id); err != nil {
		return nil, ignoreRefusal(err)
	}
	out := dealsapi.DealMarginceActivity{Id: openapi_types.UUID(id)}
	if err := tx.QueryRow(ctx, `SELECT a.subject, a.occurred_at, a.occurred_precision FROM activity a WHERE a.id = $1 AND `+
		auth.ActivityReadableClause("a"), id).Scan(&out.Subject, &out.OccurredAt, &out.OccurredPrecision); err != nil {
		return nil, fmt.Errorf("compose: reading the activity a deal's review names: %w", err)
	}
	answer, err := mayAnswerRelevance(ctx, tx, dealID, id)
	out.Answerable = answer
	return &out, err
}

// mayAnswerRelevance asks what activities.SetDealRelevance asks of the caller.
func mayAnswerRelevance(ctx context.Context, tx pgx.Tx, dealID, id ids.UUID) (bool, error) {
	err := auth.Require(ctx, "activity", principal.ActionUpdate)
	if err == nil {
		err = auth.EnsureActivityWritable(ctx, tx, id)
	}
	if err == nil {
		err = auth.EnsureChangeable(ctx, tx, entityTypeDeal, dealID)
	}
	return err == nil, ignoreRefusal(err)
}

// ignoreRefusal drops a refusal the card answers by naming less.
func ignoreRefusal(err error) error {
	if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	return err
}

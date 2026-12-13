// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// "Not right" on a Home deal row: the reader says Margince's advice was wrong
// and why. It rides on the reader's existing set-aside of the deal
// (deal_move_dismissal), which holds one row per reader and deal against the
// advice's fingerprint. The advice a Home row gives is named by its
// recommendation id, a digest of the state and the passages it rests on.
// The set-aside ends by itself when new evidence changes the advice.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

// The four reasons a reader may give, as the contract spells them.
const (
	ReasonWrongContact = "wrong_contact"
	ReasonAlreadyDone  = "already_done"
	ReasonTooEarly     = "too_early"
	ReasonNotRequest   = "not_a_request"
)

// NotRightReasons lists the reasons in the order the screen offers them.
var NotRightReasons = []string{ReasonWrongContact, ReasonAlreadyDone, ReasonTooEarly, ReasonNotRequest}

// ValidNotRightReason reports whether a reason is one of the four.
func ValidNotRightReason(reason string) bool { return slices.Contains(NotRightReasons, reason) }

// RecommendationID names the advice a Home row gives. It covers the state, the
// source the standing cites and each separate piece of readiness evidence.
// It leaves out every time that moves on its own, so a recompute with the same
// evidence names the same advice. It is empty for a state that gives no advice.
func RecommendationID(shown Shown, readiness []ids.UUID) string {
	switch shown.State {
	case StateActNow, StateSuggested, StateReview:
	default:
		return ""
	}
	marks := []owedwork.Mark{
		{Kind: "state", ID: string(shown.State)},
		{Kind: "source", ID: string(shown.Source.Kind) + ":" + shown.Source.ActivityID.String()},
	}
	pieces := make([]string, 0, len(readiness))
	for _, id := range readiness {
		pieces = append(pieces, id.String())
	}
	slices.Sort(pieces)
	for _, piece := range pieces {
		marks = append(marks, owedwork.Mark{Kind: "readiness", ID: piece})
	}
	return owedwork.Fingerprint(marks)
}

// SetAsideMark is what one reader holds against one deal: the fingerprint of
// the advice set aside and, for a "Not right", the reason.
type SetAsideMark struct {
	Fingerprint string
	Reason      string
}

// SetAsideMarksTx reads the set-asides the reader this context authenticates
// holds, keyed by deal. Passportless work holds none.
func SetAsideMarksTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]SetAsideMark, error) {
	out := map[ids.UUID]SetAsideMark{}
	if len(dealIDs) == 0 {
		return out, nil
	}
	userID, ok, err := setAsideReader(ctx)
	if err != nil || !ok {
		return out, err
	}
	rows, err := tx.Query(ctx, `
		SELECT deal_id, fingerprint, coalesce(reason, '') FROM deal_move_dismissal
		WHERE user_id = $1 AND deal_id = ANY($2)`, userID, dealIDs)
	if err != nil {
		return nil, fmt.Errorf("read the deal set-asides: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var deal ids.UUID
		var mark SetAsideMark
		if err := rows.Scan(&deal, &mark.Fingerprint, &mark.Reason); err != nil {
			return nil, fmt.Errorf("read the deal set-asides: %w", err)
		}
		out[deal] = mark
	}
	return out, rows.Err()
}

// ReasonCountsTx counts the "Not right" marks readers hold now, by reason. The
// workspace's own scrape reads it, so it ignores the caller's row scope.
func ReasonCountsTx(ctx context.Context, tx pgx.Tx) (map[string]int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT reason, count(*) FROM deal_move_dismissal WHERE reason IS NOT NULL GROUP BY reason`)
	if err != nil {
		return nil, fmt.Errorf("count the not-right reasons: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var reason string
		var n int64
		if err := rows.Scan(&reason, &n); err != nil {
			return nil, fmt.Errorf("count the not-right reasons: %w", err)
		}
		out[reason] = n
	}
	return out, rows.Err()
}

// setAsideReader is the user whose set-asides apply, and false for passportless
// work, which has none. The user, or their agent at their word, holds them.
func setAsideReader(ctx context.Context) (ids.UserID, bool, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return ids.UserID{}, false, nil
		}
		return ids.UserID{}, false, err
	}
	userID, err := actingUser(ctx)
	if err != nil {
		return ids.UserID{}, false, err
	}
	return userID, true, nil
}
